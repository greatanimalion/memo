// @ts-nocheck
// 浮层：改用 antd Popover。
import * as React from "react";
import { Popover as AntPopover } from "antd";
import { findByType, renderTrigger } from "@openreel/ui/lib/children";

const PopoverTrigger = ({ children }: any) => <>{children}</>;
PopoverTrigger.displayName = "PopoverTrigger";

const PopoverContent = ({ children }: any) => <>{children}</>;
PopoverContent.displayName = "PopoverContent";

function toPlacement(side?: string, align?: string) {
  if (!side) return undefined;
  if (side === "right" || side === "left") return side;
  if (side === "top") return align === "start" ? "topLeft" : align === "end" ? "topRight" : "top";
  if (side === "bottom") return align === "start" ? "bottomLeft" : align === "end" ? "bottomRight" : "bottom";
  return undefined;
}

function Popover({ open, defaultOpen, onOpenChange, modal: _modal, children, ...props }: any) {
  const trigger = findByType(children, PopoverTrigger);
  const content = findByType(children, PopoverContent) as any;
  const child = renderTrigger(trigger);

  return (
    <AntPopover
      open={open}
      defaultOpen={defaultOpen}
      onOpenChange={onOpenChange}
      trigger={["click"]}
      placement={toPlacement(content?.props?.side, content?.props?.align)}
      arrow={false}
      content={<div className={content?.props?.className}>{content?.props?.children}</div>}
      {...props}
    >
      {React.isValidElement(child) ? (child as React.ReactElement) : <span>{child}</span>}
    </AntPopover>
  );
}
Popover.displayName = "Popover";

export { Popover, PopoverTrigger, PopoverContent };
