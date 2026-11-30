// @ts-nocheck
// 按钮：改用 antd Button，保留原 shadcn 风格 variant/size 的调用方式。
import * as React from "react";
import { Button as AntButton } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const VARIANT_TYPE: Record<string, "primary" | "default" | "dashed" | "link" | "text"> = {
  default: "primary",
  destructive: "primary",
  outline: "default",
  secondary: "default",
  ghost: "text",
  link: "link",
};

const SIZE_MAP: Record<string, "small" | "middle" | "large"> = {
  default: "middle",
  sm: "small",
  lg: "large",
  icon: "middle",
  "icon-sm": "small",
  "icon-xs": "small",
};

/** 保留导出：少数位置会把按钮样式拼到非 Button 元素上 */
export function buttonVariants({ variant = "default", size = "default", className }: any = {}) {
  return cn(
    "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium",
    variant === "outline" && "border border-input bg-background",
    size === "sm" && "px-3",
    className,
  );
}

const Button = React.forwardRef<HTMLButtonElement, any>(
  (
    {
      className,
      variant = "default",
      size = "default",
      asChild = false,
      type,
      htmlType,
      danger,
      children,
      ...props
    },
    ref,
  ) => {
    // asChild：把样式与事件直接合并到子元素上，antd 没有 Slot 的等价物
    if (asChild && React.isValidElement(children)) {
      const child = children as React.ReactElement;
      return React.cloneElement(child, {
        ref,
        className: cn(child.props?.className, className),
        ...props,
      } as any);
    }

    return (
      <AntButton
        ref={ref}
        type={VARIANT_TYPE[variant] ?? "primary"}
        danger={danger ?? variant === "destructive"}
        size={SIZE_MAP[size] ?? "middle"}
        htmlType={htmlType ?? type ?? "button"}
        className={cn(buttonVariants({ variant, size }), className)}
        {...props}
      >
        {children}
      </AntButton>
    );
  },
);
Button.displayName = "Button";

export { Button };
