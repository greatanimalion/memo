// @ts-nocheck
// 文字提示：改用 antd Tooltip。
import * as React from "react";
import { Tooltip as AntTooltip } from "antd";
import { findByType, renderTrigger } from "@openreel/ui/lib/children";

const TooltipTrigger = ({ children }: any) => <>{children}</>;
TooltipTrigger.displayName = "TooltipTrigger";

const TooltipContent = ({ children }: any) => <>{children}</>;
TooltipContent.displayName = "TooltipContent";

const TooltipProvider = ({ children }: any) => <>{children}</>;
TooltipProvider.displayName = "TooltipProvider";

function toPlacement(side?: string, align?: string) {
  if (!side) return undefined;
  if (side === "right" || side === "left") return side;
  if (side === "top") return align === "start" ? "topLeft" : align === "end" ? "topRight" : "top";
  if (side === "bottom") return align === "start" ? "bottomLeft" : align === "end" ? "bottomRight" : "bottom";
  return undefined;
}

function Tooltip({ open, defaultOpen, onOpenChange, delayDuration, children, ...props }: any) {
  const trigger = findByType(children, TooltipTrigger);
  const content = findByType(children, TooltipContent) as any;
  const child = renderTrigger(trigger);

  return (
    <AntTooltip
      title={content?.props?.children}
      open={open}
      defaultOpen={defaultOpen}
      onOpenChange={onOpenChange}
      mouseEnterDelay={(delayDuration ?? 200) / 1000}
      placement={toPlacement(content?.props?.side, content?.props?.align)}
      arrow={false}
      {...props}
    >
      {React.isValidElement(child) ? (child as React.ReactElement) : <span>{child}</span>}
    </AntTooltip>
  );
}
Tooltip.displayName = "Tooltip";

export { Tooltip, TooltipTrigger, TooltipContent, TooltipProvider };
