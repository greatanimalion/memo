// @ts-nocheck
import React, { useEffect, useMemo, useState } from "react";
import { Button, Input, Modal, Dropdown, type MenuProps } from "antd";

import { ChevronRight, Columns3, FolderPlus, FolderInput, FolderSearch, LayoutGrid, List, ListVideo, Search } from "@video-app/icons/lucide-compat";
import {
  MEDIA_COLUMNS,
  binDeletionImpact,
  binsOf,
  savableSmartBinSearch,
  uniqueBinName,
  type MediaColumnId,
} from "@openreel/core";
import { useT } from "@openreel/i18n/react";
import { useProjectStore } from "../../../stores/project-store";
import { useProjectPanelStore } from "../../../stores/project-panel-store";
import { useUIStore } from "../../../stores/ui-store";
import {
  commitPendingBin,
  createBinHere,
  createSmartBin,
  deleteBinWithContents,
  deleteSmartBin,
  renameSmartBin,
  newBinFromSelection,
  renameMediaItem,
  runOrganize,
  setMediaText,
  setMediaVrProperties,
} from "../../../services/project-panel-commands";
import { useBinDropTarget } from "./BinViews";
import { InterpretFootageDialog } from "./InterpretFootageDialog";
import { actionTargetIds } from "./ProjectPanelMenus";
import { RawSourceSettingsDialog } from "./RawSourceSettingsDialog";
import type { ProjectPanelData } from "./useProjectPanelData";

// VR Properties loads when the dialog is opened.
const AutomateToSequenceDialog = React.lazy(() => import("./AutomateToSequenceDialog").then((m) => ({ default: m.AutomateToSequenceDialog })));
const VrPropertiesDialog = React.lazy(() => import("../VrPropertiesDialog").then((m) => ({ default: m.VrPropertiesDialog })));

const iconButton = "h-[26px] w-[26px] shrink-0 border border-bg-3 ";
const iconBtn = {
  height: "26px",
  width: "26px",
  padding: "0",
}

const Crumb: React.FC<{ label: string; binId: string | null; current: boolean }> = ({ label, binId, current }) => {
  const drop = useBinDropTarget(binId);
  return (
    <button
      type="button"
      data-testid="breadcrumb"
      data-bin-id={binId ?? "root"}
      aria-current={current ? "page" : undefined}
      onClick={() => useProjectPanelStore.getState().openBin(binId)}
      {...drop.handlers}
      className={`max-w-30 truncate rounded-sm px-1.5 py-0.5 text-[11.5px] ${drop.isOver ? "bg-accent-soft text-accent ring-1 ring-accent/60" : current ? "text-(--text-primary)" : "text-(--text-primary)-muted hover:bg-bg-2 hover:text-(--text-primary)"
        }`}
    >
      {label}
    </button>
  );
};

/** Breadcrumb + bin / view / column / search-scope controls above the media. */
/** Name field shown while a new bin is pending; Enter / blur creates it, Escape cancels. */
const PendingBinRow: React.FC<{ placeholder: string }> = ({ placeholder }) => {
  const t = useT();
  const pending = useProjectPanelStore((s) => s.pendingBin);
  const [value, setValue] = useState("");
  const done = React.useRef(false);
  useEffect(() => {
    done.current = false;
    setValue("");
  }, [pending]);
  if (!pending) return null;
  const finish = (commit: boolean) => {
    if (done.current) return;
    done.current = true;
    if (commit) void commitPendingBin(value.trim() || placeholder);
    else useProjectPanelStore.getState().setPendingBin(null);
  };
  return (
    <div className="flex items-center gap-2 px-2.5 pb-1.5 text-[11.5px] text-(--text-primary)-muted" data-testid="pending-bin">
      <FolderPlus size={13} aria-hidden />
      <input
        autoFocus
        aria-label={t("New bin name")}
        data-testid="bin-name-input"
        placeholder={placeholder}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        onKeyDown={(event) => {
          event.stopPropagation();
          if (event.key === "Enter") finish(true);
          else if (event.key === "Escape") finish(false);
        }}
        onBlur={() => finish(true)}
        className="min-w-0 flex-1 rounded-sm border border-accent bg-bg-0 px-1.5 py-0.5 text-[11.5px] text-(--text-primary) outline-none"
      />
      {pending.mediaIds.length > 0 && <span>{pending.mediaIds.length} {t("selected")}</span>}
    </div>
  );
};

const SmartBinsMenu: React.FC<{ data: ProjectPanelData }> = ({ data }) => {
  const t = useT();
  const query = useProjectPanelStore((s) => s.query);
  const searchColumn = useProjectPanelStore((s) => s.searchColumn);
  const active = data.activeSmartBin;
  // Typed inside a smart bin, the view is the bin narrowed by the text: save exactly that.
  const savable = savableSmartBinSearch(active, query, searchColumn);
  const canSave = savable !== null;
  const items: MenuProps["items"] = [
    { key: "header", type: "group", label: t("Smart bins") },
    ...data.smartBins.map((bin) => ({
      key: bin.id,
      label: (
        <span className="flex items-center">
          <span className="min-w-0 flex-1 truncate">{bin.name}</span>
          <span className="ml-2 tabular-nums text-(--text-primary)-muted" data-testid="smart-bin-count">{data.smartBinCounts.get(bin.id) ?? 0}</span>
        </span>
      ),
      ...(active?.id === bin.id ? { icon: <span className="text-accent">✓</span> } : {}),
    })),
    { type: "divider" },
    {
      key: "save",
      label: t("Save current search as smart bin"),
      disabled: !canSave,
    },
    ...(active
      ? [
        { key: "rename", label: t('Rename "{name}"…', { name: active.name }) },
        { key: "delete", label: t('Delete "{name}"', { name: active.name }), danger: true },
      ]
      : []),
  ];
  const onClick: MenuProps["onClick"] = ({ key }) => {
    const store = useProjectPanelStore.getState();
    if (key === "save") {
      if (!savable) return;
      void createSmartBin({ name: query.trim().slice(0, 40), query: savable.query, column: savable.column }).then(({ outcome, smartBinId }) => {
        if (outcome.success && smartBinId) store.openSmartBin(smartBinId);
      });
    } else if (key === "rename" && active) {
      store.openDialog({ kind: "rename-smart-bin", smartBinId: active.id });
    } else if (key === "delete" && active) {
      void runOrganize("Delete smart bin", deleteSmartBin(active.id));
    } else {
      store.openSmartBin(key);
    }
  };
  return (
    <Dropdown
      trigger={["click"]}
      placement="bottomRight"
      menu={{ items, onClick, className: "max-h-[320px] w-[260px] overflow-auto text-xs" }}
    >
      <Button
        htmlType="button"
        type="text"
        style={iconBtn}
        aria-label={t("Smart bins")}
        title={t("Smart bins: saved searches that update live")}
      >
        <FolderSearch size={14} aria-hidden />
      </Button>
    </Dropdown>
  );
};

export const ProjectPanelBar: React.FC<{ data: ProjectPanelData; selectionCount: number }> = ({ data, selectionCount }) => {
  const t = useT();
  const view = useProjectPanelStore((s) => s.view);
  const setView = useProjectPanelStore((s) => s.setView);
  const columns = useProjectPanelStore((s) => s.columns);
  const toggleColumn = useProjectPanelStore((s) => s.toggleColumn);
  const searchColumn = useProjectPanelStore((s) => s.searchColumn);
  const setSearchColumn = useProjectPanelStore((s) => s.setSearchColumn);
  const query = useProjectPanelStore((s) => s.query);
  const searchLabel = searchColumn === "all" ? "All columns" : (MEDIA_COLUMNS.find((c) => c.id === searchColumn)?.title ?? "All columns");

  return (
    <>
      <div className="flex items-center gap-1 px-2.5 pb-1.5" data-testid="project-panel-bar">
        <nav aria-label={t("Bin path")} className="flex min-w-0 flex-1 items-center overflow-hidden">
          {data.activeSmartBin ? (
            <span className="flex min-w-0 items-center gap-1.5 px-1.5 text-[11.5px] text-(--text-primary)" data-testid="smart-bin-crumb">
              <FolderSearch size={12} className="shrink-0 text-accent" aria-hidden />
              <span className="truncate" title={`${data.activeSmartBin.name}: ${data.activeSmartBin.query}`}>{data.activeSmartBin.name}</span>
              <span className="shrink-0 tabular-nums text-(--text-primary)-muted" data-testid="smart-bin-crumb-count">{data.items.length}</span>
              <Button
                type="button"
                aria-label={t("Back to the project")}
                title={t("Back to the project")}
                data-testid="smart-bin-exit"
                onClick={() => useProjectPanelStore.getState().openSmartBin(null)}
                className="shrink-0 rounded-sm p-0!"
              >
                ×
              </Button>
            </span>
          ) : data.searching ? (
            <span className="truncate px-1.5 text-[11.5px] text-(--text-primary)-muted" data-testid="search-scope">
              {data.items.length} {t("result")}{data.items.length === 1 ? "" : "s"} {t("for \"")}{query.trim()}{t("\" in")} {searchLabel}
            </span>
          ) : (
            <>
              <Crumb label={t("Project")} binId={null} current={data.path.length === 0} />
              {data.path.map((bin, index) => (
                <React.Fragment key={bin.id}>
                  <ChevronRight size={11} className="shrink-0 text-(--text-primary)-muted" aria-hidden />
                  <Crumb label={bin.name} binId={bin.id} current={index === data.path.length - 1} />
                </React.Fragment>
              ))}
            </>
          )}
        </nav>
        <Button htmlType="button" type="text" style={iconBtn} aria-label={t("New bin")} title={t("New bin")} onClick={() => void createBinHere()}>
          <FolderPlus size={14} aria-hidden />
        </Button>
        <Button
          htmlType="button"
          type="text"
          style={iconBtn}
          aria-label={t("New bin from selection")}
          title={t("New bin from selection")}
          disabled={selectionCount === 0}
          onClick={() => void newBinFromSelection()}
        >
          <FolderInput size={14} aria-hidden />
        </Button>
        <Button
          htmlType="button"
          type="text"
          style={iconBtn}
          aria-label={t("Automate to Sequence")}
          title={t("Automate to Sequence")}
          data-testid="automate-to-sequence"
          disabled={selectionCount === 0}
          onClick={() => useProjectPanelStore.getState().openDialog({ kind: "automate-to-sequence" })}
        >
          <ListVideo size={14} aria-hidden />
        </Button>
        <SmartBinsMenu data={data} />
        <Dropdown
          trigger={["click"]}
          placement="bottomRight"
          menu={{
            items: [
              { key: "header", type: "group", label: t("Search in") },
              ...([{ id: "all", title: "All columns" }, ...MEDIA_COLUMNS] as Array<{ id: MediaColumnId | "all"; title: string }>).map((c) => ({
                key: c.id,
                label: t(c.title),
                ...(searchColumn === c.id ? { icon: <span className="text-accent">✓</span> } : {}),
              })),
            ],
            onClick: ({ key }) => setSearchColumn(key as MediaColumnId | "all"),
            className: "max-h-[320px] w-[170px] overflow-auto text-xs",
          }}
        >
          <Button htmlType="button" type="text" style={iconBtn} aria-label={t("Search in column")} title={t("Search in: {searchLabel}", { searchLabel })}>
            <Search size={14} aria-hidden />
          </Button>
        </Dropdown>
        {view === "list" && (
          <Dropdown
            trigger={["click"]}
            placement="bottomRight"
            menu={{
              items: [
                { key: "header", type: "group", label: t("Columns") },
                ...MEDIA_COLUMNS.map((c) => ({
                  key: c.id,
                  label: t(c.title),
                  ...(columns.includes(c.id) ? { icon: <span className="text-accent">✓</span> } : {}),
                })),
              ],
              onClick: ({ key }) => toggleColumn(key as MediaColumnId),
              className: "max-h-[360px] w-[170px] overflow-auto text-xs",
            }}
          >
            <Button htmlType="button" type="text" style={iconBtn} aria-label={t("Columns")} title={t("Show or hide columns")}>
              <Columns3 size={14} aria-hidden />
            </Button>
          </Dropdown>
        )}

        <div role="group" aria-label={t("View")}  className="flex items-center   p-1 gap-1" style={{ backgroundColor: "var(--bg-tertiary)" }}>
          <button
            type="button"
            aria-label={t("Grid view")}
            aria-pressed={view === "grid"}
            title={t("Grid view")}
            onClick={() => setView("grid")}
            style={{
              backgroundColor: view === "grid" ? "var(--bg-primary)" : "transparent",
              color:view === "list"? "var(--text-secondary)":'none',
              boxShadow: view === "grid" ? "var(--shadow-sm)" : "none",
            }}
            // className={`rounded p-1.5 transition-colors ${view === "grid" ? "bg-bg-0 text-(--text-primary) shadow-sm" : "text-(--text-primary)-3 hover:text-(--text-primary)-2"}`}
          >
            <LayoutGrid size={14} aria-hidden />
          </button>
          <button
            type="button"
            aria-label={t("List view")}
            aria-pressed={view === "list"}
            title={t("List view")}
            onClick={() => setView("list")}
            style={{
                    backgroundColor: view === "list" ? "var(--bg-primary)" : "transparent",
                    color:view === "grid"? "var(--text-secondary)":'none',
                    boxShadow: view === "list" ? "var(--shadow-sm)" : "none",
                  }}
            // className={`rounded p-1.5 transition-colors ${view === "list" ? "bg-bg-0 text-(--text-primary) shadow-sm" : "text-(--text-primary)-3 hover:text-(--text-primary)-2"}`}
          >
            <List size={14} aria-hidden />
          </button>
        </div>
      </div>
      <PendingBinRow placeholder={uniqueBinName(data.bins, data.currentBinId ?? undefined)} />
    </>
  );
};

/** Rename / comment / description prompts and the delete-bin confirmation. */
export const ProjectPanelDialogs: React.FC = () => {
  const t = useT();
  const dialog = useProjectPanelStore((s) => s.dialog);
  const close = () => useProjectPanelStore.getState().openDialog(null);
  const project = useProjectStore((s) => s.project);
  const bins = useMemo(() => binsOf(project), [project]);
  const [text, setText] = useState("");
  const media = dialog && "mediaId" in dialog ? project.mediaLibrary.items.find((i) => i.id === dialog.mediaId) : undefined;

  useEffect(() => {
    if (dialog?.kind === "rename-smart-bin") {
      setText(project.smartBins?.find((b) => b.id === dialog.smartBinId)?.name ?? "");
      return;
    }
    if (!dialog || !media) return;
    setText(dialog.kind === "rename-media" ? media.name : dialog.kind === "delete-bin" || dialog.kind === "automate-to-sequence" || dialog.kind === "interpret-footage" || dialog.kind === "raw-settings" || dialog.kind === "vr-properties" ? "" : (media[dialog.kind] ?? ""));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dialog?.kind, media?.id]);

  if (dialog?.kind === "rename-smart-bin") {
    const bin = project.smartBins?.find((b) => b.id === dialog.smartBinId);
    if (!bin) return null;
    const submit = () => {
      const id = bin.id;
      close();
      void runOrganize("Rename smart bin", renameSmartBin(id, text));
    };
    return (
      <Modal
        open
        onCancel={close}
        footer={null}
        title={null}
        width={400}
        destroyOnHidden
        className="max-w-100 border-border bg-bg-1 text-(--text-primary)"
      >
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className="m-0 text-lg font-semibold">{t("Rename smart bin")}</h3>
          <p className="m-0 truncate text-sm text-(--text-primary)-2">{bin.query}</p>
        </div>
        <Input autoFocus aria-label={t("Smart bin name")} value={text} onChange={(event) => setText(event.target.value)} onKeyDown={(event) => event.key === "Enter" && submit()} />
        <div className="mt-4 flex flex-row justify-end gap-2">
          <Button type="default" onClick={close}>{t("Cancel")}</Button>
          <Button type="primary" onClick={submit}>{t("Save")}</Button>
        </div>
      </Modal>
    );
  }

  if (dialog?.kind === "delete-bin") {
    const bin = bins.find((b) => b.id === dialog.binId);
    const impact = bin ? binDeletionImpact(project, bin.id) : null;
    return (
      <Modal
        open
        onCancel={close}
        footer={null}
        title={null}
        width={420}
        destroyOnHidden
        className="max-w-105 border-border bg-bg-1 text-(--text-primary)"
      >
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className="m-0 text-lg font-semibold">{t("Delete bin \"")}{bin?.name}"?</h3>
          <p className="m-0 text-sm text-(--text-primary)-2">
            {impact && (impact.mediaIds.length > 0 || impact.binIds.length > 1) ? (
              <>
                {impact.binIds.length > 1 && t("Nested bins to remove: {count}. ", { count: impact.binIds.length - 1 })}
                {impact.mediaIds.length === 1
                  ? t("This also deletes 1 media item.")
                  : t("This also deletes {count} media items.", { count: impact.mediaIds.length })}
                {" "}
                {impact.clipCount > 0 && t("Timeline clips affected: {count}. ", { count: impact.clipCount })}
                {t("You can undo this.")}
              </>
            ) : t("The bin is empty.")}
          </p>
        </div>
        <div className="mt-4 flex flex-row justify-end gap-2">
          <Button type="default" onClick={close}>{t("Cancel")}</Button>
          <Button
            data-testid="confirm-delete-bin"
            type="primary" danger
            onClick={() => {
              const id = dialog.binId;
              close();
              void runOrganize("Delete bin", deleteBinWithContents(id));
            }}
          >
            {t("Delete bin")}{impact && impact.mediaIds.length ? t(" and contents") : ""}
          </Button>
        </div>
      </Modal>
    );
  }

  if (dialog?.kind === "automate-to-sequence") {
    return (
      <React.Suspense fallback={null}>
        <AutomateToSequenceDialog onClose={close} />
      </React.Suspense>
    );
  }

  if (dialog?.kind === "raw-settings") {
    return media ? <RawSourceSettingsDialog key={media.id} media={media} onClose={close} /> : null;
  }

  if (dialog?.kind === "vr-properties") {
    return media ? (
      <React.Suspense fallback={null}>
        <VrPropertiesDialog
          key={media.id}
          title={t("VR Properties")}
          subtitle={media.name}
          value={media.vrProperties ?? (media.metadata.vr?.source === "metadata" ? media.metadata.vr : undefined)}
          detected={media.metadata.vr}
          onClose={close}
          onApply={(vr) => void runOrganize("VR properties", setMediaVrProperties(actionTargetIds(media.id), vr))}
        />
      </React.Suspense>
    ) : null;
  }

  if (dialog?.kind === "interpret-footage") {
    return media ? <InterpretFootageDialog key={media.id} media={media} onClose={close} /> : null;
  }

  if (dialog && media) {
    const title = dialog.kind === "rename-media" ? "Rename media" : dialog.kind.charAt(0).toUpperCase() + dialog.kind.slice(1);
    const submit = () => {
      const id = media.id;
      const kind = dialog.kind;
      close();
      void runOrganize(
        title,
        kind === "rename-media" ? renameMediaItem(id, text) : setMediaText(id, kind, text),
      );
    };
    return (
      <Modal
        open
        onCancel={close}
        footer={null}
        title={null}
        width={400}
        destroyOnHidden
        className="max-w-[400px] border-border bg-bg-1 text-(--text-primary)"
      >
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className="m-0 text-lg font-semibold">{title}</h3>
          <p className="m-0 truncate text-sm text-(--text-primary)-2">{media.name}</p>
        </div>
        <Input
          autoFocus
          aria-label={title}
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => event.key === "Enter" && submit()}
        />
        <div className="mt-4 flex flex-row justify-end gap-2">
          <Button type="default" onClick={close}>{t("Cancel")}</Button>
          <Button type="primary" onClick={submit}>{t("Save")}</Button>
        </div>
      </Modal>
    );
  }
  return null;
};

/** Selection count helper for the bar. */
export const useMediaSelectionCount = (): number => {
  const items = useProjectStore((s) => s.project.mediaLibrary.items);
  const ids = useMemo(() => new Set(items.map((i) => i.id)), [items]);
  // A count, not the selection array: selecting a timeline clip leaves it unchanged, so the
  // bar and the panel that owns this hook stay out of that render.
  return useUIStore((s) => {
    let count = 0;
    for (const item of s.selectedItems) if (ids.has(item.id)) count++;
    return count;
  });
};
