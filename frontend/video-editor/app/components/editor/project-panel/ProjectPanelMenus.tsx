// @ts-nocheck
import React from "react";
import type { MenuProps } from "antd";
import { Dropdown } from "antd";
import {
  MEDIA_LABELS,
  getMediaLabel,
  type MediaItem,
  type MediaLabelId,
} from "@openreel/core";
import { useProjectStore } from "../../../stores/project-store";
import { useUIStore } from "../../../stores/ui-store";
import { openSourceChannelsFor, selectedAudioMediaIds } from "../../../services/audio-channels";
import { useT } from "@openreel/i18n/react";

/** Small label colour square used in bins, lists and menus. */
export const LabelChip: React.FC<{ label?: MediaLabelId | null; className?: string }> = ({ label, className }) => {
  const t = useT();
  const def = getMediaLabel(label);
  return (
    <span
      data-testid="label-chip"
      data-label={def?.id ?? "none"}
      title={def?.name ?? t("No label")}
      className={`inline-block size-2.5 shrink-0 rounded-[3px] ${def ? "" : "border border-border-strong"} ${className ?? ""}`}
      style={def ? { backgroundColor: def.color } : undefined}
    />
  );
};

/** The media ids a menu action applies to: the whole selection when the item is in it. */
export function actionTargetIds(itemId: string): string[] {
  const library = new Set(useProjectStore.getState().project.mediaLibrary.items.map((i) => i.id));
  const selected = useUIStore.getState().selectedItems.map((s) => s.id).filter((id) => library.has(id));
  return selected.includes(itemId) ? selected : [itemId];
}

type Translator = ReturnType<typeof useT>;

/** Label colour picker entries, shared by media, bin and clip menus. */
export function labelPickerMenuItems(
  t: Translator,
  {
    current,
    onPick,
    onInherit,
  }: {
    current?: MediaLabelId | null;
    onPick: (label: MediaLabelId | null) => void;
    /** Extra "Inherit from media" entry (timeline clips). */
    onInherit?: () => void;
  },
): MenuProps["items"] {
  const items: MenuProps["items"] = MEDIA_LABELS.map((label) => ({
    key: `label-${label.id}`,
    label: (
      <span className="flex items-center" data-testid={`label-${label.id}`}>
        <LabelChip label={label.id} />
        <span className="ml-2">{t(label.name)}</span>
        {current === label.id && <span className="ml-auto pl-3 text-accent">✓</span>}
      </span>
    ),
    onClick: () => onPick(label.id),
  }));
  items.push({ type: "divider" });
  items.push({
    key: "label-none",
    label: (
      <span className="flex items-center" data-testid="label-none">
        <LabelChip label={null} />
        <span className="ml-2">{t("None")}</span>
      </span>
    ),
    onClick: () => onPick(null),
  });
  if (onInherit) {
    items.push({
      key: "label-inherit",
      label: <span className="ml-[22px]" data-testid="label-inherit">{t("Inherit from media")}</span>,
      onClick: onInherit,
    });
  }
  return items;
}

/** Right-click menu around any media tile or list row. */
export const MediaItemContextMenu: React.FC<{
  item: MediaItem;
  children: React.ReactElement;
  onOpenInSource: () => void;
  onAddToTimeline: () => void;
  onDelete: () => void;
}> = ({ item, children, onOpenInSource, onAddToTimeline, onDelete }) => {
  const t = useT();
  const items: MenuProps["items"] = [
    { key: "open-in-source", label: t("Open in Source monitor"), onClick: onOpenInSource },
    { key: "add-to-timeline", label: t("Add to timeline"), onClick: onAddToTimeline },
    ...(item.type !== "image"
      ? [{
          key: "audio-channels",
          label: t("Audio channels…"),
          onClick: () => openSourceChannelsFor(selectedAudioMediaIds().includes(item.id) ? selectedAudioMediaIds() : [item.id]),
        }]
      : []),
    { key: "delete", label: t("Delete"), onClick: onDelete },
  ];
  return (
    <Dropdown
      trigger={["contextMenu"]}
      onOpenChange={(open) => {
        // Right-clicking an unselected item selects it first, like a file browser.
        if (open && !useUIStore.getState().isSelected(item.id)) useUIStore.getState().select({ type: "clip", id: item.id });
      }}
      menu={{ items, className: "w-[230px] [&_[role=menuitem]]:text-xs" }}
    >
      {children}
    </Dropdown>
  );
};
