import type { Project } from "../types/project";
import type { EncoderBackend, EncoderBackendContext } from "./encoder-backend";
import type { ExportError, ExportErrorCode, ExportProgress, VideoExportSettings } from "./types";
import { effectiveRateControl } from "./types";
import { outputColorForExport } from "./color-output";
import { resolveEncoderChoice, type EncoderChoice } from "./encoder-choice";
import { trackHasAudioItems } from "../timeline/timeline-items";
import { isVrSequence } from "../vr/vr-properties";
import { ffmpegBackendUrl, getFFmpegAuthHeaders } from "../media/ffmpeg-client";
import { CpuFrameConverter } from "./yuv420-worker-client";
import { createI420Scratch, rgbaToI420Bt709, type I420Scratch } from "./yuv420-sdr";

type NativeVideoCodec = "h264" | "h265" | "vp8" | "vp9" | "av1";
type NativeFormat = "mp4" | "mov" | "webm" | "mkv";
type NativeRateControl = "quality" | "vbr" | "cbr";
type NativeEncodeMode = "fast" | "balanced" | "smallest";

interface NativeAudioPlan {
  readonly format: string;
  readonly encoder: string;
  readonly sampleRate: number;
  readonly channels: number;
  readonly bitrate: number;
  readonly bitDepth: number;
}

interface NativePlanDraft {
  readonly format: NativeFormat;
  readonly codec: NativeVideoCodec;
  readonly width: number;
  readonly height: number;
  readonly frameRate: number;
  readonly bitrate: number;
  readonly rateControl: NativeRateControl;
  readonly maxBitrate: number;
  readonly quality: number;
  readonly encodeMode: NativeEncodeMode;
  readonly keyframeInterval: number;
  readonly title: string;
  readonly audio: NativeAudioPlan | null;
}

interface NativePlan extends NativePlanDraft {
  readonly encoder: string;
  readonly available: string[];
  readonly platform: string;
}

function exportError(
  code: ExportErrorCode,
  message: string,
  phase: ExportProgress["phase"],
  recoverable = true,
): ExportError {
  return { code, message, phase, recoverable };
}

function abortError(): DOMException {
  return new DOMException("Aborted", "AbortError");
}

function isAbortError(error: unknown): boolean {
  return typeof error === "object" && error !== null && "name" in error && (error as { name?: string }).name === "AbortError";
}

function hasErrorCode(error: unknown): error is ExportError {
  return typeof error === "object" && error !== null && "code" in error && typeof (error as { code?: unknown }).code === "string";
}

async function responseError(response: Response): Promise<string> {
  try {
    const body = await response.json();
    return String(body?.error || body?.message || `HTTP ${response.status}`);
  } catch {
    return `HTTP ${response.status}`;
  }
}

function parseEnvelope<T>(body: any, response: Response): T {
  if (!response.ok || (typeof body?.code === "number" && body.code >= 400)) {
    throw new Error(String(body?.error || body?.message || `HTTP ${response.status}`));
  }
  return (body?.data ?? body) as T;
}

function projectHasAudio(project: Project): boolean {
  return project.timeline.tracks.some((track) => trackHasAudioItems(project, track.id));
}

function audioPlanFor(settings: VideoExportSettings, hasAudio: boolean): NativeAudioPlan | null | "unsupported" {
  if (!hasAudio) return null;
  const audio = settings.audioSettings;
  if (!audio) return "unsupported";
  if (audio.channels !== 1 && audio.channels !== 2) return "unsupported";
  if (audio.sampleRate !== 44100 && audio.sampleRate !== 48000 && audio.sampleRate !== 96000) return "unsupported";
  const base = {
    sampleRate: audio.sampleRate,
    channels: audio.channels,
    bitrate: audio.bitrate > 0 ? audio.bitrate : 192,
    bitDepth: audio.bitDepth || 16,
  };
  switch (audio.format) {
    case "aac":
      if (settings.format === "webm") return "unsupported";
      return { ...base, format: "aac", encoder: "aac" };
    case "mp3":
      if (settings.format === "webm") return "unsupported";
      return { ...base, format: "mp3", encoder: "libmp3lame" };
    case "ogg":
      if (settings.format === "mp4" || settings.format === "mov") return "unsupported";
      return { ...base, format: "ogg", encoder: "libvorbis" };
    case "flac":
      if (settings.format !== "mkv") return "unsupported";
      return { ...base, format: "flac", encoder: "flac" };
    case "wav": {
      if (settings.format !== "mkv" && settings.format !== "mov") return "unsupported";
      const encoder = audio.bitDepth === 24 ? "pcm_s24le" : audio.bitDepth === 32 ? "pcm_f32le" : "pcm_s16le";
      return { ...base, format: "wav", encoder };
    }
    case "ac3":
    case "eac3":
      if (settings.format === "webm") return "unsupported";
      return { ...base, format: audio.format, encoder: audio.format };
    default:
      return "unsupported";
  }
}

function normalizeNativeCodec(rawCodec: string, format: NativeFormat): NativeVideoCodec | null {
  switch (rawCodec) {
    case "h264":
      return format === "webm" ? null : "h264";
    case "h265":
    case "hevc":
      return format === "webm" ? null : "h265";
    case "vp8":
    case "vp9":
      return format === "webm" || format === "mkv" ? rawCodec : null;
    case "av1":
      return "av1";
    default:
      return null;
  }
}

function buildDraft(context: EncoderBackendContext): NativePlanDraft | null {
  const { settings, project } = context;
  const format = settings.format;
  if (format !== "mp4" && format !== "mov" && format !== "webm" && format !== "mkv") return null;
  const codec = normalizeNativeCodec(String(settings.codec), format);
  if (!codec) return null;
  if (settings.alpha) return null;
  if ((settings.colorDepth ?? 8) > 8) return null;
  if (settings.pixelFormat && settings.pixelFormat !== "yuv420") return null;
  if (settings.hdr && settings.hdr !== "none") return null;
  if (outputColorForExport(project, settings.hdr)) return null;
  if (settings.embedChapters) return null;
  if (settings.broadcast) return null;
  if (isVrSequence(project.settings)) return null;
  if (settings.captions?.tracks?.some((track) => track.embedded !== "none" || track.sidecar !== "none")) return null;
  if (!(settings.width > 0) || !(settings.height > 0) || settings.width % 2 !== 0 || settings.height % 2 !== 0) return null;
  if (!(settings.frameRate > 0)) return null;
  const audio = audioPlanFor(settings, projectHasAudio(project));
  if (audio === "unsupported") return null;
  const rawRateControl = effectiveRateControl(settings) as string;
  const rateControl: NativeRateControl = rawRateControl === "vbr" || rawRateControl === "vbr2" ? "vbr" : rawRateControl === "cbr" ? "cbr" : "quality";
  const bitrate = settings.bitrate > 0 ? settings.bitrate : 5000;
  const maxBitrate = settings.maxBitrate && settings.maxBitrate > 0 ? settings.maxBitrate : Math.round(bitrate * 1.5);
  const encodeMode = settings.encodeMode === "fast" || settings.encodeMode === "smallest" ? settings.encodeMode : "balanced";
  const keyframeInterval = settings.keyframeInterval > 0 ? Math.round(settings.keyframeInterval) : 60;
  const quality = settings.quality > 0 ? settings.quality : 80;
  return {
    format,
    codec,
    width: Math.round(settings.width),
    height: Math.round(settings.height),
    frameRate: settings.frameRate,
    bitrate: Math.round(bitrate),
    rateControl,
    maxBitrate: Math.round(maxBitrate),
    quality,
    encodeMode,
    keyframeInterval,
    title: project.name || "export",
    audio,
  };
}

function conversionPoolSize(width: number, height: number): number {
  const cores = typeof navigator !== "undefined" && navigator.hardwareConcurrency ? navigator.hardwareConcurrency : 4;
  const max = width * height > 1920 * 1080 ? 2 : 3;
  return Math.max(1, Math.min(max, Math.max(1, Math.floor(cores / 2))));
}

export class FfmpegExportBackend implements EncoderBackend {
  readonly requiresWebCodecsClamping = false;
  readonly needsFrameThrottling = false;
  readonly normalizesProResToH264 = false;
  readonly audioBeforeVideo = true;
  readonly supportsPipelining = true;
  readonly drivesExternalEncoder = true;

  private readonly plan: NativePlan;
  private readonly abortController = new AbortController();
  private frameChain: Promise<void> = Promise.resolve();
  private audioChain: Promise<void> = Promise.resolve();
  private writableStream: FileSystemWritableFileStream | null = null;
  private sessionId: string | null = null;
  private aborted = false;
  private bytesWritten = 0;
  private canvas: OffscreenCanvas | HTMLCanvasElement | null = null;
  private canvasContext: OffscreenCanvasRenderingContext2D | CanvasRenderingContext2D | null = null;
  private frameConverter: CpuFrameConverter | null = null;
  private i420Scratch: I420Scratch | null = null;

  private constructor(plan: NativePlan) {
    this.plan = plan;
  }

  static async create(context: EncoderBackendContext): Promise<FfmpegExportBackend | null> {
    const draft = buildDraft(context);
    if (!draft) return null;
    const apiCodec = draft.codec === "h265" ? "hevc" : draft.codec;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 30_000);
    let data: { platform?: unknown; available?: unknown };
    try {
      const response = await fetch(
        ffmpegBackendUrl(`/api/ffmpeg/export/encoders?codec=${encodeURIComponent(apiCodec)}`),
        { headers: getFFmpegAuthHeaders(), signal: controller.signal },
      );
      const body = await response.json().catch(() => ({}));
      if (!response.ok || (typeof body?.code === "number" && body.code >= 400)) return null;
      data = (body?.data ?? body) as { platform?: unknown; available?: unknown };
    } catch {
      return null;
    } finally {
      clearTimeout(timer);
    }
    if (!data || !Array.isArray(data.available)) return null;
    const platform = typeof data.platform === "string" ? data.platform : "win32";
    const available = data.available.filter((value): value is string => typeof value === "string");
    let encoder: string | null = null;
    if (draft.codec === "vp8") {
      encoder = available.includes("libvpx") ? "libvpx" : null;
    } else if (draft.codec === "vp9") {
      encoder = available.includes("libvpx-vp9") ? "libvpx-vp9" : null;
    } else {
      const choice = (context.settings.encoderChoice ?? "auto") as EncoderChoice;
      const resolved = resolveEncoderChoice({
        codec: draft.codec === "h265" ? "h265" : draft.codec,
        choice,
        platform,
        available,
      });
      encoder = resolved.encoder;
    }
    if (!encoder) return null;
    if (draft.audio && !available.includes(draft.audio.encoder)) return null;
    return new FfmpegExportBackend({ ...draft, encoder, available, platform });
  }

  private requireSessionId(): string {
    if (!this.sessionId) {
      throw exportError("ENCODER_INIT_FAILED", "ffmpeg 导出会话尚未启动", "preparing", false);
    }
    return this.sessionId;
  }

  private closeFrame(frame: ImageBitmap): void {
    try {
      frame.close();
    } catch {
    }
  }

  private initCanvas(): OffscreenCanvasRenderingContext2D | CanvasRenderingContext2D {
    if (this.canvasContext) return this.canvasContext;
    const { width, height } = this.plan;
    if (typeof OffscreenCanvas !== "undefined") {
      const canvas = new OffscreenCanvas(width, height);
      this.canvas = canvas;
      this.canvasContext = canvas.getContext("2d", { willReadFrequently: true });
    } else {
      const canvas = document.createElement("canvas");
      canvas.width = width;
      canvas.height = height;
      this.canvas = canvas;
      this.canvasContext = canvas.getContext("2d", { willReadFrequently: true });
    }
    if (!this.canvasContext) {
      throw new Error("无法创建用于导出帧的画布");
    }
    return this.canvasContext;
  }

  private readFrameI420(frame: ImageBitmap): ArrayBuffer {
    const { width, height } = this.plan;
    try {
      const context = this.initCanvas();
      context.drawImage(frame, 0, 0, width, height);
      const pixels = context.getImageData(0, 0, width, height);
      this.closeFrame(frame);
      if (!this.i420Scratch) this.i420Scratch = createI420Scratch(width, height);
      return rgbaToI420Bt709(pixels.data, width, height, undefined, this.i420Scratch);
    } catch (error) {
      this.closeFrame(frame);
      throw error;
    }
  }

  private interleaveAudio(buffer: AudioBuffer): Uint8Array {
    const audioPlan = this.plan.audio;
    if (!audioPlan) return new Uint8Array(0);
    if (buffer.sampleRate !== audioPlan.sampleRate) {
      throw exportError("AUDIO_ENCODE_FAILED", `音频采样率不一致：${buffer.sampleRate}≠${audioPlan.sampleRate}`, "encoding", false);
    }
    if (buffer.numberOfChannels !== audioPlan.channels) {
      throw exportError("AUDIO_ENCODE_FAILED", `音频声道数不一致：${buffer.numberOfChannels}≠${audioPlan.channels}`, "encoding", false);
    }
    const channels = buffer.numberOfChannels;
    const frames = buffer.length;
    const interleaved = new Float32Array(frames * channels);
    for (let channel = 0; channel < channels; channel++) {
      const source = buffer.getChannelData(channel);
      let offset = channel;
      for (let i = 0; i < frames; i++, offset += channels) {
        interleaved[offset] = source[i];
      }
    }
    return new Uint8Array(interleaved.buffer, interleaved.byteOffset, interleaved.byteLength);
  }

  async start(
    _settings: VideoExportSettings,
    _project: Project,
    writableStream?: FileSystemWritableFileStream,
  ): Promise<void> {
    if (!writableStream) {
      throw exportError("MUXER_ERROR", "没有可写入的目标文件", "preparing", false);
    }
    this.writableStream = writableStream;
    const payload = {
      format: this.plan.format,
      codec: this.plan.codec,
      encoder: this.plan.encoder,
      width: this.plan.width,
      height: this.plan.height,
      frameRate: this.plan.frameRate,
      bitrate: this.plan.bitrate,
      rateControl: this.plan.rateControl,
      maxBitrate: this.plan.maxBitrate,
      quality: this.plan.quality,
      encodeMode: this.plan.encodeMode,
      keyframeInterval: this.plan.keyframeInterval,
      title: this.plan.title,
      frameFormat: "i420",
      audio: this.plan.audio ? {
        format: this.plan.audio.format,
        encoder: this.plan.audio.encoder,
        sampleRate: this.plan.audio.sampleRate,
        channels: this.plan.audio.channels,
        bitrate: this.plan.audio.bitrate,
        bitDepth: this.plan.audio.bitDepth,
      } : undefined,
    };
    this.frameConverter = await CpuFrameConverter.create(conversionPoolSize(this.plan.width, this.plan.height));
    try {
      const response = await fetch(ffmpegBackendUrl("/api/ffmpeg/export"), {
        method: "POST",
        headers: { ...getFFmpegAuthHeaders(), "Content-Type": "application/json" },
        body: JSON.stringify(payload),
        signal: this.abortController.signal,
      });
      const body = await response.json().catch(() => ({}));
      const data = parseEnvelope<{ id?: string }>(body, response);
      if (!data?.id) throw new Error("ffmpeg 服务未返回导出会话 ID");
      this.sessionId = data.id;
    } catch (error) {
      this.frameConverter?.dispose();
      this.frameConverter = null;
      if (this.aborted || isAbortError(error)) throw abortError();
      if (hasErrorCode(error)) throw error;
      throw exportError(
        "ENCODER_INIT_FAILED",
        `无法启动 ffmpeg 编码器 ${this.plan.encoder}：${error instanceof Error ? error.message : String(error)}`,
        "preparing",
        true,
      );
    }
  }

  addVideoFrame(frame: ImageBitmap, _timestampSec: number, _durationSec: number): Promise<void> {
    if (this.aborted) {
      this.closeFrame(frame);
      return Promise.reject(abortError());
    }
    let conversion: Promise<ArrayBuffer>;
    if (this.frameConverter) {
      conversion = this.frameConverter.convert(frame, this.plan.width, this.plan.height);
      conversion.catch(() => undefined);
    } else {
      try {
        conversion = Promise.resolve(this.readFrameI420(frame));
      } catch (error) {
        return Promise.reject(exportError("FRAME_ENCODE_FAILED", error instanceof Error ? error.message : String(error), "encoding", true));
      }
    }
    const run = this.frameChain.then(async () => {
      if (this.aborted) throw abortError();
      const id = this.requireSessionId();
      try {
        const buffer = await conversion;
        if (this.aborted) throw abortError();
        const response = await fetch(ffmpegBackendUrl(`/api/ffmpeg/export/${id}/frames`), {
          method: "POST",
          headers: { ...getFFmpegAuthHeaders(), "Content-Type": "application/octet-stream" },
          body: buffer,
          signal: this.abortController.signal,
        });
        if (!response.ok) {
          throw exportError("FRAME_ENCODE_FAILED", await responseError(response), "encoding", true);
        }
        const body = await response.json().catch(() => ({}));
        const outputBytes = Number(body?.data?.outputBytes);
        if (Number.isFinite(outputBytes) && outputBytes > 0) this.bytesWritten = outputBytes;
      } catch (error) {
        if (this.aborted || isAbortError(error)) throw abortError();
        if (hasErrorCode(error)) throw error;
        throw exportError("FRAME_ENCODE_FAILED", error instanceof Error ? error.message : String(error), "encoding", true);
      }
    });
    this.frameChain = run.catch(() => undefined);
    return run;
  }

  addAudioBuffer(buffer: AudioBuffer): Promise<void> {
    if (!this.plan.audio) return Promise.resolve();
    if (this.aborted) return Promise.reject(abortError());
    const run = this.audioChain.then(async () => {
      if (this.aborted) throw abortError();
      const id = this.requireSessionId();
      try {
        const bytes = this.interleaveAudio(buffer);
        if (!bytes.byteLength) return;
        const response = await fetch(ffmpegBackendUrl(`/api/ffmpeg/export/${id}/audio`), {
          method: "POST",
          headers: { ...getFFmpegAuthHeaders(), "Content-Type": "application/octet-stream" },
          body: bytes as unknown as BodyInit,
          signal: this.abortController.signal,
        });
        if (!response.ok) {
          throw exportError("AUDIO_ENCODE_FAILED", await responseError(response), "encoding", true);
        }
      } catch (error) {
        if (this.aborted || isAbortError(error)) throw abortError();
        if (hasErrorCode(error)) throw error;
        throw exportError("AUDIO_ENCODE_FAILED", error instanceof Error ? error.message : String(error), "encoding", true);
      }
    });
    this.audioChain = run.catch(() => undefined);
    return run;
  }

  async closeAudio(): Promise<void> {
    await this.audioChain;
  }

  getBytesWritten(): number {
    return this.bytesWritten;
  }

  private async dropSession(): Promise<void> {
    const id = this.sessionId;
    this.sessionId = null;
    if (!id) return;
    try {
      await fetch(ffmpegBackendUrl(`/api/ffmpeg/export/${id}`), {
        method: "DELETE",
        headers: getFFmpegAuthHeaders(),
      });
    } catch {
    }
  }

  async finalize(): Promise<void> {
    await this.frameChain;
    await this.audioChain;
    this.frameConverter?.dispose();
    this.frameConverter = null;
    if (this.aborted) throw abortError();
    const id = this.requireSessionId();
    try {
      const finishResponse = await fetch(ffmpegBackendUrl(`/api/ffmpeg/export/${id}/finish`), {
        method: "POST",
        headers: { ...getFFmpegAuthHeaders(), "Content-Type": "application/json" },
        body: "{}",
        signal: this.abortController.signal,
      });
      if (!finishResponse.ok) {
        throw exportError("MUXER_ERROR", await responseError(finishResponse), "muxing", true);
      }
      const downloadResponse = await fetch(ffmpegBackendUrl(`/api/ffmpeg/export/${id}/output`), {
        headers: getFFmpegAuthHeaders(),
        signal: this.abortController.signal,
      });
      if (!downloadResponse.ok) {
        throw exportError("MUXER_ERROR", await responseError(downloadResponse), "muxing", true);
      }
      const writable = this.writableStream;
      if (!writable) throw exportError("MUXER_ERROR", "目标文件已关闭", "muxing", false);
      let total = 0;
      const reader = downloadResponse.body?.getReader();
      if (reader) {
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          if (value && value.byteLength) {
            await writable.write(value as unknown as FileSystemWriteChunkType);
            total += value.byteLength;
          }
        }
      } else {
        const data = new Uint8Array(await downloadResponse.arrayBuffer());
        await writable.write(data as unknown as FileSystemWriteChunkType);
        total = data.byteLength;
      }
      await writable.close();
      this.writableStream = null;
      this.bytesWritten = total;
      await this.dropSession();
    } catch (error) {
      if (this.aborted || isAbortError(error)) throw abortError();
      if (hasErrorCode(error)) throw error;
      throw exportError("MUXER_ERROR", error instanceof Error ? error.message : String(error), "muxing", true);
    }
  }

  async abort(): Promise<void> {
    this.aborted = true;
    this.abortController.abort();
    this.frameConverter?.dispose();
    this.frameConverter = null;
    await this.dropSession();
    const writable = this.writableStream;
    this.writableStream = null;
    if (writable) {
      try { await writable.abort(); } catch {}
    }
  }
}
