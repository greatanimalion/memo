// @ts-nocheck
import React, { useEffect, useMemo, useRef, useState } from "react";
import { useShallow } from "zustand/react/shallow";
import { ChevronRight, Copy, Edit3, Layers, Plus, Trash2 } from "@video-app/icons/lucide-compat";
import {
  countSequenceInstances,
  ensureSequences,
  sequenceContentDuration,
  type Sequence,
} from "@openreel/core";
import { useT } from "@openreel/i18n/react";
import { useProjectStore } from "../../../stores/project-store";
import { useProjectPanelStore } from "../../../stores/project-panel-store";
import { formatFrameTimecode } from "../../../utils/frame-timecode";
import {
  deleteSequenceCommand,
  duplicateSequenceCommand,
  newSequence,
  openSequence,
  renameSequenceCommand,
} from "../../../services/sequence-commands";
import { SEQUENCE_IDS_MIME } from "./dnd";
import type { ProjectPanelData } from "./useProjectPanelData";
import { Dropdown } from "antd";

const RowNameEditor: React.FC<{ sequence: Sequence; onDone: () => void }> = ({ sequence, onDone }) => {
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
      data-testid="sequence-row-input"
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
      className="h-[18px] min-w-0 flex-1 rounded-[3px] border border-accent bg-bg-0 px-1 text-[11.5px] text-(--text-primary) outline-none"
    />
  );
};

/**
 * Sequences in the Project panel (filed into bins like media). Double-click
 * opens one in a tab; dragging one onto a timeline lane nests it; dragging
 * onto a bin files it.
 */
export const SequencesSection: React.FC<{ data: ProjectPanelData; trailing?: React.ReactNode }> = ({ data, trailing }) => {
  const t = useT();
  const { sequences: storedSequences, activeSequenceId, openSequenceIds, timeline, settings, compounds } = useProjectStore(
    useShallow((s) => ({
      sequences: s.project.sequences,
      activeSequenceId: s.project.activeSequenceId,
      openSequenceIds: s.project.openSequenceIds,
      timeline: s.project.timeline,
      settings: s.project.settings,
      compounds: s.project.compoundClips,
    })),
  );
  const query = useProjectPanelStore((s) => s.query);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [userCollapsed, setUserCollapsed] = useState<boolean | null>(null);
  const bins = useMemo(() => new Set(data.bins.map((bin) => bin.id)), [data.bins]);
  const project = useMemo(
    () => ensureSequences({ sequences: storedSequences, activeSequenceId, openSequenceIds, timeline, settings, compoundClips: compounds } as never),
    [storedSequences, activeSequenceId, openSequenceIds, timeline, settings, compounds],
  );
  const rows = useMemo(() => {
    const all = project.sequences ?? [];
    const needle = query.trim().toLowerCase();
    return all.filter((sequence) => {
      const home = sequence.binId && bins.has(sequence.binId) ? sequence.binId : null;
      return data.searching ? sequence.name.toLowerCase().includes(needle) : home === data.currentBinId;
    });
  }, [project, bins, data.currentBinId, data.searching, query]);

  // A lone sequence is already open in the timeline, so its row stays folded and
  // the media grid keeps the height; with two or more the list opens by itself.
  const collapsed = userCollapsed ?? rows.length <= 1;

  return (
    <section data-testid="sequences-section"  className="shrink-0 border-b border-border/60 px-2 py-1.5">
      <div className="flex h-5 items-center gap-1 text-[10.5px] font-medium uppercase tracking-wide text-(--text-secondary)">
        <button
          type="button"
          aria-expanded={!collapsed}
          aria-label={collapsed ? t("Expand sequences") : t("Collapse sequences")}
          onClick={() => setUserCollapsed(!collapsed)}
          className="flex items-center gap-1 hover:text-(--text-primary)"
        >
          <ChevronRight size={11} aria-hidden className={collapsed ? "" : "rotate-90"} />
          {t("Sequences")}
          <span className="font-normal normal-case text-(--text-primary)-3">{rows.length}</span>
        </button>
        {trailing && <div className="ml-auto min-w-0">{trailing}</div>}
        <button
          type="button"
          aria-label={t("New sequence")}
          data-testid="sequence-panel-new"
          onClick={() => void newSequence()}
          className={`${trailing ? "" : "ml-auto "}flex h-4 w-4 shrink-0 items-center justify-center rounded-[3px] hover:bg-bg-2 hover:text-(--text-primary)g`}
        >
          <Plus size={11} aria-hidden />
        </button>
      </div>
      {!collapsed && (
        <ul className="mt-0.5 flex flex-col gap-px" aria-label={t("Sequences")}>
          {rows.map((sequence) => {
            const active = sequence.id === project.activeSequenceId;
            const instances = countSequenceInstances(project, sequence.id);
            const duration = sequenceContentDuration(sequence.id === project.activeSequenceId ? project.timeline : sequence.timeline);
            return (
              <li key={sequence.id}>
                <Dropdown
                  trigger={["contextMenu"]}
                  menu={{
                    items: [
                      { key: "open", label: <div className="flex items-center gap-3"><Layers size={13} aria-hidden />{t("Open in timeline")}</div> },
                      { key: "rename", label: <div className="flex items-center gap-3"><Edit3 size={13} aria-hidden />{t("Rename")}</div> },
                      { key: "duplicate", label: <div className="flex items-center gap-3"><Copy size={13} aria-hidden />{t("Duplicate")}</div> },
                      { type: "divider" },
                      { key: "delete", label: <div className="flex items-center gap-3"><Trash2 size={13} aria-hidden />{t("Delete")}</div>, danger: true, disabled: (project.sequences?.length ?? 0) <= 1 },
                    ],
                    onClick: ({ key }) => {
                      if (key === "open") void openSequence(sequence.id);
                      else if (key === "rename") setRenamingId(sequence.id);
                      else if (key === "duplicate") void duplicateSequenceCommand(sequence.id);
                      else if (key === "delete") void deleteSequenceCommand(sequence.id);
                    },
                  }}
                >
                  <div
                    role="button"
                    tabIndex={0}
                    draggable={renamingId !== sequence.id}
                    data-testid="sequence-row"
                    data-sequence-id={sequence.id}
                    data-active={active}
                    aria-label={t("Sequence {name}", { name: sequence.name })}
                    onDragStart={(event) => {
                      event.dataTransfer.setData(SEQUENCE_IDS_MIME, JSON.stringify([sequence.id]));
                      event.dataTransfer.setData("application/json", JSON.stringify({ sequenceId: sequence.id }));
                      event.dataTransfer.effectAllowed = "copyMove";
                    }}
                    onDoubleClick={() => void openSequence(sequence.id)}
                    onKeyDown={(event) => {
                      if (event.target !== event.currentTarget) return;
                      if (event.key === "Enter") void openSequence(sequence.id);
                      else if (event.key === "F2") setRenamingId(sequence.id);
                    }}
                    className={`flex h-6.5 cursor-pointer items-center gap-2 rounded-sm px-1.5 text-[11.5px] outline-none transition-colors focus-visible:ring-1 focus-visible:ring-accent/60 ${
                      active ? "bg-accent-soft text-(--text-primary)" : "text-(--text-primary)-2 hover:bg-bg-2 hover:text-(--text-primary)"
                    }`}
                  >
                    <span
                      className="flex h-4 w-5.5 shrink-0 items-center justify-center rounded-[3px] bg-bg-3"
                      style={sequence.color ? { color: sequence.color } : undefined}
                    >
                      <Layers size={11} aria-hidden />
                    </span>
                    {renamingId === sequence.id ? (
                      <RowNameEditor sequence={sequence} onDone={() => setRenamingId(null)} />
                    ) : (
                      <span className="min-w-0 flex-1 truncate" title={sequence.name}>{sequence.name}</span>
                    )}
                    <span className="shrink-0 font-mono text-[10px] text-(--text-primary)-muted">{formatFrameTimecode(duration, sequence.id === project.activeSequenceId ? settings.frameRate : sequence.settings.frameRate)}</span>
                    {instances > 0 && (
                      <span className="shrink-0 rounded-[3px] bg-bg-3 px-1 text-[9.5px] text-(--text-primary)-3" title={instances === 1 ? t("Nested {instances} time", { instances }) : t("Nested {instances} times", { instances })}>
                        ×{instances}
                      </span>
                    )}
                  </div>
                </Dropdown>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
};
