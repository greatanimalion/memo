import { Input, Button, Menu, Popover, theme } from "antd";


import React, {
  lazy,
  Suspense,
  useState,
  useEffect,
  useCallback,
  useRef,
} from "react";
import { createPortal } from "react-dom";
import {
  Plus,
  FolderOpen,
  Check,
  Pencil,
  FileVideo,
} from "@video-app/icons/lucide-compat";






import { useProjectStore } from "../../stores/project-store";
import {
  autoSaveManager,
  type AutoSaveMetadata,
} from "../../services/auto-save";
import { ErrorBoundary } from "../ErrorBoundary";
import { toast } from "../../stores/notification-store";
import { saveCurrentProjectForReplacement } from "../../services/project-replacement";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
const ProjectPackageDialog = lazy(() => import("./ProjectPackageDialog").then((module) => ({ default: module.ProjectPackageDialog })));

function formatTimeAgo(timestamp: number): string {
  const seconds = Math.floor((Date.now() - timestamp) / 1000);
  if (seconds < 60) return translateNow("just now");
  if (seconds < 3600) {
    const mins = Math.floor(seconds / 60);
    return translateNow("{minutes}m ago", { minutes: mins });
  }
  if (seconds < 86400) {
    const hours = Math.floor(seconds / 3600);
    return translateNow("{hours}h ago", { hours });
  }
  const days = Math.floor(seconds / 86400);
  return translateNow("{days}d ago", { days });
}

export const ProjectSwitcher: React.FC<{ trigger?: React.ReactNode; menuContent?: React.ReactNode }> = ({ trigger, menuContent }) => {
  const t = useT();
  const { token } = theme.useToken();
  const { project, createNewProject, recoverFromAutoSave, renameProject } = useProjectStore();
  const [isOpen, setIsOpen] = useState(false);
  const [savedProjects, setSavedProjects] = useState<AutoSaveMetadata[]>([]);
  const [isEditing, setIsEditing] = useState(false);
  const [editName, setEditName] = useState(project.name);
  const [isLoading, setIsLoading] = useState(false);
  const [filesOpen, setFilesOpen] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const replacing = useRef(false);

  useEffect(() => {
    const loadSavedProjects = async () => {
      try {
        await autoSaveManager.initialize();
        const saves = await autoSaveManager.checkForRecovery();
        const uniqueProjects = saves.reduce((acc, save) => {
          const existing = acc.find((s) => s.projectId === save.projectId);
          if (!existing || save.timestamp > existing.timestamp) {
            return [...acc.filter((s) => s.projectId !== save.projectId), save];
          }
          return acc;
        }, [] as AutoSaveMetadata[]);
        setSavedProjects(uniqueProjects.sort((a, b) => b.timestamp - a.timestamp));
      } catch (err) {
        console.warn("[ProjectSwitcher] Failed to load saved projects:", err);
      }
    };

    if (isOpen) {
      loadSavedProjects();
    }
  }, [isOpen]);

  useEffect(() => {
    if (isEditing && inputRef.current) {
      inputRef.current.focus();
      inputRef.current.select();
    }
  }, [isEditing]);

  useEffect(() => {
    setEditName(project.name);
  }, [project.name]);

  const handleSaveName = useCallback(async () => {
    const trimmedName = editName.trim();
    if (trimmedName && trimmedName !== project.name) {
      await renameProject(trimmedName);
    }
    setIsEditing(false);
  }, [editName, project.name, renameProject]);

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === "Enter") {
        handleSaveName();
      } else if (e.key === "Escape") {
        setEditName(project.name);
        setIsEditing(false);
      }
    },
    [handleSaveName, project.name]
  );

  const handleNewProject = useCallback(async () => {
    if (replacing.current) return;
    replacing.current = true; setIsLoading(true);
    try {
      const current = useProjectStore.getState();
      await saveCurrentProjectForReplacement(current.project.id);
      createNewProject();
      setIsOpen(false);
    } catch { toast.error(translateNow("Project could not be saved"), translateNow("Your current project is still open. Try saving it again.")); }
    finally { replacing.current = false; setIsLoading(false); }
  }, [createNewProject]);

  const handleSwitchProject = useCallback(
    async (saveId: string) => {
      if (replacing.current) return;
      replacing.current = true;
      setIsLoading(true);
      try {
        const current = useProjectStore.getState();
        await saveCurrentProjectForReplacement(current.project.id);
        if (await recoverFromAutoSave(saveId)) setIsOpen(false);
        else toast.error(translateNow("Could not open this project"), translateNow("Your current project is still available."));
      } catch (err) {
        console.error("[ProjectSwitcher] Failed to switch project:", err);
        toast.error(translateNow("Could not switch projects"), translateNow("Your current project is still open. Try saving it again."));
      } finally {
        replacing.current = false;
        setIsLoading(false);
      }
    },
    [recoverFromAutoSave]
  );

  const otherProjects = savedProjects.filter((s) => s.projectId !== project.id);

  // 两行式菜单项：主标题 + 次要说明，高度交给内容撑开。
  const twoLineLabel = (title: string, description?: string) => (
    <div style={{ display: "flex", flexDirection: "column", gap: 2, paddingBlock: 2, minWidth: 0 }}>
      <span style={{ fontSize: 13, fontWeight: 500 }}>{title}</span>
      {description && (
        <span style={{ fontSize: 11.5, lineHeight: "16px", color: token.colorTextTertiary }}>{description}</span>
      )}
    </div>
  );
  const rowStyle: React.CSSProperties = { height: "auto", paddingBlock: 8, marginInline: 4, borderRadius: 7 };

  const menuItems: any[] = [
    {
      key: "backups",
      icon: <FolderOpen size={15} aria-hidden />,
      style: rowStyle,
      label: twoLineLabel(t("Project backups"), t("Download or open a project with media")),
      onClick: () => {
        setIsOpen(false);
        setFilesOpen(true);
      },
    },
    {
      key: "new",
      icon: <Plus size={15} aria-hidden />,
      disabled: isLoading,
      style: rowStyle,
      label: twoLineLabel(t("New Project"), t("Start fresh with a new canvas")),
      onClick: () => { void handleNewProject(); },
    },
    ...(otherProjects.length > 0 ? [{
      type: "group" as const,
      key: "recent",
      label: t("Recent Projects"),
      children: otherProjects.map((save) => ({
        key: save.id,
        icon: <FolderOpen size={15} aria-hidden />,
        disabled: isLoading,
        style: rowStyle,
        label: twoLineLabel(save.projectName, formatTimeAgo(save.timestamp)),
        onClick: () => { void handleSwitchProject(save.id); },
      })),
    }] : []),
  ];

  return (
    <div className="relative min-w-0 max-w-full">
      <Popover
        open={isOpen}
        onOpenChange={(open) => {
          setIsOpen(open);
          if (!open) setIsEditing(false);
        }}
        trigger="click"
        arrow={false}
        placement="bottomLeft"
        content={<div aria-label={t("Project menu")} style={{ width: 300, maxHeight: "min(70vh, 480px)", overflowY: "auto", color: token.colorText }}>
          <div style={{ padding: 12, borderBottom: `1px solid ${token.colorBorderSecondary}` }}>
            <div style={{ marginBottom: 8, fontSize: 11, fontWeight: 600, letterSpacing: "0.06em", textTransform: "uppercase", color: token.colorTextTertiary }}>
              {t("Current Project")}
            </div>
            {isEditing ? (
              <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                <Input
                  ref={inputRef as any}
                  size="small"
                  value={editName}
                  onBlur={handleSaveName}
                  onKeyDown={handleKeyDown}
                  aria-label={t("Project name")}
                  onChange={(event) => setEditName(event.currentTarget.value)}
                  style={{ flex: 1, minWidth: 0 }}
                />
                <Button
                  type="primary"
                  size="small"
                  onClick={handleSaveName}
                  aria-label={t("Save project name")}
                  title={t("Save project name")}
                  icon={<Check size={13} aria-hidden />}
                />
              </div>
            ) : (
              <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                <FileVideo size={15} aria-hidden style={{ flexShrink: 0, color: token.colorPrimary }} />
                <span style={{ flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", fontSize: 13, fontWeight: 500 }}>
                  {project.name}
                </span>
                <Button
                  type="text"
                  size="small"
                  onClick={() => setIsEditing(true)}
                  aria-label={t("Rename project")}
                  title={t("Rename project")}
                  icon={<Pencil size={13} aria-hidden />}
                />
              </div>
            )}
          </div>
          <Menu
            mode="vertical"
            selectable={false}
            items={menuItems}
            style={{ background: "transparent", borderInlineEnd: 0, paddingBlock: 4 }}
          />
          {menuContent && (
            <div style={{ padding: 6, borderTop: `1px solid ${token.colorBorderSecondary}` }}>{menuContent}</div>
          )}
        </div>}
      >
        <span role="button" tabIndex={0}>
          <Button >项目</Button>
        </span>
      </Popover>
      {filesOpen && <ErrorBoundary fallback={createPortal(
        <div role="alert" className="fixed right-3 top-18 z-10000 max-w-sm rounded-lg border border-border bg-bg-1 p-4 text-sm text-(--text-primary) shadow-lg">
          <p>{t("Project backups couldn’t open. You can keep editing, or save your project and reload the editor to try again.")}</p>
          <Button type="primary" onClick={() => setFilesOpen(false)} htmlType="button" aria-label={t("Dismiss")} className="inline-flex min-w-0 items-center justify-center gap-1.5 rounded-[7px] font-semibold outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 h-7 px-2.5 text-[12px] bg-transparent text-(--text-secondary) hover:bg-bg-2 hover:text-(--text-primary) mt-2">
            <span className="truncate">{t("Dismiss")}</span>
          </Button>
        </div>, document.body,
      )}>
        <Suspense fallback={createPortal(<div role="status" className="fixed right-3 top-18 z-10000 rounded-lg border border-border bg-bg-1 p-4 text-sm text-(--text-primary) shadow-lg">{t("Opening project backups…")}</div>, document.body)}>
          <ProjectPackageDialog onClose={() => setFilesOpen(false)} />
        </Suspense>
      </ErrorBoundary>}
    </div>
  );
};
