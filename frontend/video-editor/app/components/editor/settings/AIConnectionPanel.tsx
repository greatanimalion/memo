// @ts-nocheck
import { AI_PROVIDER_DEFAULTS, useAIConnectionStore, type AIProvider } from "../../../stores/ai-connection-store";
import { Button, Input, Select } from "antd";

import { useT } from "@openreel/i18n/react";

const inputClass = "mt-1.5 h-auto w-full rounded-md border border-border bg-bg-2 px-3 py-2 text-sm text-(--text-primary) focus:outline-none focus:ring-1 focus:ring-accent disabled:opacity-50";
export function AIConnectionPanel({ disabled = false }: { disabled?: boolean }) {
  const t = useT();
  const connection = useAIConnectionStore();
  return (
    <div className="space-y-4 text-xs">
      <div className="grid gap-4 sm:grid-cols-2">
        <label className="block text-(--text-primary)-2">{t("Provider")}
          <Select
  disabled={disabled}
  value={connection.provider}
  onChange={(value) => { const provider = value as AIProvider; connection.configure({ provider, ...AI_PROVIDER_DEFAULTS[provider], apiKey: "" }); }}
  aria-label={t("AI provider")}
  className={inputClass}
  options={[
    ({ value: "openai", label: t("OpenAI") }),
    ({ value: "anthropic", label: t("Anthropic") }),
    ({ value: "compatible", label: t("OpenAI compatible / local") })
  ]}
/>
        </label>
        <label className="block text-(--text-primary)-2">{t("Model ID")}<Input aria-label={t("AI model ID")} className={inputClass} disabled={disabled} value={connection.model} onChange={(e) => connection.configure({ model: e.target.value })} spellCheck={false} /></label>
      </div>
        <label className="block text-(--text-primary)-2">{t("Base URL")}<Input aria-label={t("AI base URL")} className={inputClass} disabled={disabled} value={connection.baseUrl} onChange={(e) => connection.configure({ baseUrl: e.target.value })} spellCheck={false} /></label>
        <label className="block text-(--text-primary)-2">{t("Session API key")}<Input aria-label={t("Session API key")} type="password" autoComplete="off" className={inputClass} disabled={disabled} value={connection.apiKey} onChange={(e) => connection.configure({ apiKey: e.target.value })} /></label>
        {connection.apiKey && <Button type="link" size="small" htmlType="button" disabled={disabled} className="h-auto p-0 text-[length:inherit] text-accent underline" onClick={connection.forgetKey}>{t("Forget key")}</Button>}
        <p className="text-[11px] leading-relaxed text-(--text-primary)-muted">{t("Your key stays in this tab and clears on reload. Edit requests and requested preview frames go directly to your provider. Local endpoints can work without a key.")}</p>
    </div>
  );
}
