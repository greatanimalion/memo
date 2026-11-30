// @ts-nocheck
// 卡片：改用 antd Card，但把外层壳透明化，业务传入的 className 全部落到 body 上，
// 避免 antd 默认 24px 内边距/边框破坏编辑器里 367 处紧凑卡片布局。
import * as React from "react";
import { Card as AntCard } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const Card = React.forwardRef<HTMLDivElement, any>(({ className, children, ...props }, ref) => (
  <AntCard
    ref={ref}
    variant="borderless"
    className="!rounded-none !border-0 !bg-transparent !shadow-none"
    classNames={{ body: cn("p-0", className) }}
    {...props}
  >
    {children}
  </AntCard>
));
Card.displayName = "Card";

export { Card };
