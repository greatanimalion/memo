// @ts-nocheck
// 进度条：改用 antd Progress。
import * as React from "react";
import { Progress as AntProgress } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Progress = React.forwardRef<HTMLDivElement, any>(({ className, value = 0, max = 100, ...props }, ref) => (
  <AntProgress
    ref={ref as any}
    percent={max === 100 ? Number(value) : (Number(value) / Number(max)) * 100}
    showInfo={false}
    strokeWidth={6}
    className={cn(className)}
    {...props}
  />
));
Progress.displayName = "Progress";

export { Progress };
