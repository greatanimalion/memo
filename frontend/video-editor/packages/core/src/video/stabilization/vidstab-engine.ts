// @ts-nocheck
import type { StabilizationConfig } from "./types";
import { DEFAULT_STABILIZATION_CONFIG } from "./types";
import { ensureFFmpegAvailable, runFFmpegJob } from "../../media/ffmpeg-client";

export type VidstabProgress = {
  stage: "downloading" | "detecting" | "stabilizing";
  progress: number;
};

class VidstabEngine {
  private loaded = false;
  private loading: Promise<void> | null = null;
  private stabilizedBlobs: Map<string, Blob> = new Map();

  async load(onProgress?: (progress: VidstabProgress) => void): Promise<void> {
    if (this.loaded) return;
    if (this.loading) return this.loading;

    onProgress?.({ stage: "downloading", progress: 0 });
    this.loading = ensureFFmpegAvailable()
      .then(() => {
        this.loaded = true;
        onProgress?.({ stage: "downloading", progress: 1 });
      })
      .finally(() => {
        this.loading = null;
      });
    await this.loading;
  }

  isLoaded(): boolean {
    return this.loaded;
  }

  hasStabilized(clipId: string): boolean {
    return this.stabilizedBlobs.has(clipId);
  }

  getStabilizedBlob(clipId: string): Blob | null {
    return this.stabilizedBlobs.get(clipId) ?? null;
  }

  async stabilize(
    clipId: string,
    sourceBlob: Blob,
    config: StabilizationConfig = DEFAULT_STABILIZATION_CONFIG,
    onProgress?: (progress: VidstabProgress) => void,
    trimRange?: { inPoint: number; outPoint: number },
  ): Promise<Blob> {
    await this.load(onProgress);

    const shakiness = Math.max(1, Math.min(10, Math.round(config.strength / 10)));
    const accuracy = Math.max(3, Math.min(15, Math.round((config.strength / 100) * 15)));
    const smoothing = Math.max(1, Math.round((config.strength / 100) * 30));
    const zoom = config.cropMode === "auto" ? -1 : 0;

    const startTime = trimRange && trimRange.inPoint > 0 ? trimRange.inPoint : 0;
    const duration =
      trimRange && trimRange.outPoint > trimRange.inPoint
        ? trimRange.outPoint - trimRange.inPoint
        : 0;

    // 后端作业的进度横跨两个步骤：detect 占前 50%，transform 占后 50%。
    const stabilizedBlob = await runFFmpegJob(
      "stabilize",
      { shakiness, accuracy, smoothing, zoom, startTime, duration },
      sourceBlob,
      {
        onProgress: (fraction) => {
          if (!onProgress) return;
          if (fraction <= 0.5) {
            onProgress({ stage: "detecting", progress: Math.min(fraction * 2, 1) });
          } else {
            onProgress({ stage: "stabilizing", progress: Math.min((fraction - 0.5) * 2, 1) });
          }
        },
      },
    );

    this.stabilizedBlobs.set(clipId, stabilizedBlob);
    return stabilizedBlob;
  }

  removeStabilized(clipId: string): void {
    this.stabilizedBlobs.delete(clipId);
  }

  dispose(): void {
    this.stabilizedBlobs.clear();
    this.loaded = false;
    this.loading = null;
  }
}

let vidstabEngineInstance: VidstabEngine | null = null;

export function getVidstabEngine(): VidstabEngine {
  if (!vidstabEngineInstance) {
    vidstabEngineInstance = new VidstabEngine();
  }
  return vidstabEngineInstance;
}
