import { Input, Button, Popover } from "antd";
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

function ProjectMenuItem({ icon, title, description, disabled, onClick }: {
  icon: React.ReactNode;
  title: React.ReactNode;
  description?: React.ReactNode;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      role="menuitem"
      disabled={disabled}
      onClick={onClick}
      className="flex w-full cursor-pointer items-start gap-2.5 rounded-[7px] px-2.5 py-2 text-left transition-colors hover:bg-bg-3 focus-visible:bg-bg-3 active:bg-bg-3 focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50"
    >
      <span className="mt-0.5 shrink-0 text-(--text-secondary)">{icon}</span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate text-[13px] font-medium leading-[1.35] text-(--text-primary)">{title}</span>
        {description && <span className="truncate text-[11.5px] leading-4 text-(--text-secondary)">{description}</span>}
      </span>
    </button>
  );
}

export const ProjectSwitcher: React.FC<{ trigger?: React.ReactNode; menuContent?: React.ReactNode }> = ({ trigger, menuContent }) => {
  const t = useT();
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
        content={<div aria-label={t("Project menu")} className="w-[300px] max-h-[min(70vh,480px)] overflow-y-auto text-(--text-primary)">
          <div className="border-b border-border p-3">
            <div className="mb-2 text-[11px] font-semibold uppercase tracking-[0.06em] text-(--text-secondary)">
              {t("Current Project")}
            </div>
            {isEditing ? (
              <div className="flex items-center gap-1.5">
                <Input
                  ref={inputRef as any}
                  size="small"
                  value={editName}
                  onBlur={handleSaveName}
                  onKeyDown={handleKeyDown}
                  aria-label={t("Project name")}
                  onChange={(event) => setEditName(event.currentTarget.value)}
                  className="min-w-0 flex-1"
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
              <div className="flex items-center gap-2">
                <FileVideo size={15} aria-hidden className="shrink-0 text-primary" />
                <span className="min-w-0 flex-1 truncate text-[13px] font-medium">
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
          <div role="menu" className="flex flex-col gap-0.5 p-1">
            <ProjectMenuItem
              icon={<FolderOpen size={15} aria-hidden />}
              title={t("Project backups")}
              description={t("Download or open a project with media")}
              onClick={() => { setIsOpen(false); setFilesOpen(true); }}
            />
            <ProjectMenuItem
              icon={<Plus size={15} aria-hidden />}
              title={t("New Project")}
              description={t("Start fresh with a new canvas")}
              disabled={isLoading}
              onClick={() => { void handleNewProject(); }}
            />
            {otherProjects.length > 0 && (
              <>
                <div className="px-2.5 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-[0.06em] text-(--text-secondary)">
                  {t("Recent Projects")}
                </div>
                {otherProjects.map((save) => (
                  <ProjectMenuItem
                    key={save.id}
                    icon={<FolderOpen size={15} aria-hidden />}
                    title={save.projectName}
                    description={formatTimeAgo(save.timestamp)}
                    disabled={isLoading}
                    onClick={() => { void handleSwitchProject(save.id); }}
                  />
                ))}
              </>
            )}
          </div>
          {menuContent && (
            <div className="border-t border-border p-1.5">{menuContent}</div>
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
