import { getApiBase, getAuthHeaders } from "@renderer/utils/apiBase";

export interface FFmpegStatus {
  available: boolean;
  path: string;
  source: "setting" | "path" | "bundled" | "common" | "none" | string;
  version: string;
  ffprobe?: string;
  error?: string;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${getApiBase()}${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...getAuthHeaders(),
      ...(init?.headers ?? {}),
    },
  });

  let body: any = {};
  try {
    body = await response.json();
  } catch {
    // ignore non-JSON body
  }

  if (!response.ok || (typeof body?.code === "number" && body.code >= 400)) {
    throw new Error(body?.error || `请求失败（HTTP ${response.status}）`);
  }
  return body?.data as T;
}

export function getFFmpegStatus(): Promise<FFmpegStatus> {
  return request<FFmpegStatus>("/api/ffmpeg/status");
}

export function saveFFmpegConfig(path: string): Promise<FFmpegStatus> {
  return request<FFmpegStatus>("/api/ffmpeg/config", {
    method: "PUT",
    body: JSON.stringify({ path }),
  });
}

export function testFFmpeg(path: string): Promise<FFmpegStatus> {
  return request<FFmpegStatus>("/api/ffmpeg/test", {
    method: "POST",
    body: JSON.stringify({ path }),
  });
}

/** 调用 Wails 原生文件选择框；非桌面环境返回空字符串。 */
export async function selectFFmpegBinary(): Promise<string> {
  const app = (window as any)?.go?.main?.App;
  if (typeof app?.SelectFFmpegBinary !== "function") return "";
  return app.SelectFFmpegBinary();
}
