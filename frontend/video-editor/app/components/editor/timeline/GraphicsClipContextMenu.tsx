// @ts-nocheck
import React, { useRef } from "react";
import { Dropdown, type MenuProps } from "antd";
import { useTimelineStore } from "../../../stores/timeline-store";
import { useEditorWorkspaceStore } from "../../../stores/editor-workspace-store";
import { getEditableTimelineSelection, getLinkedTimelineSelection } from "../../../utils/linked-timeline-selection";
import { editTimelineSelection } from "../../../services/linked-timeline-edit";
import {
  Copy,
  Layers,
  Trash2,
  Shapes,
  Type,
  ListChecks,
} from "@video-app/icons/lucide-compat";
import type { ShapeClip, SVGClip, StickerClip, TextClip } from "@openreel/core";
import { useProjectStore } from "../../../stores/project-store";
import { useUIStore } from "../../../stores/ui-store";
import { getTimelineTrackSelection } from "../../../utils/timeline-item-actions";
import { replaceSelectionWithLinkedComposition } from "../../../services/linked-comp-commands";
import { useT } from "@openreel/i18n/react";

type GraphicsClipType = ShapeClip | SVGClip | StickerClip | TextClip;

interface GraphicsClipContextMenuProps {
  clip: GraphicsClipType;
  clipType: "shape" | "svg" | "sticker" | "emoji" | "text";
  onClose?: () => void;
  onDelete?: () => void;
  onDuplicate?: () => void;
  children: React.ReactElement;
}

/** Right-click menu around graphics clips (text, shape, SVG, sticker, emoji). */
export function GraphicsClipContextMenu({
  clip,
  clipType,
  onClose,
  onDelete,
  onDuplicate,
  children,
}: GraphicsClipContextMenuProps) {
  const t = useT();
  const selectMultiple = useUIStore((state) => state.selectMultiple);
  const project = useProjectStore((state) => state.project);
  const ownerProjectId = useRef(project.id);
  const linkedSelection = useEditorWorkspaceStore(state => state.linkedSelection);
  const exporting = useUIStore(state => state.exportState.isExporting);
  const operationLocked = useTimelineStore(state => Boolean(state.playbackLockedReason));
  const editingDisabled = exporting || operationLocked || !getEditableTimelineSelection(project, [clip.id], linkedSelection).ids.includes(clip.id);
  const canAct = (edit = false) => {
    const state = useProjectStore.getState();
    if (state.project.id !== ownerProjectId.current || !getTimelineTrackSelection(state.getFullProject(), clip.trackId).some(item => item.id === clip.id)) return false;
    return !edit || (!useUIStore.getState().exportState.isExporting
      && !useTimelineStore.getState().playbackLockedReason
      && getEditableTimelineSelection(state.getFullProject(), [clip.id], useEditorWorkspaceStore.getState().linkedSelection).ids.includes(clip.id));
  };
  const isCaption =
    clipType === "text" &&
    (project.timeline.tracks.some(
      (track) =>
        track.id === clip.trackId &&
        (track.role === "captions" ||
          track.name.trim().toLowerCase() === "captions"),
    ) ||
      ("metadata" in clip &&
        typeof clip.metadata?.captionSource === "string"));

  const handleDelete = async () => {
    if (!canAct(true)) return;
    if (onDelete) onDelete();
    else await editTimelineSelection([clip.id], "delete");
    onClose?.();
  };

  const handleDuplicate = async () => {
    if (!canAct(true)) return;
    if (onDuplicate) onDuplicate();
    else await editTimelineSelection([clip.id], "duplicate");
    onClose?.();
  };

  const handleCopy = () => {
    if (!canAct()) return;
    const state = useProjectStore.getState();
    state.copyClips(getLinkedTimelineSelection(state.getFullProject(), [clip.id], useEditorWorkspaceStore.getState().linkedSelection));
    onClose?.();
  };

  const handleSelectTrackClips = () => {
    if (!canAct()) return;
    const project = useProjectStore.getState().getFullProject();
    selectMultiple(getTimelineTrackSelection(project, clip.trackId));
    onClose?.();
  };

  const getClipTypeLabel = () => {
    switch (clipType) {
      case "shape":
        return "Shape Clip";
      case "svg":
        return "SVG Clip";
      case "sticker":
        return "Sticker Clip";
      case "emoji":
        return "Emoji Clip";
      case "text":
        return "Text Clip";
      default:
        return "Graphics Clip";
    }
  };

  const getClipTypeIcon = () => {
    switch (clipType) {
      case "text":
        return <Type size={14} className="text-amber-400" aria-hidden />;
      default:
        return <Shapes size={14} className="text-green-400" aria-hidden />;
    }
  };

  const items: MenuProps["items"] = [
    {
      type: "group",
      label: <span className="flex items-center gap-2 text-xs">{getClipTypeIcon()}{t(getClipTypeLabel())}</span>,
    },
    { type: "divider" },
    { key: "copy", icon: <Copy size={14} aria-hidden />, label: t("Copy Clip"), onClick: handleCopy },
    { key: "duplicate", icon: <Layers size={14} aria-hidden />, label: t("Duplicate"), disabled: editingDisabled, onClick: () => void handleDuplicate() },
    { key: "select-track", icon: <ListChecks size={14} aria-hidden />, label: isCaption ? t("Select All Captions") : t("Select All Clips on Track"), onClick: handleSelectTrackClips },
  ];

  if ((clipType === "text" || clipType === "shape" || clipType === "svg") && !isCaption) {
    items.push({
      key: "replace-with-linked-composition",
      icon: <Layers size={14} aria-hidden />,
      label: <span data-testid="replace-with-linked-composition">{t("Replace with Linked Composition")}</span>,
      disabled: editingDisabled,
      onClick: () => {
        if (!canAct(true)) return;
        if (!useUIStore.getState().getSelectedClipIds().includes(clip.id)) useUIStore.getState().select({ type: "clip", id: clip.id });
        void replaceSelectionWithLinkedComposition();
        onClose?.();
      },
    });
  }

  items.push(
    { type: "divider" },
    { key: "delete", icon: <Trash2 size={14} aria-hidden />, label: t("Delete"), disabled: editingDisabled, onClick: () => void handleDelete() },
  );

  return (
    <Dropdown
      trigger={["contextMenu"]}
      onOpenChange={(open) => { if (!open) onClose?.(); }}
      menu={{ items, className: "w-[200px] [&_[role=menuitem]]:gap-2 [&_[role=menuitem]]:text-xs" }}
    >
      {children}
    </Dropdown>
  );
}
