// @ts-nocheck
// 多行输入：改用 antd Input.TextArea。
import * as React from "react";
import { Input } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Textarea = React.forwardRef<HTMLTextAreaElement, any>(({ className, rows = 3, ...props }, ref) => (
  <Input.TextArea ref={ref} rows={rows} className={cn(className)} {...props} />
));
Textarea.displayName = "Textarea";

export { Textarea };
