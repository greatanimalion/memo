// @ts-nocheck
import {
  createIsolatedExportEngine,
  describeExportSource,
  planInvalidation,
  type ExportEngine,
  type ExportFrameSource,
  type ExportJob,
  type ExportJobOutput,
  type ExportJobSmartRender,
  type Project,
  type VideoExportSettings,
} from "@openreel/core";
import { reportExportLoudness } from "../export-loudness-report";
import { ensureProjectFonts } from "../project-fonts";
import { prepareObjectRemovalForExport } from "../export-object-removal";
import { useProjectStore } from "../../stores/project-store";
import { useTimelineStore } from "../../stores/timeline-store";
import { mimeForExt, extForFormat } from "../export-runner";
import { renderCacheService } from "../render-cache-service";
import { createBrowserOutputSink } from "./export-queue-storage";

export interface RunJobResult {
  readonly output: ExportJobOutput;
  readonly framesFromCache: number;
  readonly cacheFramesAvailable: boolean;
  /** Present when smart rendering planned this export (copied or not). */
  readonly smartRender?: ExportJobSmartRender;
  /** The export report's statement of which media was read (always full resolution). */
  readonly sourceMedia?: string;
}

/** The engine of the job that is encoding right now, so Cancel can reach it. */
let activeJobEngine: ExportEngine | null = null;
export const cancelRunningExportJob = (): void => {
  activeJobEngine?.cancel();
};

export class ExportJobCancelled extends Error {
  constructor() {
    super("Export cancelled");
    this.name = "ExportJobCancelled";
  }
}

/** Which encoder a job asks WebCodecs for. A re-run after a hardware session could not be opened asks for software. */
export type EncoderPreference = "prefer-hardware" | "prefer-software";

/** Let input, paint and timers run between frames so the editor stays usable during a job. */
const yieldToMain = (): Promise<void> => {
  const scheduler = (globalThis as { scheduler?: { yield?: () => Promise<void> } }).scheduler;
  return typeof scheduler?.yield === "function"
    ? scheduler.yield()
    : new Promise<void>((resolve) => setTimeout(resolve, 0));
};

export interface RunJobHooks {
  onProgress(progress01: number, phase: string): void;
  isCancelled(): boolean;
}

/**
 * Encode one queued job from its project snapshot. The editor's live project is
 * never read here, which is what makes a queued job immune to later edits.
 */
export async function runExportJob(job: ExportJob, project: Project, hooks: RunJobHooks, encoder: EncoderPreference = "prefer-hardware"): Promise<RunJobResult> {
  // A queued job renders with its own video/audio engines. The live preview's
  // engines are never put in export mode, never have their caches cleared, and
  // never see the job's frames.
  const isolated = createIsolatedExportEngine();
  activeJobEngine = isolated.engine;
  try {
    return await runExportJobWith(isolated.engine, job, project, hooks, encoder);
  } finally {
    // Owned here so an early failure (engine init, fonts, output sink) cannot leak the engines.
    if (activeJobEngine === isolated.engine) activeJobEngine = null;
    await isolated.dispose();
  }
}

async function runExportJobWith(engine: ExportEngine, job: ExportJob, project: Project, hooks: RunJobHooks, encoder: EncoderPreference): Promise<RunJobResult> {
  const settings: VideoExportSettings = { ...job.settings, ...(job.range ? { range: job.range } : {}) };
  const ext = extForFormat(settings.format, settings.codec);
  const checkCancelled = () => {
    if (hooks.isCancelled()) throw new ExportJobCancelled();
  };

  await engine.initialize();
  checkCancelled();
  await ensureProjectFonts(project);
  checkCancelled();

  // Effects, transitions and overlays render through engines that follow the
  // live project. If the snapshot differs visually from it, point them at the
  // snapshot for this run and restore the live project afterwards.
  const liveProject = useProjectStore.getState().getFullProject();
  const plan = planInvalidation(project, liveProject);
  const swapProcessing = plan.all || plan.ranges.length > 0;
  // The global overlay/effect/transition engines are shared with the live
  // preview. While they point at the snapshot, live playback and edits would
  // render and edit the wrong state, so the editor is locked until they are restored.
  let lockedPlayback = false;
  const source = job.usePreviews ? renderCacheService.createExportFrameSource(project, settings) : null;
  const frameSource: ExportFrameSource | undefined = source ?? undefined;

  let writable: FileSystemWritableFileStream;
  let finish: () => Promise<ExportJobOutput>;
  let discard: () => Promise<void>;

  const sink = await createBrowserOutputSink(job.id, ext, mimeForExt(ext));
  writable = sink.writable;
  finish = async () => ({ filename: job.outputName, bytes: await sink.finish(), storage: "browser" });
  discard = () => sink.discard();

  let generator: ReturnType<typeof engine.exportVideo> | undefined;
  try {
    checkCancelled();
    if (swapProcessing) {
      useTimelineStore.getState().pause?.();
      useTimelineStore.getState().lockPlayback("Rendering a queued export");
      lockedPlayback = true;
      useProjectStore.getState().syncRenderProcessingFrom(project);
    }
    // A cleared Remove Object cache is re-analysed here, with progress, rather than failing the render.
    try {
      await prepareObjectRemovalForExport(project, { isCancelled: hooks.isCancelled, onProgress: (fraction, label) => hooks.onProgress(fraction, label) });
    } catch (error) {
      if (hooks.isCancelled()) throw new ExportJobCancelled();
      throw error;
    }
    checkCancelled();
    generator = engine.exportVideo(project, settings, writable, {
      ...(frameSource ? { cachedFrames: frameSource } : {}),
      ...(encoder === "prefer-software" ? { encoderPreference: "prefer-software" as const } : {}),
    });
    let framesFromCache = 0;
    let smartRender: RunJobResult["smartRender"];
    let sourceMedia: string | undefined;
    for (;;) {
      const step = await generator.next();
      if (hooks.isCancelled()) {
        engine.cancel();
        throw new ExportJobCancelled();
      }
      if (step.done) {
        const result = step.value;
        if (!result.success) {
          if (result.error?.code === "CANCELLED") throw new ExportJobCancelled();
          throw new Error(result.error?.message || "Export failed");
        }
        framesFromCache = result.stats?.framesFromCache ?? 0;
        reportExportLoudness(result.stats?.loudness);
        const report = result.stats?.smartRender;
        if (report) {
          smartRender = {
            copiedPercent: report.copiedPercent,
            summary: report.summary,
            ...(report.engine ? { engine: report.engine } : {}),
            copiedFrames: report.copiedFrames,
            totalFrames: report.totalFrames,
            copiedRuns: report.copiedRuns,
            ...(report.copiedSeconds !== undefined ? { copiedSeconds: report.copiedSeconds, encodedSeconds: report.encodedSeconds } : {}),
            ...(report.audio
              ? { audioCopiedSeconds: report.audio.copiedSeconds, audioEncodedSeconds: report.audio.encodedSeconds, audioMode: report.audio.mode }
              : {}),
            reasons: report.reasons,
          };
        }
        sourceMedia = result.stats?.sourceMedia ? describeExportSource(result.stats.sourceMedia, false) || result.stats.sourceMedia.message : undefined;
        break;
      }
      hooks.onProgress(step.value.progress, step.value.phase);
      await yieldToMain();
    }
    const output = await finish();
    return { output, framesFromCache, cacheFramesAvailable: Boolean(frameSource), ...(smartRender ? { smartRender } : {}), ...(sourceMedia ? { sourceMedia } : {}) };
  } catch (error) {
    await writable.abort().catch(() => undefined);
    await discard();
    throw error;
  } finally {
    try {
      await generator?.return({ success: false });
    } catch {
      /* keep the original outcome */
    }
    if (swapProcessing) {
      try {
        useProjectStore.getState().syncRenderProcessingFrom(useProjectStore.getState().getFullProject());
      } finally {
        if (lockedPlayback) useTimelineStore.getState().unlockPlayback();
      }
    }
  }
}
