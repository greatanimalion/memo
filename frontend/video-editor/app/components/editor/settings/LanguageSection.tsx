
import { LANGUAGE_NAMES, LOCALES, type LanguagePreference } from "@openreel/i18n";
import { useLanguage, useT } from "@openreel/i18n/react";
import { Select } from "antd";

const CHOICES: ReadonlyArray<{ value: LanguagePreference; label: string }> = [
  { value: "system", label: "Follow system" },
  ...LOCALES.map(value => ({ value, label: LANGUAGE_NAMES[value] })),
];

export function EditorLanguageSelect() {
  const t = useT();
  const { preference, setPreference } = useLanguage();
  return (
    <Select
  value={preference}
  onChange={(value) => setPreference(value as LanguagePreference)}
  aria-label={t("Language")}
  className="h-8 w-full rounded-md bg-bg-2 px-2 text-xs sm:w-[180px]"
  options={[
    ...(CHOICES.map((choice) => (
          ({ value: choice.value, label: (choice.value === "system" ? t(choice.label) : choice.label) })
        )))
  ]}
/>
  );
}

export function LanguageSection() {
  const t = useT();

  return (
    <section className="space-y-3" aria-labelledby="language-settings-heading">
      <div>
        <h3 id="language-settings-heading" className="text-sm font-medium">
          {t("Language")}
        </h3>
        <p className="mt-1 text-xs leading-5 text-(--text-secondary)">
          {t("Choose the language for the editor.")}
        </p>
      </div>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <span className="text-xs text-(--text-secondary)">{t("Editor language")}</span>
        <EditorLanguageSelect />
      </div>
    </section>
  );
}
