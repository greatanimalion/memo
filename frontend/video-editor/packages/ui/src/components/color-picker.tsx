// @ts-nocheck
// 颜色选择器：改用 antd ColorPicker。
import * as React from "react";
import { ColorPicker as AntColorPicker } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const ColorPicker = React.forwardRef<HTMLButtonElement, any>(
  (
    {
      value,
      onChange,
      label,
      showAlpha = false,
      showValue = true,
      allowTransparent = false,
      disabled = false,
      className,
    },
    ref,
  ) => (
    <AntColorPicker
      ref={ref as any}
      value={value && value !== "transparent" ? value : undefined}
      disabled={disabled}
      allowClear={allowTransparent}
      disabledAlpha={!showAlpha}
      showText={showValue}
      onChange={(color: any, css: string) => {
        if (!color) {
          onChange?.("transparent");
          return;
        }
        onChange?.(showAlpha ? css || color.toHexString() : color.toHexString());
      }}
      aria-label={label}
      className={cn(className)}
    />
  ),
);
ColorPicker.displayName = "ColorPicker";

export { ColorPicker };
