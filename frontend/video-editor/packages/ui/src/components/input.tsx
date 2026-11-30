// @ts-nocheck
// 输入框：改用 antd Input（onChange 仍收到原生事件，保持原有调用方式可用）。
import * as React from "react";
import { Input as AntInput } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Input = React.forwardRef<HTMLInputElement, any>(({ className, type, ...props }, ref) => {
  return <AntInput ref={ref} type={type} className={cn(className)} {...props} />;
});
Input.displayName = "Input";

export { Input };
