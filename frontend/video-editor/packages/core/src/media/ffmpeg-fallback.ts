// @ts-nocheck
import type { ExportProgress } from "../export/types";
import { ensureFFmpegAvailable, probeMedia, runFFmpegJob } from "./ffmpeg-client";

interface AudioStreamInfo {
  index: number;
  codec: string;
  sampleRate: number;
  channels: number;
  channelLayout: string;
}

interface AudioProbeResult {
  audioStreamCount: number;
  streams: AudioStreamInfo[];
}

interface AudioExtractionOptions {
  onProgress?: (progress: ExportProgress) => void;
  /** Output channels (default 2). */
  channels?: number;
}

export interface ProxySettings {
  scale: number;
  preset: "ultrafast" | "fast" | "medium";
  crf: number;
  audioBitrate: number;
  maxWidth?: number;
  maxHeight?: number;
}

export const PROXY_PRESETS: Record<"low" | "medium" | "high", ProxySettings> = {
  low: {
    scale: 0.25,
    preset: "ultrafast",
    crf: 32,
    audioBitrate: 96,
    maxWidth: 960,
    maxHeight: 540,
  },
  medium: {
    scale: 0.5,
    preset: "fast",
    crf: 28,
    audioBitrate: 128,
    maxWidth: 1280,
    maxHeight: 720,
  },
  high: {
    scale: 0.75,
    preset: "medium",
    crf: 23,
    audioBitrate: 192,
    maxWidth: 1920,
    maxHeight: 1080,
  },
};

export const PROXY_THRESHOLDS = {
  /** Minimum pixel count to trigger proxy (4K = 3840 * 2160) */
  minPixelCount: 3840 * 2160,
  minDuration: 600,
  minFileSize: 500 * 1024 * 1024,
};

export interface TranscodeOptions {
  format?: "webm" | "mp4";
  videoCodec?: "libvpx-vp9" | "libx264";
  audioCodec?: "libopus" | "aac";
  videoBitrate?: string;
  audioBitrate?: string;
  enableRowMt?: boolean;
}

const DEFAULT_TRANSCODE_OPTIONS: Required<TranscodeOptions> = {
  format: "webm",
  videoCodec: "libvpx-vp9",
  audioCodec: "libopus",
  videoBitrate: "2M",
  audioBitrate: "128k",
  enableRowMt: true,
};

function abortError(): DOMException {
  return new DOMException("Aborted", "AbortError");
}

function toExportProgress(
  onProgress?: (progress: ExportProgress) => void,
): ((fraction: number) => void) | undefined {
  if (!onProgress) return undefined;
  return (fraction) => {
    const progress = Math.max(0, Math.min(1, fraction));
    onProgress({
      phase: progress < 1 ? "encoding" : "complete",
      progress,
      currentFrame: 0,
      totalFrames: 0,
      estimatedTimeRemaining: 0,
      bytesWritten: 0,
      currentBitrate: 0,
    });
  };
}

/**
 * 浏览器端原先依赖 ffmpeg.wasm；现在全部转发到本机 Go 后端的 ffmpeg 作业服务。
 * 对外方法签名保持不变，调用方无需改动。
 */
export class FFmpegFallback {
  private loaded = false;

  async load(signal?: AbortSignal): Promise<void> {
    if (signal?.aborted) throw abortError();
    await ensureFFmpegAvailable();
    if (signal?.aborted) throw abortError();
    this.loaded = true;
  }

  isLoaded(): boolean {
    return this.loaded;
  }

  terminate(): void {
    // 作业取消由每次调用传入的 AbortSignal 负责，这里不需要销毁常驻实例。
    this.loaded = false;
  }

  async transcodeToCompatible(
    file: File | Blob,
    onProgress?: (progress: ExportProgress) => void,
    options: TranscodeOptions = {},
  ): Promise<Blob> {
    await this.load();
    const opts = { ...DEFAULT_TRANSCODE_OPTIONS, ...options };
    return runFFmpegJob(
      "transcode",
      {
        container: opts.format,
        videoCodec: opts.videoCodec,
        videoBitrate: opts.videoBitrate,
        audioCodec: opts.audioCodec,
        audioBitrate: opts.audioBitrate,
        rowMt: opts.videoCodec === "libvpx-vp9" && opts.enableRowMt,
      },
      file,
      { onProgress: toExportProgress(onProgress) },
    );
  }

  async transcodeToMp4(
    file: File | Blob,
    onProgress?: (progress: ExportProgress) => void,
  ): Promise<Blob> {
    return this.transcodeToCompatible(file, onProgress, {
      format: "mp4",
      videoCodec: "libx264",
      audioCodec: "aac",
      videoBitrate: "5M",
      audioBitrate: "192k",
    });
  }

  async extractAudioAsWav(
    file: File | Blob,
    streamIndex?: number,
    options: AudioExtractionOptions = {},
  ): Promise<Blob> {
    await this.load();
    return runFFmpegJob(
      "extract-audio",
      {
        streamIndex,
        channels: options.channels ?? 2,
        sampleRate: 48000,
      },
      file,
      { onProgress: toExportProgress(options.onProgress) },
    );
  }

  async generateProxy(
    file: File | Blob,
    settings: Partial<ProxySettings> = {},
    onProgress?: (progress: ExportProgress) => void,
    signal?: AbortSignal,
  ): Promise<Blob> {
    if (signal?.aborted) throw abortError();
    await this.load(signal);
    const opts: ProxySettings = { ...PROXY_PRESETS.medium, ...settings };
    return runFFmpegJob(
      "proxy",
      {
        scale: opts.scale,
        preset: opts.preset,
        crf: opts.crf,
        audioBitrate: opts.audioBitrate,
        maxWidth: opts.maxWidth,
        maxHeight: opts.maxHeight,
      },
      file,
      { onProgress: toExportProgress(onProgress), signal },
    );
  }

  async generateProxyWithPreset(
    file: File | Blob,
    preset: "low" | "medium" | "high",
    onProgress?: (progress: ExportProgress) => void,
  ): Promise<Blob> {
    return this.generateProxy(file, PROXY_PRESETS[preset], onProgress);
  }

  async extractRange(
    file: File | Blob,
    startTime: number,
    endTime: number,
    onProgress?: (progress: ExportProgress) => void,
  ): Promise<Blob> {
    await this.load();
    return runFFmpegJob(
      "extract-range",
      { startTime, duration: Math.max(0, endTime - startTime) },
      file,
      { onProgress: toExportProgress(onProgress) },
    );
  }

  async getMetadata(file: File | Blob): Promise<{
    duration: number;
    width: number;
    height: number;
    hasVideo: boolean;
    hasAudio: boolean;
  }> {
    await this.load();
    const result = await probeMedia(file);
    return {
      duration: result.duration,
      width: result.width,
      height: result.height,
      hasVideo: result.hasVideo,
      hasAudio: result.hasAudio,
    };
  }

  async probeAudioStreams(file: File | Blob): Promise<AudioProbeResult> {
    await this.load();
    const result = await probeMedia(file);
    const streams: AudioStreamInfo[] = (result.audioStreams ?? []).map((stream) => ({
      index: stream.index,
      codec: stream.codec,
      sampleRate: stream.sampleRate,
      channels: stream.channels,
      channelLayout: stream.channelLayout ?? "",
    }));
    return { audioStreamCount: streams.length, streams };
  }

  shouldUseProxy(metadata: {
    width: number;
    height: number;
    duration: number;
    fileSize?: number;
  }): boolean {
    const pixelCount = metadata.width * metadata.height;
    if (pixelCount >= PROXY_THRESHOLDS.minPixelCount) {
      return true;
    }
    if (metadata.duration >= PROXY_THRESHOLDS.minDuration) {
      return true;
    }
    if (
      metadata.fileSize !== undefined &&
      metadata.fileSize >= PROXY_THRESHOLDS.minFileSize
    ) {
      return true;
    }

    return false;
  }

  getRecommendedProxyPreset(metadata: {
    width: number;
    height: number;
  }): "low" | "medium" | "high" {
    const pixelCount = metadata.width * metadata.height;

    // 8K or higher -> low quality proxy
    if (pixelCount >= 7680 * 4320) {
      return "low";
    }

    // 4K -> medium quality proxy
    if (pixelCount >= 3840 * 2160) {
      return "medium";
    }

    // Lower resolutions -> high quality proxy
    return "high";
  }

  async convertAudio(
    file: File | Blob,
    format: "mp3" | "wav" | "aac" | "ogg",
    options: {
      bitrate?: string;
      sampleRate?: number;
      channels?: number;
    } = {},
  ): Promise<Blob> {
    await this.load();
    return runFFmpegJob(
      "convert-audio",
      {
        format,
        bitrate: options.bitrate,
        sampleRate: options.sampleRate,
        channels: options.channels,
      },
      file,
    );
  }

  /**
   * 把 PCM WAV 编码成 AC-3 / E-AC-3 原始流（Dolby 导出）。
   * 参数直接传给后端，由后端拼出与旧 wasm 版本一致的 ffmpeg 参数。
   */
  async encodeAudioStream(
    wav: Uint8Array,
    params: {
      codec: "ac3" | "eac3";
      channels: number;
      bitrateKbps: number;
      sampleRate: number;
      dialnorm: number;
      muxer?: string;
      extension?: string;
    },
  ): Promise<Uint8Array> {
    await this.load();
    const blob = new Blob([wav], { type: "audio/wav" });
    const output = await runFFmpegJob(
      "encode-audio",
      {
        codec: params.codec,
        channels: params.channels > 2 ? 6 : 2,
        bitrateKbps: params.bitrateKbps,
        sampleRate: params.sampleRate === 44100 ? 44100 : 48000,
        dialnorm: params.dialnorm,
        muxer: params.muxer ?? params.codec,
        extension: params.extension ?? (params.codec === "eac3" ? "ec3" : "ac3"),
      },
      blob,
    );
    return new Uint8Array(await output.arrayBuffer());
  }

  async extractFrame(
    file: File | Blob,
    timestamp: number,
    format: "jpg" | "png" = "jpg",
  ): Promise<Blob> {
    await this.load();
    return runFFmpegJob("extract-frame", { timestamp, format }, file);
  }

  async encodeFrameSequence(
    _frames: AsyncIterable<{ image: ImageBitmap; frameIndex: number }>,
    _options: {
      width: number;
      height: number;
      frameRate: number;
      totalFrames: number;
      format?: "mp4" | "webm";
      videoBitrate?: string;
      audioBitrate?: string;
      audioBuffer?: AudioBuffer;
      writableStream?: FileSystemWritableFileStream;
    },
    _onProgress?: (progress: ExportProgress) => void,
  ): Promise<Blob | null> {
    throw new Error("encodeFrameSequence 已迁移到原生导出管线，不再由 FFmpegFallback 提供");
  }

  async exportVideoDirectly(
    _inputFile: File | Blob,
    _options: {
      startTime?: number;
      endTime?: number;
      width: number;
      height: number;
      frameRate: number;
      format?: "mp4" | "webm";
      videoBitrate?: string;
      audioBitrate?: string;
      speed?: number;
      writableStream?: FileSystemWritableFileStream;
      useStreamCopy?: boolean;
    },
    _onProgress?: (progress: ExportProgress) => void,
  ): Promise<Blob | null> {
    throw new Error("exportVideoDirectly 已迁移到原生导出管线，不再由 FFmpegFallback 提供");
  }

  async concatenateSegments(
    _segments: Blob[],
    _format: string = "mp4",
  ): Promise<Blob> {
    throw new Error("concatenateSegments 已迁移到原生拼接管线，不再由 FFmpegFallback 提供");
  }
}

let ffmpegInstance: FFmpegFallback | null = null;

export function getFFmpegFallback(): FFmpegFallback {
  if (!ffmpegInstance) {
    ffmpegInstance = new FFmpegFallback();
  }
  return ffmpegInstance;
}
