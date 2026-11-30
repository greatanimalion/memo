// @ts-nocheck
// 徽标：改用 antd Tag。
import * as React from "react";
import { Tag } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const VARIANT_COLOR: Record<string, string> = {
  default: "processing",
  secondary: "default",
  destructive: "error",
  outline: "default",
  ghost: "default",
};

const Badge = React.forwardRef<HTMLSpanElement, any>(
  ({ className, variant = "default", asChild = false, children, ...props }, ref) => {
    if (asChild && React.isValidElement(children)) {
      const child = children as React.ReactElement;
      return React.cloneElement(child, {
        ref,
        className: cn(child.props?.className, className),
      } as any);
    }
    return (
      <Tag
        ref={ref as any}
        bordered={variant === "outline" || variant === "secondary"}
        color={VARIANT_COLOR[variant] ?? "processing"}
        className={cn("m-0 rounded-full", className)}
        {...props}
      >
        {children}
      </Tag>
    );
  },
);
Badge.displayName = "Badge";

export { Badge };
