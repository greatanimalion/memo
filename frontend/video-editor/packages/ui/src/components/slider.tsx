// @ts-nocheck
// 滑块：改用 antd Slider（原组件始终以数组形式回调，这里保持该约定）。
import * as React from "react";
import { Slider as AntSlider } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Slider = React.forwardRef<HTMLDivElement, any>(
  ({ className, value, defaultValue, onValueChange, onValueCommit, range, ...props }, ref) => {
    const isArray = Array.isArray(value);
    const isRange = range ?? (isArray && value.length > 1);
    return (
      <AntSlider
        ref={ref as any}
        range={isRange}
        value={isArray && !isRange ? value[0] : value}
        defaultValue={
          Array.isArray(defaultValue) && !isRange ? defaultValue[0] : defaultValue
        }
        onChange={(next: number | number[]) => onValueChange?.(Array.isArray(next) ? next : [next])}
        onChangeComplete={(next: number | number[]) =>
          onValueCommit?.(Array.isArray(next) ? next : [next])
        }
        className={cn(className)}
        {...props}
      />
    );
  },
);
Slider.displayName = "Slider";

export { Slider };
