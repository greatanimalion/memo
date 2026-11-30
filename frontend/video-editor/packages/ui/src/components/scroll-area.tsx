// @ts-nocheck
// 滚动容器：antd 没有对应组件，使用原生滚动容器（样式仍由调用方 Tailwind 类控制）。
import * as React from "react";
import { cn } from "@openreel/ui/lib/utils";

const ScrollArea = React.forwardRef<HTMLDivElement, any>(
  ({ className, children, viewportClassName, ...props }, ref) => (
    <div ref={ref} className={cn("relative overflow-auto", className)} {...props}>
      <div className={cn("h-full w-full", viewportClassName)}>{children}</div>
    </div>
  ),
);
ScrollArea.displayName = "ScrollArea";

// 保留导出：antd 滚动容器自带滚动条，无需额外的 ScrollBar
const ScrollBar = (_props: any) => null;

export { ScrollArea, ScrollBar };
