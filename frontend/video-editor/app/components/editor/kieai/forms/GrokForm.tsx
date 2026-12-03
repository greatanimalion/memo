// @ts-nocheck
import { useId } from "react";
import { Button, Input } from "antd";
const Textarea = Input.TextArea;

import type { GrokInput } from "../../../../services/kieai/image-generation";
import { useT } from "@openreel/i18n/react";

interface Props {
  value: GrokInput;
  onChange: (v: GrokInput) => void;
  onSubmit: () => void;
  isLoading: boolean;
}

export function GrokForm({ value, onChange, onSubmit, isLoading }: Props) {
  const t = useT();
  const id = useId();
  return (
    <fieldset disabled={isLoading} className="min-w-0 space-y-4 border-0 p-0">
      <div className="min-w-0 rounded-[7px] shadow-none bg-bg-2 text-(--text-primary) p-3 border border-border">
        <span className="font-normal text-[12px] leading-5 text-(--text-primary)-2">
          {t("Grok Imagine uses the source image as a reference for style and composition. An optional prompt can guide the transformation.")}
        </span>
      </div>

      <div className="space-y-1.5">
        <label
          htmlFor={`${id}-prompt`}
          className="text-[12px] font-medium text-(--text-primary)-2"
        >
          {t("Prompt (optional)")}
        </label>
        <Textarea
          id={`${id}-prompt`}
          value={value.prompt ?? ""}
          onChange={(event) =>
            onChange({ ...value, prompt: event.target.value || undefined })
          }
          disabled={isLoading}
          placeholder={t("Optional: describe what you want to change or emphasize...")}
          maxLength={1000}
          rows={3}
          className="resize-y border-border bg-bg-2 text-[12px] leading-5 text-(--text-primary) placeholder:text-(--text-primary)-3"
        />
      </div>

      <Button type="primary"
        onClick={onSubmit}
        htmlType="button"
        aria-label={
          (isLoading ? "Generating..." : "Generate with Grok Imagine").trim() ||
          undefined
        }
        disabled={isLoading}
        className="h-8 w-full bg-accent text-[12px] text-accent-fg hover:bg-accent/90"
      >
        <span className="truncate">
          {isLoading ? t("Generating...") : t("Generate with Grok Imagine")}
        </span>
      </Button>
    </fieldset>
  );
}
