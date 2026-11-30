// @ts-nocheck
// 标签页：改用 antd Tabs，由 TabsList/TabsTrigger/TabsContent 组合出 items。
import * as React from "react";
import { Tabs as AntTabs } from "antd";
import { cn } from "@openreel/ui/lib/utils";
import { filterByType, findByType, flatChildren } from "@openreel/ui/lib/children";

const TabsList = ({ children }: any) => <>{children}</>;
TabsList.displayName = "TabsList";

const TabsTrigger = ({ children }: any) => <>{children}</>;
TabsTrigger.displayName = "TabsTrigger";

const TabsContent = ({ children }: any) => <>{children}</>;
TabsContent.displayName = "TabsContent";

function Tabs({
  value,
  defaultValue,
  onValueChange,
  className,
  children,
  ...props
}: any) {
  const nodes = flatChildren(children);
  const list = findByType(children, TabsList);
  const triggers = list ? filterByType(list.props?.children, TabsTrigger) : [];
  const contents = nodes.filter((node: any) => node?.type === TabsContent);

  const items = triggers.map((trigger: any) => {
    const key = String(trigger.props?.value);
    const content = contents.find((node: any) => String(node.props?.value) === key);
    return {
      key,
      label: trigger.props?.children,
      children: content?.props?.children,
      disabled: trigger.props?.disabled,
    };
  });

  return (
    <AntTabs
      activeKey={value !== undefined ? String(value) : undefined}
      defaultActiveKey={defaultValue !== undefined ? String(defaultValue) : undefined}
      onChange={(key) => onValueChange?.(key)}
      items={items}
      className={cn(className)}
      {...props}
    />
  );
}
Tabs.displayName = "Tabs";

export { Tabs, TabsList, TabsTrigger, TabsContent };
