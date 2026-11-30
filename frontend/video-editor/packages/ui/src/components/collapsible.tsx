// @ts-nocheck
// 折叠面板：改用 antd Collapse（ghost 模式，保持编辑器里的轻量外观）。
import * as React from "react";
import { Collapse } from "antd";
import { cn } from "@openreel/ui/lib/utils";
import { findByType, flatChildren } from "@openreel/ui/lib/children";

const CollapsibleTrigger = ({ children }: any) => <>{children}</>;
CollapsibleTrigger.displayName = "CollapsibleTrigger";

const CollapsibleContent = ({ children }: any) => <>{children}</>;
CollapsibleContent.displayName = "CollapsibleContent";

function Collapsible({
  open,
  defaultOpen,
  onOpenChange,
  disabled,
  className,
  children,
  ...props
}: any) {
  const [internalOpen, setInternalOpen] = React.useState(defaultOpen ?? false);
  const isOpen = open ?? internalOpen;
  const trigger = findByType(children, CollapsibleTrigger);
  const content = findByType(children, CollapsibleContent);
  const nodes = flatChildren(children).filter(
    (node: any) => node?.type !== CollapsibleTrigger && node?.type !== CollapsibleContent,
  );

  return (
    <Collapse
      ghost
      activeKey={isOpen ? ["item"] : []}
      onChange={(keys) => {
        const next = Array.isArray(keys) ? keys.length > 0 : !!keys;
        setInternalOpen(next);
        onOpenChange?.(next);
      }}
      className={cn(className)}
      items={[
        {
          key: "item",
          label: trigger?.props?.children ?? nodes,
          children: content?.props?.children,
          showArrow: false,
          disabled,
        },
      ]}
      {...props}
    />
  );
}
Collapsible.displayName = "Collapsible";

export { Collapsible, CollapsibleTrigger, CollapsibleContent };
