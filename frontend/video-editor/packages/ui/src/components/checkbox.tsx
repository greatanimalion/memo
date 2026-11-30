// @ts-nocheck
// 复选框：改用 antd Checkbox。
import * as React from "react";
import { Checkbox as AntCheckbox } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Checkbox = React.forwardRef<HTMLInputElement, any>(
  ({ className, checked, defaultChecked, onCheckedChange, onChange, children, ...props }, ref) => (
    <AntCheckbox
      ref={ref as any}
      checked={checked}
      defaultChecked={defaultChecked}
      onChange={(event) => {
        onChange?.(event);
        onCheckedChange?.(event.target.checked);
      }}
      className={cn(className)}
      {...props}
    >
      {children}
    </AntCheckbox>
  ),
);
Checkbox.displayName = "Checkbox";

export { Checkbox };
