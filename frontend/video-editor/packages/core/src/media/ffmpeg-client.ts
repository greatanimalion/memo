// @ts-nocheck
// 渲染进程访问本机 Go 后端 ffmpeg 作业服务的客户端。
// 不依赖 Electron/Node，可直接在 WebView 主线程或 Worker 中使用（需先注入 baseUrl/token）。

export interface FFmpegBackendConfig {
  baseUrl: string;
  token?: string;
}

export interface FFmpegStatus {
  available: boolean;
  path: string;
  source: string;
  version: string;
  ffprobe?: string;
  error?: string;
}

export interface FFmpegStreamInfo {
  index: number;
  type: string;
  codec: string;
  sampleRate: number;
  channels: number;
  channelLayout?: string;
  language?: string;
  width?: number;
  height?: number;
}

export interface FFmpegProbeResult {
  duration: number;
  width: number;
  height: number;
  hasVideo: boolean;
  hasAudio: boolean;
  streams: FFmpegStreamInfo[];
  audioStreams: FFmpegStreamInfo[];
  audioStreamCount: number;
}

export type FFmpegJobState = "queued" | "running" | "completed" | "failed" | "canceled";

export interface FFmpegJobInfo {
  id: string;
  op: string;
  state: FFmpegJobState;
  progress: number;
  error: string;
  outputName: string;
  mime: string;
  result?: unknown;
}

export interface RunFFmpegOptions {
  onProgress?: (progress: number) => void;
  signal?: AbortSignal;
}

let backendOverride: Partial<FFmpegBackendConfig> = {};
let availableCheck: Promise<void> | null = null;

function currentBackend(): FFmpegBackendConfig {
  const injected = (globalThis as any).__OPENREEL_FFMPEG_BACKEND__ as
    | Partial<FFmpegBackendConfig>
    | undefined;
  return {
    baseUrl: backendOverride.baseUrl || injected?.baseUrl || "http://127.0.0.1:32068",
    token: backendOverride.token ?? injected?.token ?? "",
  };
}

/** 由宿主应用启动时注入实际端口与访问令牌。 */
export function getFFmpegBackendConfig(): FFmpegBackendConfig {
  return currentBackend();
}

export function ffmpegBackendUrl(path: string): string {
  return backendUrl(path);
}

export function getFFmpegAuthHeaders(): Record<string, string> {
  return authHeaders();
}

export function configureFFmpegBackend(config: Partial<FFmpegBackendConfig>): void {
  backendOverride = { ...backendOverride, ...config };
  (globalThis as any).__OPENREEL_FFMPEG_BACKEND__ = { ...currentBackend() };
  availableCheck = null;
}

function authHeaders(): Record<string, string> {
  const { token } = currentBackend();
  return token ? { Authorization: `Bearer ${token}` } : {};
}

function backendUrl(path: string): string {
  return `${currentBackend().baseUrl.replace(/\/+$/, "")}${path}`;
}

async function readBody(response: Response): Promise<any> {
  try {
    return await response.json();
  } catch {
    return {};
  }
}

async function requestJson<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(backendUrl(path), {
    ...init,
    headers: {
      ...authHeaders(),
      ...(init?.headers ?? {}),
    },
  });
  const body = await readBody(response);
  if (!response.ok || (typeof body?.code === "number" && body.code >= 400)) {
    throw new Error(body?.error || `请求失败（HTTP ${response.status}）`);
  }
  return body?.data as T;
}

function abortError(): DOMException {
  return new DOMException("Aborted", "AbortError");
}

function throwIfAborted(signal?: AbortSignal): void {
  if (signal?.aborted) throw abortError();
}

function delay(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(abortError());
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(timer);
      reject(abortError());
    };
    signal?.addEventListener("abort", onAbort, { once: true });
  });
}

function fileNameFor(file: File | Blob): string {
  const name = (file as File).name;
  if (name) return name;
  const type = file.type || "";
  if (type.includes("mp4")) return "input.mp4";
  if (type.includes("webm")) return "input.webm";
  if (type.includes("quicktime") || type.includes("mov")) return "input.mov";
  if (type.includes("wav")) return "input.wav";
  if (type.includes("mpeg") || type.includes("mp3")) return "input.mp3";
  if (type.includes("aac")) return "input.aac";
  if (type.includes("ogg")) return "input.ogg";
  return "input.bin";
}

/** 检查后端是否找到了可用的 ffmpeg；结果会缓存，设置变更后可重新配置以重置。 */
export function ensureFFmpegAvailable(): Promise<void> {
  if (!availableCheck) {
    availableCheck = requestJson<FFmpegStatus>("/api/ffmpeg/status")
      .then((status) => {
        if (!status?.available) {
          throw new Error(status?.error || "未找到 ffmpeg，请在设置中指定路径或将其加入 PATH");
        }
      })
      .catch((error) => {
        availableCheck = null;
        throw error;
      });
  }
  return availableCheck;
}

export async function getFFmpegStatus(): Promise<FFmpegStatus> {
  return requestJson<FFmpegStatus>("/api/ffmpeg/status");
}

/** 上传媒体并同步返回探测结果。 */
export async function probeMedia(file: File | Blob, signal?: AbortSignal): Promise<FFmpegProbeResult> {
  throwIfAborted(signal);
  const form = new FormData();
  form.append("input", file, fileNameFor(file));
  return requestJson<FFmpegProbeResult>("/api/ffmpeg/probe", { method: "POST", body: form, signal });
}

async function getJob(id: string, signal?: AbortSignal): Promise<FFmpegJobInfo> {
  return requestJson<FFmpegJobInfo>(`/api/ffmpeg/jobs/${id}`, { signal });
}

async function dropJob(id: string): Promise<void> {
  try {
    await fetch(backendUrl(`/api/ffmpeg/jobs/${id}`), {
      method: "DELETE",
      headers: authHeaders(),
    });
  } catch {
    // 清理失败交给后端 TTL 处理
  }
}

/**
 * 提交一个 ffmpeg 作业，轮询进度直到完成，然后下载产物。
 * 无论成功、失败还是取消，都会尽量清理后端作业目录。
 */
export async function runFFmpegJob(
  op: string,
  params: Record<string, unknown>,
  input: File | Blob,
  options: RunFFmpegOptions = {},
): Promise<Blob> {
  throwIfAborted(options.signal);

  const form = new FormData();
  form.append("op", op);
  form.append("params", JSON.stringify(params));
  form.append("input", input, fileNameFor(input));

  const created = await requestJson<{ jobId: string }>("/api/ffmpeg/jobs", {
    method: "POST",
    body: form,
    signal: options.signal,
  });
  const jobId = created?.jobId;
  if (!jobId) throw new Error("后端未返回 jobId");

  try {
    for (;;) {
      throwIfAborted(options.signal);
      const info = await getJob(jobId, options.signal);
      if (info.state === "completed") {
        options.onProgress?.(1);
        break;
      }
      if (info.state === "failed") {
        throw new Error(info.error || "ffmpeg 执行失败");
      }
      if (info.state === "canceled") {
        throw abortError();
      }
      options.onProgress?.(Math.max(0, Math.min(1, (info.progress ?? 0) / 100)));
      await delay(250, options.signal);
    }

    const response = await fetch(backendUrl(`/api/ffmpeg/jobs/${jobId}/output`), {
      headers: authHeaders(),
      signal: options.signal,
    });
    if (!response.ok) {
      const body = await readBody(response);
      throw new Error(body?.error || `下载产物失败（HTTP ${response.status}）`);
    }
    const blob = await response.blob();
    return blob;
  } catch (error) {
    if (options.signal?.aborted) {
      void dropJob(jobId);
      throw abortError();
    }
    throw error;
  } finally {
    void dropJob(jobId);
  }
}
