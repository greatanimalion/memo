// @ts-nocheck
import React from "react";
import { useShallow } from "zustand/react/shallow";
import { Dropdown, type MenuProps } from "antd";
import {
  Copy,
  Layers,
  Trash2,
  Scissors,
  Music,
  Sparkles,
  Volume2,
  Film,
  Image,
  ArrowLeftToLine,
  ArrowRightToLine,
  ListChecks,
  SplitSquareVertical,
  Crosshair,
  FolderSearch,
  Tag,
  Group,
  Ungroup,
} from "@video-app/icons/lucide-compat";
import {
  AUDIO_TYPES,
  AUDIO_TYPE_LABELS,
  LINKED_BAKE_CLIP_KEY,
  TIME_INTERPOLATION_LABELS,
  TIME_INTERPOLATION_MODES,
  effectiveTimeInterpolation,
  findLinkedPartners,
  isTimeInterpolation,
  resolveClipLabel,
  type Clip,
  type Track,
} from "@openreel/core";
import { setClipsTimeInterpolation, timeInterpolationTargets } from "../../../services/time-interpolation-edit";
import { useProjectStore } from "../../../stores/project-store";
import { useTimelineStore } from "../../../stores/timeline-store";
import { useUIStore } from "../../../stores/ui-store";
import { getTimelineTrackSelection } from "../../../utils/timeline-item-actions";
import { editableTimelineIds, editTimelineSelection } from "../../../services/linked-timeline-edit";
import { getEditableTimelineSelection, getLinkedTimelineSelection } from "../../../utils/linked-timeline-selection";
import { useEditorWorkspaceStore } from "../../../stores/editor-workspace-store";
import { toast } from "../../../stores/notification-store";
import { useSceneDetectionDialogStore } from "../../../stores/scene-detection-dialog-store";
import { isReversedClip } from "../../../services/scene-detection";
import { addEditToAllTracks, matchFrame, runWithToast } from "../../../services/premiere-edit-commands";
import { restoreUnrenderedCommand } from "../../../services/linked-comp-commands";
import { extendSelectedEdit, makeSplitEdit } from "../../../services/split-edit-commands";
import { makeSubclipFromClip, revealClipInProject, runOrganize, setClipLabel } from "../../../services/project-panel-commands";
import { labelPickerMenuItems } from "../project-panel/ProjectPanelMenus";
import { clearEssentialSound, tagAudioType } from "../../../services/essential-sound";
import { runEnhanceSpeechCommand } from "../../../services/enhance-speech";
import { groupSelectedClips, makeSubsequenceCommand, nestSelectedClips, openNestClip, ungroupSelectedClips } from "../../../services/sequence-commands";
import { synchronizeSelectedClips } from "../../../services/sync-clips-commands";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";

/** Clip ids a label change applies to: the selected timeline clips when this one is among them. */
function clipLabelTargets(clipId: string): string[] {
  const clips = new Set(useProjectStore.getState().project.timeline.tracks.flatMap((t) => t.clips.map((c) => c.id)));
  const selected = useUIStore.getState().selectedItems.map((s) => s.id).filter((id) => clips.has(id));
  return selected.includes(clipId) ? selected : [clipId];
}

interface ClipContextMenuProps {
  clip: Clip;
  track: Track;
  onClose?: () => void;
  children: React.ReactElement;
}

/**
 * Right-click menu around a timeline clip. Wraps the clip element in an antd
 * `Dropdown` so the same `trigger={["contextMenu"]}` pattern as the rest of the
 * editor applies.
 */
export function ClipContextMenu({
  clip,
  track,
  onClose,
  children,
}: ClipContextMenuProps) {
  const t = useT();
  const {
    project,
    copyClips,
    separateAudio,
    getMediaItem,
    copyEffects,
    pasteEffects,
    copiedEffects,
    closeGapBeforeClip,
  } = useProjectStore(useShallow((state) => ({
    project: state.project,
    copyClips: state.copyClips,
    separateAudio: state.separateAudio,
    getMediaItem: state.getMediaItem,
    copyEffects: state.copyEffects,
    pasteEffects: state.pasteEffects,
    copiedEffects: state.copiedEffects,
    closeGapBeforeClip: state.closeGapBeforeClip,
  })));
  const ownerProjectId = React.useRef(project.id);
  const selectMultiple = useUIStore((state) => state.selectMultiple);
  const selectedItems = useUIStore((state) => state.selectedItems);
  const exporting = useUIStore(state => state.exportState.isExporting);
  const linkedSelection = useEditorWorkspaceStore((state) => state.linkedSelection);
  const splitEditFrames = useEditorWorkspaceStore((state) => state.splitEditFrames);
  const operationLocked = useTimelineStore(state => Boolean(state.playbackLockedReason));
  const editable = getEditableTimelineSelection(project, [clip.id], linkedSelection);
  const editingDisabled = track.locked || editable.blocked || exporting || operationLocked;

  // Read the playhead once per open instead of subscribing: the menu must not
  // re-render every clip on every playback frame.
  const [playheadOnClip, setPlayheadOnClip] = React.useState(false);

  const canAct = (edit = false) => {
    const state = useProjectStore.getState();
    if (state.project.id !== ownerProjectId.current || !state.getClip(clip.id)) return false;
    return !edit || (!useUIStore.getState().exportState.isExporting
      && !useTimelineStore.getState().playbackLockedReason
      && getEditableTimelineSelection(state.project, [clip.id], useEditorWorkspaceStore.getState().linkedSelection).ids.includes(clip.id));
  };

  const hasGapBeforeClip = React.useMemo(() => {
    const sorted = [...track.clips].sort((a, b) => a.startTime - b.startTime);
    const idx = sorted.findIndex((c) => c.id === clip.id);
    if (idx < 0) return false;
    const prev = idx > 0 ? sorted[idx - 1] : null;
    const target = prev ? prev.startTime + prev.duration : 0;
    return clip.startTime - target > 0.0001;
  }, [track.clips, clip.id, clip.startTime]);

  const mediaItem = getMediaItem(clip.mediaId);
  const clipMediaType = track.type === "audio" ? "audio" : mediaItem?.type ?? track.type;
  const isVideo = clipMediaType === "video";
  const isAudio = clipMediaType === "audio";
  const isImage = clipMediaType === "image";
  const isVideoWithAudio =
    isVideo &&
    mediaItem?.type === "video" &&
    mediaItem?.metadata?.channels &&
    mediaItem.metadata.channels > 0;

  const hasLinkedPartner = React.useMemo(
    () => findLinkedPartners(clip, project.timeline.tracks).length > 0,
    [clip, project.timeline.tracks],
  );
  const hasEffects = clip.effects && clip.effects.length > 0;
  const hasCopiedEffects = copiedEffects && copiedEffects.length > 0;
  const syncCount = new Set(
    [clip.id, ...selectedItems.map((s) => s.id)].filter((id) => useProjectStore.getState().getClip(id)),
  ).size;

  const handleCopy = () => {
    if (!canAct()) return;
    copyClips(getLinkedTimelineSelection(useProjectStore.getState().project, [clip.id], useEditorWorkspaceStore.getState().linkedSelection));
    onClose?.();
  };

  const handleDuplicate = async () => {
    if (!canAct(true)) return;
    await editTimelineSelection([clip.id], "duplicate");
    onClose?.();
  };

  const handleSelectTrackClips = () => {
    if (!canAct()) return;
    const project = useProjectStore.getState().getFullProject();
    selectMultiple(getTimelineTrackSelection(project, track.id));
    onClose?.();
  };

  const handleDelete = async () => {
    if (!canAct(true)) return;
    await editTimelineSelection([clip.id], "delete");
    onClose?.();
  };

  const handleRippleDelete = async () => {
    if (!canAct(true)) return;
    await editTimelineSelection([clip.id], "ripple");
    onClose?.();
  };

  const handleSplit = async () => {
    if (!canAct(true)) return;
    const playheadPosition = useTimelineStore.getState().playheadPosition;
    if (
      playheadPosition >= clip.startTime &&
      playheadPosition <= clip.startTime + clip.duration
    ) {
      await editTimelineSelection([clip.id], "split", playheadPosition);
    }
    onClose?.();
  };

  const handleCloseGap = async () => {
    if (!canAct(true)) return;
    if (!editableTimelineIds([clip.id]).length) return;
    // One sync-lock aware ripple: a linked partner and every other sync-locked
    // track close the same gap, or the edit is blocked and says which track.
    const result = await closeGapBeforeClip(clip.id);
    if (!result.success) toast.warning(translateNow("Close gap"), result.error?.message ?? translateNow("The gap could not be closed."));
    onClose?.();
  };

  const handleSeparateAudio = async () => {
    if (!canAct(true)) return;
    onClose?.();
    const result = await separateAudio(clip.id);
    if (!result.success) {
      toast.error(translateNow("Could not separate audio"), result.error?.message);
    }
  };

  const handleCopyEffects = () => {
    if (!canAct()) return;
    copyEffects(clip.id);
    onClose?.();
  };

  const handlePasteEffects = async () => {
    if (!canAct(true)) return;
    await pasteEffects(clip.id);
    onClose?.();
  };

  const handleSceneDetection = () => {
    if (!canAct(true)) return;
    onClose?.();
    useSceneDetectionDialogStore.getState().open(clip.id);
  };

  const runSync = (mode: "audio" | "in-point" | "timecode") => {
    const ids = useUIStore.getState().getSelectedClipIds();
    void synchronizeSelectedClips(mode, ids.includes(clip.id) ? [clip.id, ...ids.filter((id) => id !== clip.id)] : ids);
    onClose?.();
  };

  const getClipTypeLabel = () => {
    if (isVideo) return "Video Clip";
    if (isAudio) return "Audio Clip";
    if (isImage) return "Image Clip";
    return "Clip";
  };

  const getClipTypeIcon = () => {
    if (isVideo) return <Film size={14} className="text-primary" aria-hidden />;
    if (isAudio) return <Volume2 size={14} className="text-blue-400" aria-hidden />;
    if (isImage) return <Image size={14} className="text-primary" aria-hidden />;
    return null;
  };

  const items: MenuProps["items"] = [
    {
      type: "group",
      label: <span className="flex items-center gap-2 text-xs">{getClipTypeIcon()}{t(getClipTypeLabel())}</span>,
    },
    { type: "divider" },
    { key: "copy", icon: <Copy size={14} aria-hidden />, label: t("Copy Clip"), onClick: handleCopy },
    { key: "duplicate", icon: <Layers size={14} aria-hidden />, label: t("Duplicate"), disabled: editingDisabled, onClick: () => void handleDuplicate() },
    { key: "select-track", icon: <ListChecks size={14} aria-hidden />, label: t("Select All Clips on Track"), onClick: handleSelectTrackClips },
    { type: "divider" },
  ];

  if (clip.metadata?.compoundClipId !== undefined || clip.mediaId.startsWith("compound:")) {
    items.push({
      key: "open-nested",
      icon: <Layers size={14} aria-hidden />,
      label: <span data-testid="open-nested-sequence">{t("Open Nested Sequence")}</span>,
      onClick: () => { void openNestClip(clip.id); onClose?.(); },
    });
  }
  if (typeof clip.metadata?.[LINKED_BAKE_CLIP_KEY] === "string") {
    items.push({
      key: "restore-unrendered",
      icon: <Layers size={14} aria-hidden />,
      label: <span data-testid="restore-unrendered-menu">{t("Restore Unrendered")}</span>,
      disabled: editingDisabled,
      onClick: () => { void restoreUnrenderedCommand(String(clip.metadata?.[LINKED_BAKE_CLIP_KEY])); onClose?.(); },
    });
  }

  items.push(
    {
      key: "nest",
      icon: <Layers size={14} aria-hidden />,
      label: <span data-testid="nest-clips">{t("Nest")}</span>,
      disabled: editingDisabled,
      onClick: () => {
        if (!useUIStore.getState().getSelectedClipIds().includes(clip.id)) useUIStore.getState().select({ type: "clip", id: clip.id });
        void nestSelectedClips();
        onClose?.();
      },
    },
    {
      key: "make-subsequence",
      icon: <Layers size={14} aria-hidden />,
      label: <span data-testid="make-subsequence-clips">{t("Make Subsequence")}</span>,
      disabled: editingDisabled,
      onClick: () => {
        if (!useUIStore.getState().getSelectedClipIds().includes(clip.id)) useUIStore.getState().select({ type: "clip", id: clip.id });
        void makeSubsequenceCommand();
        onClose?.();
      },
    },
    {
      key: "group",
      icon: <Group size={14} aria-hidden />,
      label: <span data-testid="group-clips">{t("Group")}</span>,
      disabled: editingDisabled,
      onClick: () => { void groupSelectedClips(); onClose?.(); },
    },
    {
      key: "ungroup",
      icon: <Ungroup size={14} aria-hidden />,
      label: <span data-testid="ungroup-clips">{t("Ungroup")}</span>,
      disabled: editingDisabled || !clip.groupId,
      onClick: () => { void ungroupSelectedClips(); onClose?.(); },
    },
    {
      key: "synchronize",
      icon: <Music size={14} aria-hidden />,
      label: <span data-testid="clip-synchronize">{t("Synchronize")}</span>,
      disabled: editingDisabled || syncCount < 2,
      children: [
        { key: "sync-audio", label: <span data-testid="sync-by-audio">{t("By Audio")}</span>, onClick: () => runSync("audio") },
        { key: "sync-in-point", label: <span data-testid="sync-by-in-point">{t("By In Point")}</span>, onClick: () => runSync("in-point") },
        { key: "sync-timecode", label: <span data-testid="sync-by-timecode">{t("By Timecode")}</span>, onClick: () => runSync("timecode") },
      ],
    },
    { type: "divider" },
    { key: "split", icon: <Scissors size={14} aria-hidden />, label: t("Split at Playhead"), disabled: editingDisabled || !playheadOnClip, onClick: () => void handleSplit() },
    { key: "close-gap", icon: <ArrowLeftToLine size={14} aria-hidden />, label: t("Close Gap to Previous"), disabled: editingDisabled || !hasGapBeforeClip, onClick: () => void handleCloseGap() },
    { key: "add-edit", icon: <SplitSquareVertical size={14} aria-hidden />, label: t("Add Edit to All Tracks"), disabled: editingDisabled || !playheadOnClip, onClick: () => { runWithToast("Add edit", addEditToAllTracks); onClose?.(); } },
    { key: "match-frame", icon: <Crosshair size={14} aria-hidden />, label: t("Match Frame"), disabled: !playheadOnClip, onClick: () => { runWithToast("Match frame", () => matchFrame(clip.id)); onClose?.(); } },
  );

  if (hasLinkedPartner) {
    items.push(
      { type: "divider" },
      { type: "group", label: <span className="text-xs">{t("Split edit")}</span> },
      { key: "j-cut", icon: <ArrowLeftToLine size={14} aria-hidden />, label: t("J-cut: audio leads {frames}f", { frames: splitEditFrames }), disabled: editingDisabled, onClick: () => { runWithToast("J-cut", () => makeSplitEdit("j", { clipId: clip.id })); onClose?.(); } },
      { key: "l-cut", icon: <ArrowRightToLine size={14} aria-hidden />, label: t("L-cut: audio trails {frames}f", { frames: splitEditFrames }), disabled: editingDisabled, onClick: () => { runWithToast("L-cut", () => makeSplitEdit("l", { clipId: clip.id })); onClose?.(); } },
      { key: "extend-edit", icon: <Crosshair size={14} aria-hidden />, label: t("Extend edit to playhead"), disabled: editingDisabled, onClick: () => { useUIStore.getState().select({ type: "clip", id: clip.id }); runWithToast("Extend edit", () => extendSelectedEdit("both")); onClose?.(); } },
      {
        key: "split-edit-length",
        icon: <SplitSquareVertical size={14} aria-hidden />,
        label: t("Split edit length"),
        children: [6, 12, 24, 48].map((frames) => ({
          key: `split-edit-${frames}`,
          label: `${splitEditFrames === frames ? "✓ " : ""}${t("{frames} frames", { frames })}`,
          onClick: () => useEditorWorkspaceStore.getState().setSplitEditFrames(frames),
        })),
      },
    );
  }

  items.push(
    {
      key: "reveal-in-project",
      icon: <FolderSearch size={14} aria-hidden />,
      label: <span data-testid="clip-reveal-in-project">{t("Reveal in Project")}</span>,
      onClick: () => { runWithToast("Reveal in Project", () => revealClipInProject(clip.id)); onClose?.(); },
    },
    {
      key: "label-menu",
      icon: <Tag size={14} aria-hidden />,
      label: <span data-testid="clip-label-menu">{t("Label")}</span>,
      children: labelPickerMenuItems(t, {
        current: resolveClipLabel(clip, mediaItem),
        onPick: (label) => { void runOrganize("Set clip label", setClipLabel(clipLabelTargets(clip.id), label)); onClose?.(); },
        onInherit: () => { void runOrganize("Set clip label", setClipLabel(clipLabelTargets(clip.id), "inherit")); onClose?.(); },
      }),
    },
  );

  if (isVideo || isAudio) {
    items.push({
      key: "make-subclip",
      icon: <Scissors size={14} aria-hidden />,
      label: <span data-testid="clip-make-subclip">{t("Make Subclip")}</span>,
      onClick: () => {
        void makeSubclipFromClip(clip.id).then((outcome) => {
          if (!outcome.success) toast.warning(t("Make Subclip"), outcome.message);
          else toast.info(t("Make Subclip"), outcome.message);
        });
        onClose?.();
      },
    });
  }

  if (isVideo || isImage || isAudio) {
    items.push(
      { type: "divider" },
      { type: "group", label: <span className="text-xs">{isAudio ? t("Audio") : t("Effects")}</span> },
      { key: "copy-effects", icon: <Sparkles size={14} aria-hidden />, label: isAudio ? t("Copy Audio Effects") : t("Copy Effects"), disabled: !hasEffects, onClick: handleCopyEffects },
      { key: "paste-effects", icon: <Sparkles size={14} aria-hidden />, label: isAudio ? t("Paste Audio Effects") : t("Paste Effects"), disabled: editingDisabled || !hasCopiedEffects, onClick: () => void handlePasteEffects() },
    );
  }

  if (isAudio || isVideoWithAudio) {
    items.push({
      key: "enhance-speech",
      icon: <Volume2 size={14} aria-hidden />,
      label: <span data-testid="clip-enhance-speech">{t("Enhance Speech")}</span>,
      disabled: editingDisabled,
      onClick: () => {
        if (!canAct(true)) return;
        const targets = clipLabelTargets(clip.id);
        onClose?.();
        void runEnhanceSpeechCommand(targets);
      },
    });
    items.push({
      key: "reduce-reverb",
      icon: <Volume2 size={14} aria-hidden />,
      label: <span data-testid="clip-reduce-reverb">{t("Reduce Reverb")}</span>,
      disabled: editingDisabled,
      onClick: () => {
        if (!canAct(true)) return;
        const targets = clipLabelTargets(clip.id);
        onClose?.();
        void import("../../../services/reduce-reverb").then((module) => module.runReduceReverbCommand(targets));
      },
    });
    items.push({
      key: "audio-type",
      icon: <Volume2 size={14} aria-hidden />,
      label: <span data-testid="clip-audio-type-menu">{t("Set Audio Type")}</span>,
      disabled: editingDisabled,
      children: [
        ...AUDIO_TYPES.map((type) => ({
          key: `audio-type-${type}`,
          label: <span data-testid={`clip-audio-type-${type}`}>{t(AUDIO_TYPE_LABELS[type])}{clip.audioType === type ? " ✓" : ""}</span>,
          onClick: () => {
            if (!canAct(true)) return;
            const targets = clipLabelTargets(clip.id);
            onClose?.();
            tagAudioType(targets, type).catch((error: unknown) => toast.warning(t("Set Audio Type"), error instanceof Error ? error.message : t("The audio type could not be set.")));
          },
        })),
        {
          key: "audio-type-clear",
          label: <span data-testid="clip-audio-type-clear">{t("Clear Audio Type")}</span>,
          disabled: !clip.audioType,
          onClick: () => {
            if (!canAct(true)) return;
            const targets = clipLabelTargets(clip.id);
            onClose?.();
            clearEssentialSound(targets).catch((error: unknown) => toast.warning(t("Clear Audio Type"), error instanceof Error ? error.message : t("The audio type could not be cleared.")));
          },
        },
      ],
    });
  }

  if (isVideoWithAudio) {
    items.push({ key: "separate-audio", icon: <Music size={14} aria-hidden />, label: t("Separate Audio"), disabled: editingDisabled, onClick: () => void handleSeparateAudio() });
  }

  if (isVideo && mediaItem?.type === "video") {
    items.push({
      key: "time-interpolation",
      icon: <Sparkles size={14} aria-hidden />,
      label: <span data-testid="clip-time-interpolation-menu">{t("Time Interpolation")}</span>,
      disabled: editingDisabled,
      children: TIME_INTERPOLATION_MODES.map((mode) => ({
        key: `time-interpolation-${mode}`,
        label: `${effectiveTimeInterpolation(clip) === mode ? "✓ " : ""}${t(TIME_INTERPOLATION_LABELS[mode])}`,
        disabled: editingDisabled,
        onClick: () => {
          if (isTimeInterpolation(mode) && canAct(true)) void setClipsTimeInterpolation(timeInterpolationTargets(clip.id), mode);
          onClose?.();
        },
      })),
    });
    items.push({
      key: "detect-scene",
      icon: <Film size={14} aria-hidden />,
      label: t("Detect Scene Edits…"),
      disabled: editingDisabled || isReversedClip(clip),
      onClick: handleSceneDetection,
    });
  }

  items.push(
    { type: "divider" },
    { key: "ripple-delete", icon: <Trash2 size={14} aria-hidden />, label: t("Ripple Delete"), disabled: editingDisabled, onClick: () => void handleRippleDelete() },
    { key: "delete", icon: <Trash2 size={14} aria-hidden />, label: t("Delete"), disabled: editingDisabled, onClick: () => void handleDelete() },
  );

  return (
    <Dropdown
      trigger={["contextMenu"]}
      onOpenChange={(open) => {
        if (!open) {
          onClose?.();
          return;
        }
        const playhead = useTimelineStore.getState().playheadPosition;
        setPlayheadOnClip(playhead > clip.startTime && playhead < clip.startTime + clip.duration);
      }}
      menu={{ items, className: "w-[220px] [&_[role=menuitem]]:gap-2 [&_[role=menuitem]]:text-xs" }}
    >
      {children}
    </Dropdown>
  );
}
