import React, { useEffect, useState } from "react";
import { VideoCameraOutlined } from "@ant-design/icons";
import {
  getFFmpegStatus,
  saveFFmpegConfig,
  selectFFmpegBinary,
  testFFmpeg,
  type FFmpegStatus,
} from "@renderer/services/ffmpeg";

const sourceLabel: Record<string, string> = {
  setting: "设置路径",
  path: "系统 PATH",
  common: "常见安装目录",
  bundled: "应用内置",
  none: "未找到",
};

const FFmpegSettings: React.FC = () => {
  const [path, setPath] = useState("");
  const [status, setStatus] = useState<FFmpegStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  const applyStatus = (next: FFmpegStatus) => {
    setStatus(next);
    if (next.source === "setting") {
      setPath(next.path);
    }
  };

  useEffect(() => {
    getFFmpegStatus()
      .then(applyStatus)
      .catch((err: Error) => setError(err.message));
  }, []);

  const run = async (action: () => Promise<FFmpegStatus>, success: string) => {
    setBusy(true);
    setMessage("");
    setError("");
    try {
      const next = await action();
      applyStatus(next);
      setMessage(success);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleBrowse = async () => {
    setError("");
    try {
      const picked = await selectFFmpegBinary();
      if (picked) setPath(picked);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const available = Boolean(status?.available);

  return (
    <div className="rounded-2xl p-6 shadow-lg" style={{ backgroundColor: "var(--bg-primary)" }}>
      <div className="flex items-center gap-3 mb-6">
        <VideoCameraOutlined className="text-2xl" style={{ color: "var(--accent-color)" }} />
        <h2 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>FFmpeg</h2>
      </div>

      <p className="text-sm mb-4" style={{ color: "var(--text-secondary)" }}>
        视频转码、代理生成、音轨提取与稳定化需要本机的 ffmpeg。留空则自动从系统 PATH 和常见目录检测。
      </p>

      <label className="block text-sm font-medium mb-2" style={{ color: "var(--text-secondary)" }}>
        ffmpeg 可执行文件路径
      </label>
      <div className="flex flex-col gap-3 md:flex-row">
        <input
          value={path}
          onChange={(event) => setPath(event.target.value)}
          placeholder={
            status?.available && status.source !== "setting"
              ? `自动检测：${status.path}`
              : "例如 C:\\ffmpeg\\bin\\ffmpeg.exe"
          }
          className="flex-1 px-3 py-2 rounded-lg text-sm outline-none"
          style={{
            backgroundColor: "var(--bg-secondary)",
            color: "var(--text-primary)",
            border: "1px solid var(--border-color, rgba(127,127,127,0.3))",
          }}
        />
        <div className="flex gap-2">
          <button
            onClick={handleBrowse}
            disabled={busy}
            className="px-4 py-2 rounded-lg text-sm cursor-pointer disabled:opacity-50"
            style={{ backgroundColor: "var(--bg-secondary)", color: "var(--text-primary)" }}
          >
            浏览
          </button>
          <button
            onClick={() => run(() => testFFmpeg(path), "检测通过")}
            disabled={busy || !path.trim()}
            className="px-4 py-2 rounded-lg text-sm cursor-pointer disabled:opacity-50"
            style={{ backgroundColor: "var(--bg-secondary)", color: "var(--text-primary)" }}
          >
            检测
          </button>
          <button
            onClick={() => run(() => saveFFmpegConfig(path), "已保存")}
            disabled={busy}
            className="px-4 py-2 rounded-lg text-sm cursor-pointer disabled:opacity-50"
            style={{ backgroundColor: "var(--accent-color)", color: "#fff" }}
          >
            保存
          </button>
          <button
            onClick={() => run(() => saveFFmpegConfig(""), "已切换为自动检测")}
            disabled={busy}
            className="px-4 py-2 rounded-lg text-sm cursor-pointer disabled:opacity-50"
            style={{ backgroundColor: "var(--bg-secondary)", color: "var(--text-primary)" }}
          >
            自动检测
          </button>
        </div>
      </div>

      <div className="mt-4 text-sm space-y-1" style={{ color: "var(--text-secondary)" }}>
        <div>
          状态：{" "}
          <span style={{ color: available ? "#22c55e" : "#ef4444" }}>
            {available ? "可用" : "不可用"}
          </span>
          {status?.source ? `（来源：${sourceLabel[status.source] ?? status.source}）` : ""}
        </div>
        {status?.version ? <div>版本：{status.version}</div> : null}
        {status?.path ? <div className="break-all">路径：{status.path}</div> : null}
        {status?.ffprobe ? <div className="break-all">ffprobe：{status.ffprobe}</div> : null}
        {status?.error ? <div style={{ color: "#ef4444" }}>{status.error}</div> : null}
        {message ? <div style={{ color: "#22c55e" }}>{message}</div> : null}
        {error ? <div style={{ color: "#ef4444" }}>{error}</div> : null}
      </div>
    </div>
  );
};

export default FFmpegSettings;
