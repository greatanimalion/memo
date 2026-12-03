// @ts-nocheck
import { useId } from "react";
import { Button, Input, Select } from "antd";
const Textarea = Input.TextArea;

import type { ZImageInput } from "../../../../services/kieai/image-generation";
import { ASPECT_RATIO_OPTIONS_BASIC } from "./shared";
import { useT } from "@openreel/i18n/react";

interface Props {
  value: ZImageInput;
  onChange: (v: ZImageInput) => void;
  onSubmit: () => void;
  isLoading: boolean;
}

export function ZImageForm({ value, onChange, onSubmit, isLoading }: Props) {
  const t = useT();
  const id = useId();
  return (
    <fieldset disabled={isLoading} className="min-w-0 space-y-4 border-0 p-0">
      <div className="min-w-0 rounded-[7px] shadow-none bg-bg-2 text-(--text-primary) p-3 border border-border">
        <span className="font-normal text-[12px] leading-5 text-(--text-primary)-2">
          {t("Z-Image generates from text. Describe any details from the source that you want to keep.")}
        </span>
      </div>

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
          maxLength={1000}
          rows={4}
          className="resize-y border-border bg-bg-2 text-[12px] leading-5 text-(--text-primary) placeholder:text-(--text-primary)-3"
        />
      </div>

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
              aspect_ratio: aspect_ratio as ZImageInput["aspect_ratio"],
            })
          }
  disabled={isLoading}
  id={`${id}-aspect-ratio`}
  className="h-8 min-w-0 border-border bg-bg-2 text-[12px]"
  options={[
    ...([...ASPECT_RATIO_OPTIONS_BASIC].map((option) => (
              ({ value: option.value, label: t(option.label) })
            )))
  ]}
/>
      </div>

      <Button type="primary"
        onClick={onSubmit}
        htmlType="button"
        aria-label={
          (isLoading ? "Generating..." : "Generate with Z-Image").trim() ||
          undefined
        }
        disabled={isLoading || !value.prompt.trim()}
        className="h-8 w-full bg-accent text-[12px] text-accent-fg hover:bg-accent/90"
      >
        <span className="truncate">
          {isLoading ? t("Generating...") : t("Generate with Z-Image")}
        </span>
      </Button>
    </fieldset>
  );
}
