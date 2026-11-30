// @ts-nocheck
// 文本标签：改用 antd Typography.Text（antd 无原生 label 组件）。
import * as React from "react";
import { Typography } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Label = React.forwardRef<HTMLElement, any>(({ className, children, ...props }, ref) => (
  <Typography.Text ref={ref as any} className={cn("inline-block", className)} {...props}>
    {children}
  </Typography.Text>
));
Label.displayName = "Label";

export { Label };
