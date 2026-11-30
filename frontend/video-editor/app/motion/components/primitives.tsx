// @ts-nocheck
import type { JSX } from "react";
import { ColorPicker } from "antd";

export function ColorSelector({
  value,
  onChange,
  disabled = false,
  label = "Select color",
  allowTransparent = false,
  fallback = "#000000",
  showValue = true,
  showAlpha = false,
}: {
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  label?: string;
  allowTransparent?: boolean;
  fallback?: string;
  showValue?: boolean;
  showAlpha?: boolean;
}): JSX.Element {
  return (
    <div title={label} className={showValue ? "min-w-[8rem]" : "w-11"}>
      <ColorPicker value={value.trim() || fallback === "transparent" ? undefined : value.trim() || fallback} onChange={(color, css) => onChange((color ? color.toHexString() : "transparent"))} aria-label={label} disabled={disabled} allowClear={allowTransparent} className={
          showValue
            ? "w-full"
            : "w-11 justify-center px-0 [&>span:last-child]:sr-only"
        } />
    </div>
  );
}
