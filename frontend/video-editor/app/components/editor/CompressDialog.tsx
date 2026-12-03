// @ts-nocheck
import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { Button, Input, Progress, Modal, Radio, Alert, Tabs } from "antd";

import { Video, Loader2, X } from "@video-app/icons/lucide-compat";
import {
  computeCompressionPlan,
  estimateCompressedBytes,
  COMPRESSION_SIZE_PRESETS,
  downloadBlob,
  type CompressionSource,
  type CompressionQuality,
} from "@openreel/core";
import {
  probeCompressionSource,
  runCompression,
  formatBytes,
} from "../../services/video-compressor";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

interface CompressDialogProps {
  isOpen: boolean;
  onClose: () => void;
}
interface Preferences {
  mode: "quality" | "size";
  quality: CompressionQuality;
  sizePresetId: string;
  customMB: string;
}
const QUALITY_TIERS: {
  value: CompressionQuality;
  label: string;
  hint: string;
}[] = [
  { value: "light", label: "Light", hint: "Best quality" },
  { value: "balanced", label: "Balanced", hint: "≈720p" },
  { value: "strong", label: "Strong", hint: "Smallest" },
];
const MB = 1024 * 1024;
type AcquireEncoder = (controller: AbortController) => (() => void) | null;

export function CompressDialog({ isOpen, onClose }: CompressDialogProps) {
  const [preferences, setPreferences] = useState<Preferences>({
    mode: "quality",
    quality: "balanced",
    sizePresetId: "whatsapp",
    customMB: "",
  });
  // Keep the lease until the encoder acknowledges cancellation, including across
  // externally closed/reopened sessions. An aborted promise may still be running.
  const encoder = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  const [encoderBusy, setEncoderBusy] = useState(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      encoder.current?.abort();
    };
  }, []);
  const acquireEncoder = useCallback<AcquireEncoder>((controller) => {
    if (encoder.current) return null;
    encoder.current = controller;
    setEncoderBusy(true);
    return () => {
      if (encoder.current !== controller) return;
      encoder.current = null;
      if (mounted.current) setEncoderBusy(false);
    };
  }, []);
  return isOpen ? (
    <CompressionSession
      onClose={onClose}
      preferences={preferences}
      onPreferencesChange={setPreferences}
      encoderBusy={encoderBusy}
      acquireEncoder={acquireEncoder}
    />
  ) : null;
}

function CompressionSession({
  onClose,
  preferences,
  onPreferencesChange,
  encoderBusy,
  acquireEncoder,
}: {
  onClose: () => void;
  preferences: Preferences;
  onPreferencesChange: (value: Preferences) => void;
  encoderBusy: boolean;
  acquireEncoder: AcquireEncoder;
}) {
  const t = useT();
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const active = useRef(true);
  const probe = useRef<AbortController | null>(null);
  const job = useRef<AbortController | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [source, setSource] = useState<CompressionSource | null>(null);
  const [probing, setProbing] = useState(false);
  const [compressing, setCompressing] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [progress, setProgress] = useState(0);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      probe.current?.abort();
      job.current?.abort();
    };
  }, []);
  const { mode, quality, sizePresetId, customMB } = preferences;
  const update = (value: Partial<Preferences>) =>
    onPreferencesChange({ ...preferences, ...value });
  const resetSource = () => {
    probe.current?.abort();
    probe.current = null;
    setFile(null);
    setSource(null);
    setProbing(false);
    setError(null);
    setProgress(0);
    if (input.current) input.current.value = "";
  };
  const dismiss = () => {
    if (job.current) return;
    resetSource();
    onClose();
  };
  const handlePick = async (picked: File) => {
    if (job.current) return;
    probe.current?.abort();
    const controller = new AbortController();
    probe.current = controller;
    const ownsProbe = () =>
      active.current &&
      probe.current === controller &&
      !controller.signal.aborted;
    setFile(picked);
    setSource(null);
    setError(null);
    setProgress(0);
    setProbing(true);
    try {
      const result = await probeCompressionSource(picked, controller.signal);
      if (!ownsProbe()) return;
      setSource(result);
      if (!result) setError(translateNow("Couldn't read that video — try a different file."));
    } catch {
      if (ownsProbe())
        setError(translateNow("Couldn't read that video — try a different file."));
    } finally {
      if (ownsProbe()) {
        probe.current = null;
        setProbing(false);
      }
    }
  };
  const customValue = /^\d*\.?\d+$/.test(customMB.trim())
    ? Number(customMB.trim()) * MB
    : NaN;
  const targetBytes =
    sizePresetId === "custom"
      ? customValue
      : (COMPRESSION_SIZE_PRESETS.find((preset) => preset.id === sizePresetId)
          ?.bytes ?? NaN);
  const invalidSize =
    mode === "size" && (!Number.isFinite(targetBytes) || targetBytes <= 0);
  const plan = useMemo(
    () =>
      source && !invalidSize
        ? computeCompressionPlan(
            source,
            mode === "quality" ? { mode, quality } : { mode, targetBytes },
          )
        : null,
    [source, invalidSize, mode, quality, targetBytes],
  );
  const estimated = useMemo(
    () =>
      plan && source ? estimateCompressedBytes(plan, source.durationSec) : 0,
    [plan, source],
  );
  const savings =
    file && file.size > 0 && estimated > 0
      ? Math.round((1 - estimated / file.size) * 100)
      : 0;
  const handleCompress = async () => {
    if (!file || !source || !plan || probing || job.current) return;
    const controller = new AbortController();
    const release = acquireEncoder(controller);
    if (!release) return;
    job.current = controller;
    const ownsJob = () => active.current && job.current === controller;
    setCompressing(true);
    setCancelling(false);
    setProgress(0);
    setError(null);
    try {
      const blob = await runCompression(
        file,
        plan,
        (value) => {
          if (ownsJob() && !controller.signal.aborted && Number.isFinite(value))
            setProgress(Math.min(1, Math.max(0, value)));
        },
        controller.signal,
      );
      if (!ownsJob() || controller.signal.aborted) return;
      const base = file.name.replace(/\.[^.]+$/, "") || "video";
      downloadBlob(blob, `${base}-compressed.mp4`);
      resetSource();
      onClose();
    } catch (err) {
      if (
        ownsJob() &&
        !controller.signal.aborted &&
        (err as Error)?.name !== "AbortError"
      )
        setError(translateNow("Compression failed — try a lighter setting."));
    } finally {
      if (ownsJob()) {
        job.current = null;
        setCompressing(false);
        setCancelling(false);
      }
      release();
    }
  };
  const cardClass = (selected: boolean) =>
    cn(
      "relative flex min-w-0 cursor-pointer flex-col items-center gap-1 rounded-[7px] border bg-bg-1 p-3 text-center text-(--text-primary) transition-colors hover:bg-bg-2 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring",
      selected && "border-accent bg-selected shadow-[0_0_0_1px_var(--accent)]",
    );
  return (
    <Modal
  open={true}
  onCancel={() => ((open) => {
        if (!open) dismiss();
      })(false)}
  footer={null}
  title={null}
  width={512}
  closable={false}
  destroyOnHidden
  className="flex max-h-[calc(100dvh-32px)] w-[calc(100%_-_32px)] max-w-[512px] flex-col gap-0 overflow-hidden rounded-xl border-border bg-bg-1 p-0 text-(--text-primary)"
  open
>
        <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "shrink-0 border-b border-border px-5 py-4 text-left sm:text-left")}>
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <Video size={18} className="text-accent" aria-hidden />
              <h3 className={cn("m-0 text-lg font-semibold", "text-[15px] font-semibold")}>
                {t("Compress Video")}
              </h3>
            </div>
            <Button
              htmlType="button"
              type="text"
              
              className="h-7 w-7 text-(--text-primary)-2"
              aria-label={t("Close dialog")}
              disabled={compressing}
              onClick={dismiss}
            >
              <X size={16} aria-hidden />
            </Button>
          </div>
          <p className={cn("m-0 text-sm text-(--text-primary)-2", "sr-only")}>
            {t("Compress a video by quality or target file size.")}
          </p>
        </div>
        <div className="min-h-0 space-y-4 overflow-y-auto p-5">
          <input
            ref={input}
            type="file"
            accept="video/*"
            className="hidden"
            aria-hidden
            tabIndex={-1}
            disabled={compressing}
            onChange={(event) => {
              const picked = event.target.files?.[0];
              event.target.value = "";
              if (picked) void handlePick(picked);
            }}
          />
          <Button
            htmlType="button"
            type="default"
            aria-label={t("Video file")}
            disabled={compressing}
            onClick={() => input.current?.click()}
            onDragOver={(event) => {
              event.preventDefault();
            }}
            onDrop={(event) => {
              event.preventDefault();
              const picked = event.dataTransfer.files[0];
              if (picked && !job.current) void handlePick(picked);
            }}
            className="h-auto w-full flex-col gap-2 whitespace-normal rounded-lg border-dashed border-border bg-bg-2 px-4 py-6 text-(--text-primary) hover:bg-bg-3"
          >
            {probing ? (
              <Loader2
                size={24}
                className="animate-spin text-accent"
                aria-hidden
              />
            ) : (
              <Video size={24} className="text-(--text-primary)-2" aria-hidden />
            )}
            <span className="max-w-full truncate text-[13px] font-medium">
              {file?.name ?? t("Choose a video to compress…")}
            </span>
            <span className="text-[12px] font-normal text-(--text-primary)-2">
              {probing
                ? t("Reading…")
                : file
                  ? `${source ? `${source.width}×${source.height} · ` : ""}${formatBytes(file.size)}`
                  : t("Click to browse or drop a video file")}
            </span>
          </Button>
          {file && !compressing && (
            <div className="flex justify-end">
              <Button
                type="text"
                size="small"
                className="h-7 text-[12px] text-(--text-primary)-2"
                onClick={resetSource}
              >
                {t("Remove video")}
              </Button>
            </div>
          )}
          {source && !compressing && (
            <>
              <Tabs
  activeKey={mode}
  onChange={(key) => ((value) =>
                  update({ mode: value as Preferences["mode"] }))(key)}
  items={[
    { key: "quality", label: (<>{t("Quality")}</>) },
    { key: "size", label: (<>{t("Target size")}</>) }
  ]}
/>
              {plan && (
                <div className="rounded-[7px] border-border bg-bg-2 p-3 text-(--text-primary) shadow-none">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
                    <span className="text-(--text-primary)-2">{t("Estimated output")}</span>
                    <span className="font-semibold">
                      {plan.width}×{plan.height} · ~{formatBytes(estimated)}
                    </span>
                  </div>
                  {savings > 0 && file && (
                    <div className="mt-1 flex items-center justify-between gap-2 text-[12px]">
                      <span className="text-(--text-primary)-2">
                        {t("from")} {formatBytes(file.size)}
                      </span>
                      <span className="font-semibold text-accent">
                        -{savings}% smaller
                      </span>
                    </div>
                  )}
                </div>
              )}
            </>
          )}
          {compressing && (
            <div className="space-y-2">
              <div
                role="status"
                className="flex items-center gap-2 text-[13px] font-semibold text-(--text-primary)-2"
              >
                <Loader2
                  size={16}
                  className="animate-spin text-accent"
                  aria-hidden
                />
                {cancelling
                  ? t("Cancelling…")
                  : t("Compressing… {value}%", { value: String(Math.round(progress * 100)) })}
              </div>
              <Progress
                aria-label={t("Compression progress")}
                percent={(Math.round(progress * 100)) / (100) * 100}
                
              />
            </div>
          )}
          {encoderBusy && !compressing && (
            <p role="status" className="text-[12px] text-(--text-primary)-2">
              {t("Finishing previous cancellation…")}
            </p>
          )}
          {error && (
            <Alert type="info" className="rounded-[7px] border-status-error/25 bg-status-error/10 p-3 text-(--text-primary)" showIcon description={<>
                {error}
              </>} />
          )}
        </div>
        <div className={cn("mt-4 flex flex-row justify-end gap-2", "shrink-0 flex-row justify-end gap-2 border-t border-border px-5 py-3 sm:space-x-0")}>
          {compressing ? (
            <Button
              htmlType="button"
              type="text"
              size="small"
              disabled={cancelling}
              onClick={() => {
                job.current?.abort();
                setCancelling(true);
              }}
            >
              {t("Cancel")}
            </Button>
          ) : (
            <>
              <Button htmlType="button" type="text" size="small" onClick={dismiss}>
                {t("Close")}
              </Button>
              <Button type="primary"
                htmlType="button"
                size="small"
                disabled={!plan || probing || encoderBusy}
                onClick={() => {
                  void handleCompress();
                }}
                className="bg-accent text-accent-fg hover:bg-accent/90"
              >
                {t("Compress")}
              </Button>
            </>
          )}
        </div>
      </Modal>
  );
}
