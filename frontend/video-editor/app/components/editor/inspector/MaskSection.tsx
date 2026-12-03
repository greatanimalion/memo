// @ts-nocheck
import { useCallback, useEffect, useMemo, useState } from "react";
import { useShallow } from "zustand/react/shallow";
import { Button, Input, Select } from "antd";

import { Square, Circle, Pentagon, Pen, Layers, Trash2, Eye, EyeOff, ChevronRight, Copy, RefreshCw, Plus, Minus, type LucideIcon } from "@video-app/icons/lucide-compat";
import type { Mask } from "@openreel/core";
import { MASK_COMBINE_MODES, type MaskCombineMode } from "@openreel/core/video/mask-engine";
import { useProjectStore } from "../../../stores/project-store";
import { useTimelineStore } from "../../../stores/timeline-store";
import { useUIStore } from "../../../stores/ui-store";
import { toast } from "../../../stores/notification-store";
import { createEditorMask, duplicateEditorMask, editClipMasks, maskSources, type EditorMaskKind } from "../../../services/clip-masks";
import { PropertySlider } from "./shell/PropertySlider";
import { MaskPathTools, MaskPenLauncher } from "./MaskPenControls";
import { useNumericDraft } from "./shell/useNumericDraft";
import { MaskRemoveObjectControls, MaskTargetToggle, MaskTrackingControls } from "./ObjectMaskControls";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

const SHAPES: Array<{ kind: EditorMaskKind; label: string; name: string; icon: LucideIcon }> = [
  { kind: "rectangle", label: "Rectangle", name: "Rectangle", icon: Square },
  { kind: "ellipse", label: "Ellipse", name: "Ellipse", icon: Circle },
  { kind: "polygon", label: "Polygon", name: "Polygon", icon: Pentagon },
  { kind: "drawn", label: "Custom", name: "Add custom path mask", icon: Pen },
  { kind: "track-matte", label: "Track Matte", name: "Use another clip as a track matte", icon: Layers },
];
type EditMask = (update: (mask: Mask) => Mask) => void;
function PathCoordinate({ label, value, onChange }: { label: string; value: number; onChange: (value: number) => void }) {
  const percentage = Number((value * 100).toPrecision(12));
  const input = useNumericDraft({ value: percentage, min: 0, max: 100, step: 1, live: false, onChange: value => onChange(value / 100) });
  return <Input {...input} type="text" inputMode="decimal" role="spinbutton" aria-label={label} aria-valuenow={percentage} aria-valuemin={0} aria-valuemax={100}
    className="h-7 min-w-0 rounded-md bg-bg-1 px-2 text-right font-mono text-[11px] md:text-[11px]" />;
}
function MatteFields({ mask, edit }: { mask: Mask; edit: EditMask }) {
  const t = useT();
  const serialized = useProjectStore(useShallow(state => maskSources(state.project, mask.clipId).map(option => JSON.stringify(option))));
  const options = useMemo(() => serialized.map(value => JSON.parse(value) as { id: string; label: string }), [serialized]);
  const missing = Boolean(mask.sourceClipId && !options.some(option => option.id === mask.sourceClipId));
  return <div className="space-y-2 rounded-md border border-primary/20 bg-primary/5 p-2">
    <label className="block text-[11px] text-(--text-primary)-2">{t("Matte source")}</label>
    <Select
  value={mask.sourceClipId || "unassigned"}
  disabled={!options.length}
  onChange={id => {
      if (id === "unassigned" || !maskSources(useProjectStore.getState().project, mask.clipId).some(source => source.id === id)) return;
      edit(current => ({ ...current, sourceClipId: id }));
    }}
  aria-label={t("Matte source")}
  className="h-8 min-w-0 bg-bg-1 px-2 text-[11px]"
  options={[
    ({ value: "unassigned", disabled: true, label: t("Pick a clip…") }),
    ...(missing && ({ value: mask.sourceClipId!, disabled: true, label: t("Missing clip") })),
    ...(options.map(option => ({ value: option.id, label: t(option.label) })))
  ]}
/>
    <div className="space-y-1.5"><label className="block text-[11px] text-(--text-primary)-2">{t("Channel")}</label><div aria-label={t("Matte channel")} className="grid grid-cols-3 gap-1">{(["bounds", "alpha", "luminance"] as const).map(channel => <Button key={channel} value={channel} aria-label={channel} className="h-7 min-w-0 border border-border px-1 text-[10px] capitalize" type={(channel) === (mask.matteSource ?? "bounds") ? "primary" : "default"} onClick={() => (value => {
      if (value === "bounds" || value === "alpha" || value === "luminance") edit(current => ({ ...current, matteSource: value }));
    })(channel)} disabled>{channel}</Button>)}</div></div>
    <p className="text-[10px] leading-4 text-(--text-primary)-2">{t("The chosen clip’s")} {mask.matteSource ?? t("bounds")} {t("drive the visible region of this clip. Animate the source clip’s transform to animate the mask.")}</p>
  </div>;
}
function MaskItem({ mask, index, selected, expanded, select, toggle, edit, remove, duplicate }: {
  mask: Mask; index: number; selected: boolean; expanded: boolean; select: () => void; toggle: (open: boolean) => void; edit: EditMask; remove: () => void; duplicate: () => void;
}) {
  const t = useT();
  const Icon = mask.type === "shape" ? Square : mask.type === "track-matte" ? Layers : Pen;
  const title = mask.type === "shape" ? "Shape Mask" : mask.type === "track-matte" ? "Track Matte" : "Drawn Mask";
  return <div><div role="group" aria-label={t("Mask {value}: {title}", { value: index + 1, title })} onFocusCapture={select} onClickCapture={select}
    className={cn("min-w-0 overflow-hidden rounded-md border bg-bg-2 p-0 shadow-none", selected ? "border-primary/60" : "border-border")}>
    <div className="flex items-center gap-0.5 p-1">
      <Button htmlType="button" type="text" aria-label={expanded ? t("Collapse mask") : t("Expand mask")} className="h-8 min-w-0 flex-1 justify-start gap-1.5 px-1.5 text-[11px]" onClick={() => toggle(!(expanded))}><ChevronRight size={12} className={cn("shrink-0 transition-transform", expanded && "rotate-90")} aria-hidden /><Icon size={12} className="shrink-0 text-primary" aria-hidden /><span className="truncate">{title}</span></Button>
      <Button htmlType="button" type="text" size="small" aria-label={mask.inverted ? t("Mask Inverted") : t("Mask Normal")} aria-pressed={mask.inverted} title={mask.inverted ? t("Mask Inverted") : t("Mask Normal")} onClick={() => edit(current => ({ ...current, inverted: !current.inverted }))} className={cn("h-7 w-7", mask.inverted && "bg-amber-500/20 text-amber-400")}>{mask.inverted ? <EyeOff size={12} aria-hidden /> : <Eye size={12} aria-hidden />}</Button>
      <Button htmlType="button" type="text" size="small" aria-label={t("Duplicate Mask")} title={t("Duplicate Mask")} onClick={duplicate} className="h-7 w-7"><Copy size={12} aria-hidden /></Button>
      <Button htmlType="button" type="text" size="small" aria-label={t("Delete Mask")} title={t("Delete Mask")} onClick={remove} className="h-7 w-7 hover:text-red-400"><Trash2 size={12} aria-hidden /></Button>
    </div>
    <div inert={!expanded} aria-hidden={!expanded}>{expanded ? <>
      {mask.type === "drawn" && <div className="space-y-2 rounded-md border border-border bg-bg-1 p-2">
        <div className="flex items-center justify-between gap-2"><label className="text-[11px] text-(--text-primary)-2">{t("Path points")}</label><Button htmlType="button" type="text" size="small" aria-label={t("Add path point")} onClick={() => edit(current => {
          const last = current.path.points.at(-1) ?? { x: .5, y: .5 };
          return { ...current, path: { ...current.path, points: [...current.path.points, { x: Math.min(1, last.x + .05), y: Math.min(1, last.y + .05) }] } };
        })} className="h-7 gap-1 px-1.5 text-[10px]"><Plus size={12} aria-hidden />{t("Add point")}</Button></div>
        <div className="max-h-44 space-y-1.5 overflow-auto pr-0.5">{mask.path.points.map((point, pointIndex) => <div key={`${mask.id}:${pointIndex}`} className="grid grid-cols-[16px_minmax(0,1fr)_minmax(0,1fr)_24px] items-center gap-1">
          <span className="text-[10px] text-(--text-primary)-3">{pointIndex + 1}</span>
          {(["x", "y"] as const).map(axis => <PathCoordinate key={axis} label={t("Point {value} {value2} percent", { value: pointIndex + 1, value2: axis.toUpperCase() })} value={point[axis]} onChange={value => edit(current => ({ ...current, path: { ...current.path, points: current.path.points.map((candidate, i) => i === pointIndex ? { ...candidate, [axis]: value } : candidate) } }))} />)}
          <Button htmlType="button" type="text" size="small" aria-label={t("Remove path point {value}", { value: pointIndex + 1 })} disabled={mask.path.points.length <= 3} onClick={() => edit(current => current.path.points.length <= 3 ? current : ({ ...current, path: { ...current.path, points: current.path.points.filter((_, i) => i !== pointIndex) } }))} className="h-6 w-6"><Minus size={12} aria-hidden /></Button>
        </div>)}</div><p className="text-[10px] leading-4 text-(--text-primary)-2">{t("X and Y are composition percentages. Adjust points for precise custom cutouts.")}</p>
      </div>}
      {mask.type === "track-matte" ? <MatteFields mask={mask} edit={edit} /> : <MaskPathTools mask={mask} />}
      {mask.type !== "track-matte" && <MaskTrackingControls mask={mask} />}
      {mask.type !== "track-matte" && <MaskRemoveObjectControls mask={mask} />}
      <MaskTargetToggle mask={mask} edit={edit} />
      {index > 0 && <div className="space-y-1.5"><label className="block text-[11px] text-(--text-primary)-2">{t("Combine with previous masks")}</label><div aria-label={t("Mask combine mode")} className="grid grid-cols-4 gap-1">{MASK_COMBINE_MODES.map(mode => <Button key={mode} value={mode} aria-label={t("Combine mode {mode}", { mode })} className="h-7 min-w-0 border border-border px-1 text-[10px] capitalize" type={(mode) === (mask.combine ?? "intersect") ? "primary" : "default"} onClick={() => (value => {
        if ((MASK_COMBINE_MODES as readonly string[]).includes(value)) edit(current => ({ ...current, combine: value as MaskCombineMode }));
      })(mode)}>{mode}</Button>)}</div></div>}
      <PropertySlider label={t("Feathering")} min={0} max={100} step={1} value={mask.feathering} onChange={value => edit(current => ({ ...current, feathering: value }))} formatValue={value => `${Math.round(value)}px`} />
      <PropertySlider label={t("Expansion")} min={-100} max={100} step={1} value={mask.expansion} onChange={value => edit(current => ({ ...current, expansion: value }))} formatValue={value => `${Math.round(value)}px`} />
      <PropertySlider label={t("Opacity")} min={0} max={100} step={1} value={mask.opacity * 100} onChange={value => edit(current => ({ ...current, opacity: value / 100 }))} formatValue={value => `${Math.round(value)}%`} />
      <div className="flex items-center gap-2 border-t border-border pt-2"><Button htmlType="button" type="default" size="small" aria-pressed={mask.inverted} onClick={() => edit(current => ({ ...current, inverted: !current.inverted }))} className="h-7 flex-1 gap-1.5 text-[11px]">{mask.inverted ? <EyeOff size={12} aria-hidden /> : <Eye size={12} aria-hidden />}{mask.inverted ? t("Inverted") : t("Invert")}</Button><span className="text-[10px] text-(--text-primary)-3">{mask.keyframes.length ? t("{length} keyframes", { length: String(mask.keyframes.length) }) : t("No keyframes")}</span></div>
    </> : null}</div>
  </div></div>;
}

export function MaskSection({ clipId }: { clipId: string }) {
  const t = useT();
  const projectId = useProjectStore(state => state.project.id), history = useProjectStore(state => state.actionHistory);
  const masks = useProjectStore(useShallow(state => (state.project.masks ?? []).filter(mask => mask.clipId === clipId)));
  const locked = useProjectStore(state => state.project.timeline.tracks.find(track => track.clips.some(clip => clip.id === clipId))?.locked ?? true);
  const exporting = useUIStore(state => state.exportState.isExporting), applying = useUIStore(state => state.effectApplicationClipId !== null);
  const busy = useTimelineStore(state => Boolean(state.playbackLockedReason));
  const [selected, setSelected] = useState<string | null>(null), [expanded, setExpanded] = useState<Set<string>>(new Set());
  useEffect(() => { setSelected(null); setExpanded(new Set()); }, [projectId, clipId, history]);
  const scope = useMemo(() => ({ projectId, clipId, history }), [projectId, clipId, history]);
  const commit = useCallback((update: Parameters<typeof editClipMasks>[1]) => editClipMasks(scope, update).catch(error => { toast.error(translateNow("Mask edit failed"), error instanceof Error ? error.message : translateNow("Try the change again.")); return false; }), [scope]);
  const reveal = (id: string) => { setSelected(id); setExpanded(current => new Set([...current, id])); };
  const add = async (kind: EditorMaskKind) => {
    const source = maskSources(useProjectStore.getState().project, clipId)[0]?.id ?? "", mask = createEditorMask(clipId, kind, source);
    if (await commit(current => [...current, mask])) reveal(mask.id);
  };
  return <fieldset disabled={locked || exporting || applying || busy} className="min-w-0 space-y-3 border-0 p-0">
    <div className="flex items-center gap-2 rounded-md border-primary/30 bg-primary/10 p-2 shadow-none"><Square size={16} className="shrink-0 text-primary" aria-hidden /><div><h4 className="text-[12px] font-medium">{t("Masking")}</h4><p className="text-[11px] leading-4 text-(--text-primary)-2">{t("Control visible regions of clip")}</p></div></div>
    <div className="space-y-2"><label className="block text-[11px] text-(--text-primary)-2">{t("Add Mask Shape")}</label><div className="grid grid-cols-5 gap-1">{SHAPES.map(({ kind, label, name, icon: Icon }) => <Button key={kind} htmlType="button" type="default" aria-label={name} onClick={() => { void add(kind); }} className="h-auto min-w-0 flex-col gap-1 whitespace-normal rounded-md bg-bg-2 px-1 py-2 text-[9px] leading-3 hover:border-primary/40"><Icon size={14} className="shrink-0 text-(--text-primary)-2" aria-hidden /><span>{label}</span></Button>)}</div><MaskPenLauncher clipId={clipId} /></div>
    {masks.length ? <div className="space-y-2"><div className="flex items-center justify-between gap-2"><span className="text-[11px] text-(--text-primary)-2">{t("Masks (")}{masks.length})</span><Button htmlType="button" type="text" size="small" aria-label={t("Clear All")} onClick={() => { void commit(() => []); }} className="h-7 gap-1 px-1.5 text-[10px] text-red-400"><RefreshCw size={12} aria-hidden />{t("Clear All")}</Button></div>
      {masks.map((mask, index) => <MaskItem key={`${projectId}:${mask.id}`} mask={mask} index={index} selected={selected === mask.id} expanded={expanded.has(mask.id)} select={() => setSelected(mask.id)} toggle={open => { if (open) setSelected(mask.id); setExpanded(current => { const next = new Set(current); if (open) next.add(mask.id); else next.delete(mask.id); return next; }); }}
        edit={update => { void commit(current => current.map(candidate => candidate.id === mask.id ? update(candidate) : candidate)); }}
        remove={() => { void commit(current => current.filter(candidate => candidate.id !== mask.id)); }}
        duplicate={() => { let duplicateId = ""; void commit(current => { const original = current.find(candidate => candidate.id === mask.id); if (!original) return current; const copy = duplicateEditorMask(original); duplicateId = copy.id; return [...current, copy]; }).then(success => { if (success) reveal(duplicateId); }); }} />)}
    </div> : <div className="py-4 text-center"><Square size={24} className="mx-auto mb-2 text-(--text-primary)-3 opacity-50" aria-hidden /><p className="text-[11px] text-(--text-primary)-2">{t("No masks on this clip")}</p><p className="mt-1 text-[10px] text-(--text-primary)-3">{t("Click a shape above to add a mask")}</p></div>}
    <p className="border-t border-border pt-2 text-[10px] leading-4 text-(--text-primary)-2">{t("Masks control which parts of the clip are visible")}</p>
  </fieldset>;
}
