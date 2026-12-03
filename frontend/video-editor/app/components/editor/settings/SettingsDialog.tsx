// @ts-nocheck
import { Suspense, lazy, useRef } from "react";
import { Settings, Key, Plug, Bot, FolderInput, HardDrive } from "@video-app/icons/lucide-compat";
import { useSettingsStore, type SettingsTab } from "../../../stores/settings-store";
import { GeneralPanel } from "./GeneralPanel";
import { ApiKeysPanel } from "./ApiKeysPanel";
import { McpPanel } from "./McpPanel";
import { AISettingsPanel } from "./AISettingsPanel";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";
import { Modal, Tabs } from "antd";

// Desktop only and rarely opened: its own chunk, off the editor bundle.
const WatchFoldersPanel = lazy(() => import("./WatchFoldersPanel"));
const RenderCachePanel = lazy(() => import("./RenderCachePanel"));

export function SettingsDialog() {
  const t = useT();
  const open = useSettingsStore(state => state.settingsOpen);
  const selected = useSettingsStore(state => state.settingsTab);
  const close = useSettingsStore(state => state.closeSettings);
  const openSettings = useSettingsStore(state => state.openSettings);
  const opener = useRef<HTMLElement | null>(null);
  const tabs: Array<{ id: SettingsTab; label: string; icon: typeof Settings }> = [
    { id: "general", label: "General", icon: Settings },
    { id: "ai-editor", label: "AI Editor", icon: Bot },
    { id: "api-keys", label: "API Keys", icon: Key },
    ...(typeof window !== "undefined" && window.openreel?.platform === "desktop" ? [{ id: "mcp" as const, label: "MCP", icon: Plug }] : []),
    { id: "render-cache" as const, label: "Render cache", icon: HardDrive },
    ...(typeof window !== "undefined" && window.openreel?.watchFolders ? [{ id: "watch-folders" as const, label: "Watch folders", icon: FolderInput }] : []),
  ];
  const value = tabs.some(tab => tab.id === selected) ? selected : "general";
  return <Modal
  open={open}
  onCancel={() => (next => { if (!next) close(); })(false)}
  footer={null}
  title={null}
  width={720}
  destroyOnHidden
  className="flex h-[min(760px,calc(100dvh-32px))] w-[calc(100vw-24px)] max-w-[720px] flex-col gap-0 overflow-hidden rounded-xl border-border bg-bg-1 p-0"
>
      <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "shrink-0 border-b border-border px-5 py-4 pr-12 text-left")}>
        <h3 className={cn("m-0 text-lg font-semibold", "flex items-center gap-2 text-sm")}><Settings size={18} className="text-primary" aria-hidden />{t("Settings")}</h3>
        <p className={cn("m-0 text-sm text-(--text-secondary)", "text-xs leading-5 text-(--text-secondary)")}>{t("Configure preferences and manage API keys for external services.")}</p>
      </div>
      <Tabs
  activeKey={value}
  onChange={(key) => (next => openSettings(next as SettingsTab))(key)}
  className="flex min-h-0 flex-1 flex-col"
  items={[
    
  ]}
/>
    </Modal>;
}
