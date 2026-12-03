// @ts-nocheck
import { Suspense, lazy } from "react";
import { Settings, Key, Bot, HardDrive } from "@video-app/icons/lucide-compat";
import { useSettingsStore, type SettingsTab } from "../../../stores/settings-store";
import { GeneralPanel } from "./GeneralPanel";
import { ApiKeysPanel } from "./ApiKeysPanel";
import { AISettingsPanel } from "./AISettingsPanel";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";
import { Modal, Tabs } from "antd";

// 独立 chunk，避免设置面板拖慢编辑器主包。
const RenderCachePanel = lazy(() => import("./RenderCachePanel"));

const PANELS: Record<SettingsTab, React.ReactNode> = {
  general: <GeneralPanel />,
  "ai-editor": <AISettingsPanel />,
  "api-keys": <ApiKeysPanel />,
  "render-cache": (
    <Suspense fallback={null}>
      <RenderCachePanel />
    </Suspense>
  ),
};

export function SettingsDialog() {
  const t = useT();
  const open = useSettingsStore(state => state.settingsOpen);
  const selected = useSettingsStore(state => state.settingsTab);
  const close = useSettingsStore(state => state.closeSettings);
  const openSettings = useSettingsStore(state => state.openSettings);
  const tabs: Array<{ id: SettingsTab; label: string; icon: typeof Settings }> = [
    { id: "general", label: "General", icon: Settings },
    { id: "ai-editor", label: "AI Editor", icon: Bot },
    { id: "api-keys", label: "API Keys", icon: Key },
    { id: "render-cache", label: "Render cache", icon: HardDrive },
  ];
  const value = tabs.some(tab => tab.id === selected) ? selected : "general";
  return <Modal
  open={open}
  onCancel={() => (next => { if (!next) close(); })(false)}
  footer={null}
  title={null}
  width={720}
  destroyOnHidden
  className="flex h-[min(760px,calc(100dvh-32px))] w-[calc(100vw-24px)] max-w-180 flex-col gap-0 overflow-hidden rounded-xl border-border bg-bg-1 p-0"
>
      <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "shrink-0 border-b border-border px-5 py-4 pr-12 text-left")}>
        <h3 className={cn("m-0 text-lg font-semibold", "flex items-center gap-2 text-sm")}><Settings size={18} className="text-primary" aria-hidden />{t("Settings")}</h3>
        <p className={cn("m-0 text-sm text-(--text-secondary)", "text-xs leading-5 text-(--text-secondary)")}>{t("Configure preferences and manage API keys for external services.")}</p>
      </div>
      <Tabs
  activeKey={value}
  onChange={(key) => (next => openSettings(next as SettingsTab))(key)}
  className="flex min-h-0 flex-1 flex-col"
  items={tabs.map(({ id, label, icon: Icon }) => ({
    key: id,
    label: <span className="inline-flex items-center gap-2"><Icon size={16} aria-hidden />{t(label)}</span>,
    children: PANELS[id],
  }))}
/>
    </Modal>;
}
