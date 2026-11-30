// @ts-nocheck
// 单选组：改用 antd Radio.Group / Radio。
import * as React from "react";
import { Radio } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const RadioGroup = React.forwardRef<HTMLDivElement, any>(
  ({ className, value, defaultValue, onValueChange, onChange, children, ...props }, ref) => (
    <Radio.Group
      ref={ref as any}
      value={value}
      defaultValue={defaultValue}
      onChange={(event) => {
        onChange?.(event);
        onValueChange?.(event.target.value);
      }}
      className={cn(className)}
      {...props}
    >
      {children}
    </Radio.Group>
  ),
);
RadioGroup.displayName = "RadioGroup";

const RadioGroupItem = React.forwardRef<HTMLInputElement, any>(
  ({ className, value, disabled, children, ...props }, ref) => (
    <Radio ref={ref as any} value={value} disabled={disabled} className={cn(className)} {...props}>
      {children}
    </Radio>
  ),
);
RadioGroupItem.displayName = "RadioGroupItem";

export { RadioGroup, RadioGroupItem };
