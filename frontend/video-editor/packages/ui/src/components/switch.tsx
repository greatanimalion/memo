// @ts-nocheck
// 开关：改用 antd Switch。
import * as React from "react";
import { Switch as AntSwitch } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Switch = React.forwardRef<HTMLButtonElement, any>(
  ({ className, checked, defaultChecked, onCheckedChange, onChange, size, ...props }, ref) => (
    <AntSwitch
      ref={ref as any}
      checked={checked}
      defaultChecked={defaultChecked}
      size={size === "sm" ? "small" : undefined}
      onChange={(value) => {
        onChange?.(value);
        onCheckedChange?.(value);
      }}
      className={cn(className)}
      {...props}
    />
  ),
);
Switch.displayName = "Switch";

export { Switch };
