// @ts-nocheck
import React, { useEffect, useMemo, useRef, useState } from "react";
import { useShallow } from "zustand/react/shallow";
import { Button, Dropdown, Input, Modal } from "antd";

import { Copy, Edit3, Layers, Plus, Trash2, X } from "@video-app/icons/lucide-compat";
import { ensureSequences, type Sequence } from "@openreel/core";
import { useT } from "@openreel/i18n/react";
import { useProjectStore } from "../../../stores/project-store";
import { useUIStore } from "../../../stores/ui-store";
import {
  closeSequenceTabCommand,
  deleteSequenceCommand,
  duplicateSequenceCommand,
  newSequence,
  newSequenceFromMedia,
  makeSubsequenceCommand,
  nestSelectedClips,
  openSequence,
  renameSequenceCommand,
  reorderSequenceTab,
} from "../../../services/sequence-commands";

const TAB_MIME = "application/x-openreel-sequence-tab";

const PRESETS: ReadonlyArray<{ label: string; width: number; height: number }> = [
  { label: "1080p HD", width: 1920, height: 1080 },
  { label: "4K UHD", width: 3840, height: 2160 },
  { label: "Vertical 1080×1920", width: 1080, height: 1920 },
  { label: "Square 1080", width: 1080, height: 1080 },
];

/** Everything the tab strip renders, derived once per project change that matters to it. */
function useSequenceTabs() {
  const { sequences, activeSequenceId, openSequenceIds, timeline, settings } = useProjectStore(
    useShallow((s) => ({
      sequences: s.project.sequences,
      activeSequenceId: s.project.activeSequenceId,
      openSequenceIds: s.project.openSequenceIds,
      timeline: s.project.timeline,
      settings: s.project.settings,
    })),
  );
  return useMemo(() => {
    const ready = ensureSequences({ sequences, activeSequenceId, openSequenceIds, timeline, settings } as never);
    const byId = new Map<string, Sequence>((ready.sequences ?? []).map((sequence) => [sequence.id, sequence]));
    const tabs = (ready.openSequenceIds ?? []).flatMap((id) => (byId.has(id) ? [byId.get(id) as Sequence] : []));
    return { tabs, activeId: ready.activeSequenceId as string, total: byId.size };
  }, [sequences, activeSequenceId, openSequenceIds, timeline, settings]);
}

const SequenceNameEditor: React.FC<{ sequence: Sequence; onDone: () => void }> = ({ sequence, onDone }) => {
  const t = useT();
  const [value, setValue] = useState(sequence.name);
  const ref = useRef<HTMLInputElement>(null);
  const done = useRef(false);
  useEffect(() => {
    ref.current?.focus();
    ref.current?.select();
  }, []);
  const finish = (commit: boolean) => {
    if (done.current) return;
    done.current = true;
    if (commit && value.trim() && value.trim() !== sequence.name) void renameSequenceCommand(sequence.id, value);
    onDone();
  };
  return (
    <input
      ref={ref}
      data-testid="sequence-name-input"
      aria-label={t("Rename sequence {name}", { name: sequence.name })}
      value={value}
      onChange={(event) => setValue(event.target.value)}
      onClick={(event) => event.stopPropagation()}
      onDoubleClick={(event) => event.stopPropagation()}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.key === "Enter") finish(true);
        else if (event.key === "Escape") finish(false);
      }}
      onBlur={() => finish(true)}
      className="h-[18px] w-[120px] min-w-0 rounded-[3px] border border-accent bg-bg-0 px-1 text-[11.5px] text-(--text-primary) outline-none"
    />
  );
};

export const NewSequenceDialog: React.FC<{ open: boolean; onOpenChange: (open: boolean) => void }> = ({ open, onOpenChange }) => {
  const t = useT();
  const settings = useProjectStore((s) => s.project.settings);
  const [name, setName] = useState("");
  const [preset, setPreset] = useState(-1);
  const [fps, setFps] = useState(String(settings.frameRate));
  useEffect(() => {
    if (open) {
      setName("");
      setPreset(-1);
      setFps(String(settings.frameRate));
    }
  }, [open, settings.frameRate]);
  const chosen = preset >= 0 ? PRESETS[preset] : { width: settings.width, height: settings.height };
  const submit = async () => {
    const frameRate = Number(fps);
    const result = await newSequence({
      name: name.trim() || undefined,
      settings: { width: chosen.width, height: chosen.height, ...(frameRate > 0 ? { frameRate } : {}) },
    });
    if (result.ok) onOpenChange(false);
  };
  return (
    <Modal
  open={open}
  onCancel={() => onOpenChange(false)}
  footer={null}
  title={null}
  width={380}
  destroyOnHidden
  className="max-w-[380px]"
>
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className="m-0 text-lg font-semibold">{t("New sequence")}</h3>
          <p className="m-0 text-sm text-(--text-primary)-2">{t("Opens in its own tab. It starts empty with a video and an audio track.")}</p>
        </div>
        <div className="flex flex-col gap-2.5 text-xs">
          <label className="flex flex-col gap-1">
            {t("Name")}
            <Input data-testid="new-sequence-name" value={name} placeholder={t("Sequence")} onChange={(event) => setName(event.target.value)} onKeyDown={(event) => event.key === "Enter" && void submit()} />
          </label>
          <label className="flex flex-col gap-1">
            {t("Settings")}
            <select
              data-testid="new-sequence-preset"
              value={preset}
              onChange={(event) => setPreset(Number(event.target.value))}
              className="h-8 rounded-md border border-border bg-bg-2 px-2 text-xs text-(--text-primary)"
            >
              <option value={-1}>{t("Same as current (")}{settings.width}×{settings.height})</option>
              {PRESETS.map((item, index) => (
                <option key={item.label} value={index}>{t(item.label)}</option>
              ))}
            </select>
          </label>
          <label className="flex flex-col gap-1">
            {t("Frame rate")}
            <Input data-testid="new-sequence-fps" inputMode="decimal" value={fps} onChange={(event) => setFps(event.target.value)} />
          </label>
        </div>
        <div className="mt-4 flex flex-row justify-end gap-2">
          <Button type="default" onClick={() => onOpenChange(false)}>{t("Cancel")}</Button>
          <Button type="primary" data-testid="new-sequence-create" onClick={() => void submit()}>{t("Create")}</Button>
        </div>
      </Modal>
  );
};

/**
 * Sequence tabs above the timeline: open, close, rename (double-click),
 * reorder (drag). Closing a tab never deletes the sequence; it stays in the
 * Project panel.
 */
export const SequenceTabs: React.FC = React.memo(function SequenceTabs() {
  const t = useT();
  const { tabs, activeId, total } = useSequenceTabs();
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [dragOver, setDragOver] = useState<string | null>(null);
  const library = useProjectStore((s) => s.project.mediaLibrary.items);
  const libraryIds = useMemo(() => new Set(library.map((item) => item.id)), [library]);
  // Primitive selectors: a timeline clip selection does not change either, so the tab strip skips that render.
  const selectedMediaId = useUIStore((s) => s.selectedItems.find((item) => libraryIds.has(item.id))?.id);
  const hasSelectedClips = useUIStore((s) => s.selectedItems.length > 0);

  return (
    <div
      role="tablist"
      aria-label={t("Sequences")}
      data-testid="sequence-tabs"
      className="workspace-sequence-tabs flex h-6.5 shrink-0 items-stretch gap-px
      overflow-x-auto overflow-y-hidden  border-border bg-bg-0 px-1 scrollbar-none"
    >
      {tabs.map((sequence, index) => {
        const active = sequence.id === activeId;
        return (
          <Dropdown
            key={sequence.id}
            trigger={["contextMenu"]}
            menu={{
              className: "w-[190px] [&_[role=menuitem]]:gap-2 [&_[role=menuitem]]:text-xs",
              items: [
                { key: "rename", icon: <Edit3 size={13} aria-hidden />, label: t("Rename") },
                { key: "duplicate", icon: <Copy size={13} aria-hidden />, label: t("Duplicate") },
                { key: "close", icon: <X size={13} aria-hidden />, label: t("Close tab"), disabled: tabs.length <= 1 },
                { type: "divider" },
                { key: "delete", icon: <Trash2 size={13} aria-hidden />, label: t("Delete sequence"), disabled: total <= 1, danger: true },
              ],
              onClick: ({ key, domEvent }) => {
                domEvent.stopPropagation();
                if (key === "rename") setRenamingId(sequence.id);
                else if (key === "duplicate") void duplicateSequenceCommand(sequence.id);
                else if (key === "close") void closeSequenceTabCommand(sequence.id);
                else if (key === "delete") void deleteSequenceCommand(sequence.id);
              },
            }}
          >
              <div
                role="tab"
                aria-selected={active}
                tabIndex={0}
                data-testid="sequence-tab"
                data-sequence-id={sequence.id}
                data-active={active}
                draggable={renamingId !== sequence.id}
                onDragStart={(event) => {
                  event.dataTransfer.setData(TAB_MIME, sequence.id);
                  event.dataTransfer.effectAllowed = "move";
                }}
                onDragOver={(event) => {
                  if (!event.dataTransfer.types.includes(TAB_MIME)) return;
                  event.preventDefault();
                  setDragOver(sequence.id);
                }}
                onDragLeave={() => setDragOver((current) => (current === sequence.id ? null : current))}
                onDrop={(event) => {
                  setDragOver(null);
                  const id = event.dataTransfer.getData(TAB_MIME);
                  if (!id || id === sequence.id) return;
                  event.preventDefault();
                  void reorderSequenceTab(id, index);
                }}
                onClick={() => !active && void openSequence(sequence.id)}
                onDoubleClick={() => setRenamingId(sequence.id)}
                onKeyDown={(event) => {
                  if (event.target !== event.currentTarget) return;
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    if (!active) void openSequence(sequence.id);
                  } else if (event.key === "F2") setRenamingId(sequence.id);
                }}
                className={`group flex max-w-47.5 shrink-0 cursor-pointer select-none items-center gap-1.5 border-x border-t px-2 text-[11.5px] transition-colors ${
                  active
                    ? "border-border border-b-transparent bg-tl-bg text-(--text-primary) shadow-[inset_0_2px_0_0_var(--accent,#10b981)]"
                    : "border-transparent text-(--text-primary)-3 hover:bg-bg-2 hover:text-(--text-primary)"
                } ${dragOver === sequence.id ? "ring-1 ring-inset ring-accent/70" : ""}`}
              >
                <Layers size={12} aria-hidden className={active ? "text-accent" : "text-(--text-primary)-muted"} />
                {renamingId === sequence.id ? (
                  <SequenceNameEditor sequence={sequence} onDone={() => setRenamingId(null)} />
                ) : (
                  <span className="min-w-0 truncate" title={sequence.name} data-testid="sequence-tab-name">{sequence.name}</span>
                )}
                {tabs.length > 1 && (
                  <button
                    type="button"
                    aria-label={t("Close sequence {name}", { name: sequence.name })}
                    data-testid="sequence-tab-close"
                    onClick={(event) => {
                      event.stopPropagation();
                      void closeSequenceTabCommand(sequence.id);
                    }}
                    className="flex h-4 w-4 shrink-0 items-center justify-center rounded-[3px] text-(--text-primary)-muted opacity-60 hover:bg-bg-3 hover:text-(--text-primary) group-hover:opacity-100"
                  >
                    <X size={10} aria-hidden />
                  </button>
                )}
              </div>
          </Dropdown>
        );
      })}
      <Dropdown
  trigger={["click"]}
  menu={{ items: [({ key: "k0", label: (<>{t("New sequence")}</>), onClick: () => (() => void newSequence())({ preventDefault() {}, stopPropagation() {} } as any) }), ({ key: "k1", label: (<>{t("New sequence with settings…")}</>), onClick: () => (() => setDialogOpen(true))({ preventDefault() {}, stopPropagation() {} } as any) }), ({ key: "k2", label: (<>{t("New sequence from selected media")}</>), onClick: () => (() => selectedMediaId && void newSequenceFromMedia(selectedMediaId))({ preventDefault() {}, stopPropagation() {} } as any), disabled: !selectedMediaId }), ({ key: "k3", label: (<>{t("Nest selected clips")}</>), onClick: () => (() => void nestSelectedClips())({ preventDefault() {}, stopPropagation() {} } as any), disabled: !hasSelectedClips }), ({ key: "k4", label: (<>{t("Make subsequence from In/Out or selection")}</>), onClick: () => (() => void makeSubsequenceCommand())({ preventDefault() {}, stopPropagation() {} } as any) })], className: "w-[230px] [&_[role=menuitem]]:text-xs" }}
  placement="bottomLeft"
>
  <button
            type="button"
            aria-label={t("New sequence")}
            data-testid="sequence-tab-new"
            className="my-auto ml-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-[4px] text-(--text-primary)-3 hover:bg-bg-2 hover:text-(--text-primary)"
          >
            <Plus size={12} aria-hidden />
          </button>
</Dropdown>
      <NewSequenceDialog open={dialogOpen} onOpenChange={setDialogOpen} />
    </div>
  );
});
