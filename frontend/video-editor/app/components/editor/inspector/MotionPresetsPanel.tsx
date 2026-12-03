// @ts-nocheck
import React, {
  memo,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  EffectLivePreview,
  EffectPreviewProvider,
  useLivePreviewActivity,
} from "../panels/effect-previews/EffectLivePreview";
import { motionPreviewDef, type MotionPreviewTarget } from "../panels/effect-previews/kind-defs";
import { Button, Input, Slider, Tabs } from "antd";

import {
  ArrowRight,
  ArrowLeft,
  Zap,
  RefreshCw,
  Check,
} from "@video-app/icons/lucide-compat";
import { useProjectStore } from "../../../stores/project-store";
import { useUIStore } from "../../../stores/ui-store";
import { useTimelineStore } from "../../../stores/timeline-store";
import { toast } from "../../../stores/notification-store";
import {
  getPresetLibrary,
  type MotionPreset,
  type PresetCategory,
} from "../../../services/motion-presets";
import {
  applyMotionPreset,
  boundedMotionPresetDuration,
  MOTION_PRESET_PREFIX,
  removeMotionPresetCategory,
  resolveMotionPresetTarget,
  type MotionPresetScope,
  type MotionPresetTarget,
} from "../../../services/motion-preset-application";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

const CATEGORY_CONFIG = [
  { id: "entrance", name: "In", icon: ArrowRight },
  { id: "exit", name: "Out", icon: ArrowLeft },
  { id: "emphasis", name: "Emphasis", icon: Zap },
  { id: "transition", name: "Transition", icon: RefreshCw },
] as const;

const PresetCard = memo(function PresetCard({
  preset,
  duration,
  target,
  isApplied,
  disabled,
  onApply,
}: {
  preset: MotionPreset;
  duration: number;
  target: MotionPreviewTarget;
  isApplied: boolean;
  disabled: boolean;
  onApply: (preset: MotionPreset) => void;
}) {
  const t = useT();
  const { active, handlers } = useLivePreviewActivity();
  const def = useMemo(() => motionPreviewDef(preset, duration, target), [preset, duration, target]);
  return (
    <Button
      type="text"
      htmlType="button"
      disabled={disabled}
      aria-label={t("Apply {name}", { name: preset.name })}
      aria-pressed={isApplied}
      onClick={() => onApply(preset)}
      {...handlers}
      className={cn(
        "group/card relative block h-auto min-w-0 overflow-hidden whitespace-normal rounded-[7px] border bg-bg-2 p-0 text-left hover:border-primary/50",
        isApplied ? "border-primary bg-primary/10" : "border-border",
      )}
    >
      <div
        data-motion-preview={preset.id}
        className="relative aspect-video overflow-hidden bg-bg-3"
      >
        <EffectLivePreview def={def} active={active} />
        {isApplied ? (
          <Check
            size={14}
            aria-hidden
            className="absolute right-2 top-2 text-primary"
          />
        ) : (
          <span className="pointer-events-none absolute bottom-1 right-1 rounded bg-primary px-1.5 py-0.5 text-[9px] font-medium text-white opacity-0 group-hover/card:opacity-100">
            {t("Apply")}
          </span>
        )}
      </div>
      <div className="p-2">
        <span className="block truncate text-[10px] font-medium text-(--text-primary)">
          {preset.name}
        </span>
        <span className="text-[8px] font-normal text-(--text-primary)-2">
          {Number(duration.toFixed(2))}s
        </span>
      </div>
    </Button>
  );
});

interface MotionPresetsPanelProps {
  clipId?: string;
}

export const MotionPresetsPanel: React.FC<MotionPresetsPanelProps> = ({
  clipId,
}) => {
  const t = useT();
  const selectedId = useUIStore((state) =>
    clipId ? undefined : state.getSelectedClipIds()[0],
  );
  const targetId = clipId || selectedId;
  const clip = useProjectStore(
    useCallback(
      (state) =>
        targetId
          ? (resolveMotionPresetTarget(state.project, targetId)?.data ?? null)
          : null,
      [targetId],
    ),
  );
  const projectId = useProjectStore((state) => state.project.id);
  const executor = useProjectStore((state) => state.actionExecutor);
  const hasOpenProject = useProjectStore((state) => state.hasOpenProject);
  const locked = useProjectStore(
    useCallback(
      (state) =>
        !state.project.timeline.tracks.some(
          (track) => track.id === clip?.trackId && !track.locked,
        ),
      [clip?.trackId],
    ),
  );
  const exporting = useUIStore((state) => state.exportState.isExporting);
  const processing = useUIStore(
    (state) => state.effectApplicationClipId !== null,
  );
  const playbackLocked = useTimelineStore(
    (state) => !!state.playbackLockedReason,
  );
  const session = useMemo(
    () => ({
      key: crypto.randomUUID(),
      scope: { projectId, executor, clipId: targetId ?? "" },
    }),
    [projectId, executor, targetId],
  );
  if (!targetId || !clip)
    return (
      <div className="p-4 text-center">
        <Zap size={24} aria-hidden className="mx-auto mb-2 text-(--text-primary)-3" />
        <span className="text-[10px] font-normal text-(--text-primary)-2">
          {targetId
            ? t("Clip not found")
            : t("Select a clip to apply motion presets")}
        </span>
      </div>
    );
  return (
    <MotionPresetControls
      key={session.key}
      scope={session.scope}
      clip={clip}
      disabled={
        !hasOpenProject ||
        locked ||
        exporting ||
        processing ||
        playbackLocked ||
        !Number.isFinite(clip.duration) ||
        clip.duration <= 0
      }
    />
  );
};

function MotionPresetControls({
  scope,
  clip,
  disabled,
}: {
  scope: MotionPresetScope;
  clip: MotionPresetTarget;
  disabled: boolean;
}) {
  const t = useT();
  const library = useMemo(() => getPresetLibrary(), []);
  // The clip the presets would be applied to, and the canvas their slide offsets are measured against: what "apply" uses.
  const targetKind = useProjectStore(
    (state) => resolveMotionPresetTarget(state.project, scope.clipId)?.kind ?? "regular",
  );
  const canvasWidth = useProjectStore((state) => state.project.settings.width);
  const canvasHeight = useProjectStore((state) => state.project.settings.height);
  const previewTarget = useMemo<MotionPreviewTarget>(
    () => ({
      transform: clip.transform,
      clipDuration: clip.duration,
      kind: targetKind,
      canvas: { width: Math.max(1, canvasWidth), height: Math.max(1, canvasHeight) },
    }),
    [clip.transform, clip.duration, targetKind, canvasWidth, canvasHeight],
  );
  const [category, setCategory] = useState<PresetCategory>("entrance");
  const [durations, setDurations] = useState<
    Partial<Record<PresetCategory, number>>
  >({});
  const [lastApplied, setLastApplied] = useState<
    Partial<Record<PresetCategory, string>>
  >({});
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const clipRef = useRef(clip);
  clipRef.current = clip;
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mounted = useRef(true);
  const pending = useRef<{
    preset: MotionPreset;
    duration: number;
    target: MotionPresetTarget;
  } | null>(null);
  const presets = useMemo(() => library[category] ?? [], [library, category]);
  const defaultDuration = boundedMotionPresetDuration(
    undefined,
    presets[0]?.duration ?? 0.5,
    clip.duration,
  );
  const duration = boundedMotionPresetDuration(
    durations[category],
    defaultDuration,
    clip.duration,
  );
  const maximum = Number.isFinite(clip.duration)
    ? Math.max(0, clip.duration)
    : 0;
  const minimum = Math.min(0.05, maximum);
  const applied = useMemo(
    () =>
      Object.fromEntries(
        CATEGORY_CONFIG.map((item) => [
          item.id,
          (clip.keyframes ?? []).some((key) =>
            key.id.startsWith(MOTION_PRESET_PREFIX[item.id]),
          ),
        ]),
      ) as Record<PresetCategory, boolean>,
    [clip.keyframes],
  );
  const cancelPending = useCallback(() => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    pending.current = null;
  }, []);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      cancelPending();
    };
  }, [cancelPending]);
  useEffect(() => {
    if (disabled) cancelPending();
  }, [cancelPending, disabled]);
  useEffect(() => {
    if (editing) {
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  }, [editing]);
  const flush = useCallback(() => {
    const next = pending.current;
    cancelPending();
    if (
      !mounted.current ||
      !next ||
      disabled ||
      clipRef.current !== next.target
    )
      return;
    applyMotionPreset(scope, next.preset, next.duration);
  }, [cancelPending, disabled, scope]);
  const changeDuration = useCallback(
    (value: number, commit = false) => {
      if (!mounted.current || disabled) return;
      const next = boundedMotionPresetDuration(
        value,
        defaultDuration,
        clip.duration,
      );
      setDurations((current) => ({ ...current, [category]: next }));
      cancelPending();
      const preset = presets.find((item) => item.id === lastApplied[category]);
      if (!preset || !applied[category]) return;
      pending.current = { preset, duration: next, target: clip };
      if (commit) flush();
      else timer.current = setTimeout(flush, 160);
    },
    [
      disabled,
      defaultDuration,
      clip,
      category,
      cancelPending,
      presets,
      lastApplied,
      applied,
      flush,
    ],
  );
  const apply = useCallback(
    (preset: MotionPreset) => {
      cancelPending();
      if (
        !mounted.current ||
        disabled ||
        !applyMotionPreset(scope, preset, durations[preset.category])
      )
        return;
      setLastApplied((current) => ({
        ...current,
        [preset.category]: preset.id,
      }));
      toast.success(translateNow("Motion Preset Applied"), translateNow("{name} added to clip", { name: String(preset.name) }));
    },
    [cancelPending, disabled, scope, durations],
  );
  const remove = (selected: PresetCategory) => {
    cancelPending();
    if (
      !mounted.current ||
      disabled ||
      !removeMotionPresetCategory(scope, selected)
    )
      return;
    setLastApplied((current) => ({ ...current, [selected]: undefined }));
    toast.info(translateNow("Preset Removed"));
  };
  const commitDraft = () => {
    const match = draft.trim().match(/^([+-]?(?:\d+(?:\.\d*)?|\.\d+))\s*s?$/i);
    if (match && Number.isFinite(Number(match[1])))
      changeDuration(
        Number(
          (
            minimum +
            Math.round((Number(match[1]) - minimum) / 0.05) * 0.05
          ).toFixed(6),
        ),
        true,
      );
    setEditing(false);
  };
  return (
    <EffectPreviewProvider>
    <div className="space-y-4">
      {CATEGORY_CONFIG.some((item) => applied[item.id]) && (
        <div className="space-y-1 rounded-[7px] border-border bg-bg-2 p-2 shadow-none">
          <span className="text-[10px] font-medium text-(--text-primary)-2">
            {t("Applied Animations")}
          </span>
          <div className="flex flex-wrap gap-1">
            {CATEGORY_CONFIG.filter((item) => applied[item.id]).map((item) => (
              <Button
                key={item.id}
                htmlType="button"
                type="default"
                size="small"
                disabled={disabled}
                aria-label={t("Remove {id} presets", { id: item.id })}
                onClick={() => remove(item.id)}
                className="h-6 gap-1 px-2 text-[9px]"
              >
                <item.icon size={10} aria-hidden />
                {item.name} ×
              </Button>
            ))}
          </div>
        </div>
      )}
      <Tabs
  activeKey={category}
  onChange={(key) => ((value) => {
          if (!CATEGORY_CONFIG.some((item) => item.id === value)) return;
          cancelPending();
          setEditing(false);
          setCategory(value as PresetCategory);
        })(key)}
  items={[
    
  ]}
/>
    </div>
    </EffectPreviewProvider>
  );
}

