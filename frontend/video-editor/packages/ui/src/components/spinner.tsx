// @ts-nocheck
// 加载指示器：改用 antd Spin。
import * as React from "react";
import { Spin } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Spinner = React.forwardRef<HTMLDivElement, any>(({ className, size, ...props }, ref) => (
  <Spin ref={ref as any} size={size === "lg" ? "large" : "small"} className={cn(className)} {...props} />
));
Spinner.displayName = "Spinner";

export { Spinner };
