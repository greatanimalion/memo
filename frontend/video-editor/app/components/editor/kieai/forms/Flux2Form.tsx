// @ts-nocheck
import { useId } from "react";
import { Button, Input, Select } from "antd";
const Textarea = Input.TextArea;

import type { Flux2Input } from "../../../../services/kieai/image-generation";
import { ASPECT_RATIO_OPTIONS } from "./shared";
import { useT } from "@openreel/i18n/react";

interface Props {
  value: Flux2Input;
  onChange: (v: Flux2Input) => void;
  onSubmit: () => void;
  isLoading: boolean;
}

export function Flux2Form({ value, onChange, onSubmit, isLoading }: Props) {
  const t = useT();
  const id = useId();
  return (
    <fieldset disabled={isLoading} className="min-w-0 space-y-4 border-0 p-0">
      <div className="space-y-1.5">
        <label
          htmlFor={`${id}-prompt`}
          className="text-[12px] font-medium text-(--text-primary)-2"
        >
          {t("Prompt")}
        </label>
        <Textarea
          id={`${id}-prompt`}
          value={value.prompt}
          onChange={(event) =>
            onChange({ ...value, prompt: event.target.value })
          }
          required
          disabled={isLoading}
          placeholder={t("Describe the image you want to generate...")}
          maxLength={2000}
          rows={4}
          className="resize-y border-border bg-bg-2 text-[12px] leading-5 text-(--text-primary) placeholder:text-(--text-primary)-3"
        />
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="min-w-0 space-y-1.5">
          <label
            htmlFor={`${id}-aspect-ratio`}
            className="text-[12px] font-medium text-(--text-primary)-2"
          >
            {t("Aspect Ratio")}
          </label>
          <Select
  value={value.aspect_ratio}
  onChange={(aspect_ratio) =>
              onChange({
                ...value,
                aspect_ratio: aspect_ratio as Flux2Input["aspect_ratio"],
              })
            }
  disabled={isLoading}
  id={`${id}-aspect-ratio`}
  className="h-8 min-w-0 border-border bg-bg-2 text-[12px]"
  options={[
    ...([...ASPECT_RATIO_OPTIONS].map((option) => (
                ({ value: option.value, label: t(option.label) })
              )))
  ]}
/>
        </div>

        <div className="min-w-0 space-y-1.5">
          <label
            htmlFor={`${id}-resolution`}
            className="text-[12px] font-medium text-(--text-primary)-2"
          >
            {t("Resolution")}
          </label>
          <Select
  value={value.resolution}
  onChange={(resolution) =>
              onChange({
                ...value,
                resolution: resolution as Flux2Input["resolution"],
              })
            }
  disabled={isLoading}
  id={`${id}-resolution`}
  className="h-8 min-w-0 border-border bg-bg-2 text-[12px]"
  options={[
    ...([
                { value: "1K", label: "1K" },
                { value: "2K", label: "2K" },
              ].map((option) => (
                ({ value: option.value, label: t(option.label) })
              )))
  ]}
/>
        </div>
      </div>

      <Button type="primary"
        onClick={onSubmit}
        htmlType="button"
        aria-label={
          (isLoading ? "Generating..." : "Generate with Flux 2").trim() ||
          undefined
        }
        disabled={isLoading || !value.prompt.trim()}
        className="h-8 w-full bg-accent text-[12px] text-accent-fg hover:bg-accent/90"
      >
        <span className="truncate">
          {isLoading ? t("Generating...") : t("Generate with Flux 2")}
        </span>
      </Button>
    </fieldset>
  );
}
