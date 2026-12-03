// @ts-nocheck
import React, { useRef, useState } from "react";
import { Button, Input, Select } from "antd";

import { RotateCcw, Sparkles } from "@video-app/icons/lucide-compat";
import { SPEED_MIN, SPEED_MAX, TIME_INTERPOLATION_LABELS, TIME_INTERPOLATION_MODES, effectiveTimeInterpolation, isTimeInterpolation, type Clip } from "@openreel/core";
import { useProjectStore } from "../../../stores/project-store";
import { useUIStore } from "../../../stores/ui-store";
import { useTimelineStore } from "../../../stores/timeline-store";
import { editClipSpeed, linkedSpeedClipIds, type ClipSpeedChange } from "../../../services/clip-speed-edit";
import { useNumericDraft } from "./shell/useNumericDraft";
import { formatSpeed } from "../../../utils/format-speed";
import { InspectorToggle } from "./shell/InspectorControls";
import { trackEditorDraftWrite } from "../../../services/editor-field-drafts";
import { toast } from "../../../stores/notification-store";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

const SPEED_PRESETS = [
  { label: "0.25×", value: 0.25 },
  { label: "0.5×", value: 0.5 },
  { label: "0.75×", value: 0.75 },
  { label: "1×", value: 1 },
  { label: "1.25×", value: 1.25 },
  { label: "1.5×", value: 1.5 },
  { label: "2×", value: 2 },
  { label: "3×", value: 3 },
  { label: "5×", value: 5 },
];

export const SpeedSection: React.FC<{ clip: Pick<Clip, "id"> }> = ({ clip }) => {
  const t = useT();
  const project = useProjectStore(state => state.project);
  const current = project.timeline.tracks.flatMap(track => track.clips).find(item => item.id === clip.id);
  if (!current) return <p className="text-xs text-(--text-primary)-2">{t("No media clip selected")}</p>;
  return <SpeedControls key={`${project.id}:${clip.id}`} clip={current} projectId={project.id} />;
};

function SpeedControls({ clip, projectId }: { clip: Clip; projectId: string }) {
  const t = useT();
  const [affectAudio, setAffectAudio] = useState(true);
  const queue = useRef(Promise.resolve());
  const exporting = useUIStore(state => state.exportState.isExporting);
  const operationLocked = useTimelineStore(state => Boolean(state.playbackLockedReason));
  const locked = useProjectStore(state => !state.project.timeline.tracks.some(track => track.id === clip.trackId && !track.locked));
  const currentSpeed = clip.speed ?? 1;
  const isReversed = clip.reversed ?? false;
  const disabled = exporting || operationLocked || locked;
  const hasAudio = linkedSpeedClipIds(clip.id).length > 1;
  const isVideoClip = useProjectStore(state => state.project.mediaLibrary.items.find(item => item.id === clip.mediaId)?.type === "video");
  const interpolation = effectiveTimeInterpolation(clip);
  const enqueue = (change: ClipSpeedChange | ((current: Clip) => ClipSpeedChange)) => {
    const audio = affectAudio;
    const owner = useProjectStore.getState().actionHistory;
    queue.current = queue.current.catch(() => {}).then(async () => {
      if (useProjectStore.getState().actionHistory !== owner) return;
      const current = useProjectStore.getState().getClip(clip.id);
      if (!current) return;
      const changes = typeof change === "function" ? change(current) : change;
      const applied = await editClipSpeed(projectId, clip.id, changes, audio);
      if (!applied && useProjectStore.getState().actionHistory === owner) {
        const latest = useProjectStore.getState().getClip(clip.id);
        if (latest && Object.entries(changes).some(([key, value]) => {
          const actual = key === "speed" ? latest.speed ?? 1 : key === "reversed" ? latest.reversed ?? false
            : key === "timeInterpolation" ? effectiveTimeInterpolation(latest) : latest.interpolationQuality ?? "medium";
          return actual !== value;
        })) throw new Error("The speed edit could not be applied. Unlock the clip and finish processing before retrying.");
      }
    });
    trackEditorDraftWrite(queue.current, { projectId, history: owner });
    void queue.current.catch(error => toast.error(translateNow("Speed edit failed"), error instanceof Error ? error.message : translateNow("Try the change again.")));
    return queue.current;
  };
  const custom = useNumericDraft({ value: currentSpeed, onChange: speed => enqueue({ speed }),
    min: SPEED_MIN, max: SPEED_MAX, step: .1, live: false, format: formatSpeed });
  return <fieldset disabled={disabled} className="min-w-0 space-y-3 border-0 p-0">
    <div className="grid grid-cols-3 gap-2">
      {SPEED_PRESETS.map(preset => <Button key={preset.value} htmlType="button" type="default"
        aria-label={t("Set speed to {label}", { label: preset.label })} aria-pressed={currentSpeed === preset.value}
        onClick={() => enqueue({ speed: preset.value })}
        className={cn("h-[30px] rounded-[6px] px-2 text-xs font-medium", currentSpeed === preset.value && "border-accent bg-accent text-accent-fg")}>
        {t(preset.label)}
      </Button>)}
    </div>
    <div className="space-y-2">
      <label className="flex min-w-0 items-center justify-between gap-3 text-xs font-normal text-(--text-primary)-2">
        <span>{t("Custom Speed")}</span>
        <span className="flex h-[30px] w-[120px] min-w-0 items-center gap-1 rounded-[6px] border border-border bg-bg-1 px-2 focus-within:border-accent">
          <Input {...custom} aria-label={t("Custom Speed")} type="text" inputMode="decimal"
            className="h-5 min-w-0 border-0 bg-transparent p-0 text-right font-mono text-[11px] shadow-none focus-visible:ring-0" />
          <span className="text-(--text-primary)-3">×</span>
        </span>
      </label>
      <p className="text-[11px] text-(--text-primary)-3">{t("Range:")} {SPEED_MIN}{t("× (slowest) to")} {SPEED_MAX}{t("× (fastest)")}</p>
    </div>
    {hasAudio && <div className="flex min-w-0 items-center justify-between rounded-[7px] border-border bg-bg-2 p-3 shadow-none">
      <span className="text-xs text-(--text-primary)-2">{t("Apply speed to audio")}</span>
      <InspectorToggle checked={affectAudio} onChange={setAffectAudio} ariaLabel={t("Apply speed to audio")} isDisabled={disabled} />
    </div>}
    <Button htmlType="button" type={isReversed ? "primary" : "primary"} aria-label={isReversed ? t("Reversed") : t("Reverse Clip")}
      aria-pressed={isReversed} className="h-[30px] w-full rounded-[6px] text-xs"
      onClick={() => enqueue(current => ({ reversed: !current.reversed }))}><RotateCcw size={14} aria-hidden />{isReversed ? t("Reversed") : t("Reverse Clip")}</Button>
    {isVideoClip && <div className="min-w-0 space-y-2 rounded-[7px] border-border bg-bg-2 p-3 shadow-none">
      <label className="block space-y-1.5 text-xs font-normal text-(--text-primary)-2"><span className="flex items-center gap-2"><Sparkles size={14} aria-hidden />{t("Time Interpolation")}</span>
        <Select
  value={interpolation}
  disabled={disabled}
  onChange={value => { if (isTimeInterpolation(value)) enqueue({ timeInterpolation: value }); }}
  aria-label={t("Time Interpolation")}
  className="h-[30px] text-xs"
  options={[
    ...(TIME_INTERPOLATION_MODES.map(mode => ({ value: mode, label: (TIME_INTERPOLATION_LABELS[mode]) })))
  ]}
/>
      </label>
      {interpolation === "opticalFlow" && <label className="block space-y-1.5 text-xs font-normal text-(--text-primary)-2"><span>{t("Quality")}</span>
        <Select
  value={clip.interpolationQuality ?? "medium"}
  disabled={disabled}
  onChange={value => { if (value === "low" || value === "medium" || value === "high") enqueue({ interpolationQuality: value }); }}
  aria-label={t("Quality")}
  className="h-[30px] text-xs"
  options={[
    ({ value: "low", label: t("Low (faster)") }),
    ({ value: "medium", label: t("Medium") }),
    ({ value: "high", label: t("High (slower)") })
  ]}
/>
      </label>}
      <p className="text-[10px] text-(--text-primary)-3">{interpolation === "frameSampling" ? t("Repeats the nearest source frame (default).") : interpolation === "frameBlending" ? t("Blends the two nearest source frames.") : t("Estimates motion to build smooth in-between frames. Heavy: render in to out for real-time playback.")}</p>
    </div>}
    {(currentSpeed !== 1 || isReversed || interpolation !== "frameSampling") && <div className="min-w-0 rounded-[7px] border-border bg-bg-2 p-3 shadow-none">
      <p className="mb-1 text-xs text-(--text-primary)-2">{t("Current Settings")}</p>
      <p className="text-sm text-(--text-primary)">{t("Speed:")} {formatSpeed(currentSpeed)}× {isReversed && t("• Reversed")}{interpolation !== "frameSampling" && ` • ${TIME_INTERPOLATION_LABELS[interpolation]}`}</p>
    </div>}
  </fieldset>;
}
