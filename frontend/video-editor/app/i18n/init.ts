// @ts-nocheck
import { initLanguage, languageStore } from "@openreel/i18n";

export function initWebI18n(): void {
  initLanguage({
    forcedLocale: import.meta.env.VITE_OPENREEL_E2E === "1" ? "zh-CN" : import.meta.env.VITE_OPENREEL_E2E === "2" ? "en" : undefined,
  });
  if (import.meta.env.VITE_OPENREEL_E2E === "1") {
    (window as unknown as { __openreelI18n?: typeof languageStore }).__openreelI18n = languageStore;
  }
}
