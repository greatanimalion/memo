// @ts-nocheck
// 下拉选择：改用 antd Select，由 SelectTrigger/SelectValue/SelectContent/SelectItem 组合出 options。
import * as React from "react";
import { Select as AntSelect } from "antd";
import { cn } from "@openreel/ui/lib/utils";
import { findByType, flatChildren } from "@openreel/ui/lib/children";

const SelectValue = ({ placeholder }: any) => null;
SelectValue.displayName = "SelectValue";

const SelectTrigger = ({ children }: any) => <>{children}</>;
SelectTrigger.displayName = "SelectTrigger";

const SelectLabel = ({ children }: any) => <>{children}</>;
SelectLabel.displayName = "SelectLabel";

const SelectGroup = ({ children }: any) => <>{children}</>;
SelectGroup.displayName = "SelectGroup";

const SelectItem = ({ children }: any) => <>{children}</>;
SelectItem.displayName = "SelectItem";

/** 把声明式 JSX 转成 antd Select 的 options */
function buildOptions(children: React.ReactNode): any[] {
  const result: any[] = [];
  for (const node of flatChildren(children)) {
    if (!React.isValidElement(node)) continue;
    const props: any = node.props;
    if (node.type === SelectItem) {
      result.push({
        value: props.value,
        label: props.children,
        disabled: props.disabled,
        title: typeof props.children === "string" ? props.children : undefined,
      });
      continue;
    }
    if (node.type === SelectGroup) {
      const groupChildren = flatChildren(props.children);
      const labelNode = groupChildren.find((child: any) => child?.type === SelectLabel);
      result.push({
        label: labelNode?.props?.children,
        options: buildOptions(props.children),
      });
    }
  }
  return result;
}

function Select({
  value,
  defaultValue,
  onValueChange,
  onChange,
  children,
  className,
  disabled,
  ...props
}: any) {
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === SelectTrigger) as any;
  const content = nodes.find((node: any) => node?.type === SelectContent) as any;
  const triggerNodes = flatChildren(trigger?.props?.children);
  const valueNode = triggerNodes.find((node: any) => node?.type === SelectValue) as any;
  const triggerRest = triggerNodes.filter((node: any) => node?.type !== SelectValue);

  return (
    <AntSelect
      value={value}
      defaultValue={defaultValue}
      onChange={(next) => {
        onChange?.(next);
        onValueChange?.(next);
      }}
      options={buildOptions(content?.props?.children)}
      disabled={disabled ?? trigger?.props?.disabled}
      placeholder={valueNode?.props?.placeholder}
      suffixIcon={trigger?.props?.icon ?? undefined}
      popupMatchSelectWidth={false}
      className={cn(trigger?.props?.className, className)}
      {...props}
    />
  );
}
Select.displayName = "Select";

// 该组件仅作为 Select 的声明式配置容器
function SelectContent(_props: any) {
  return null;
}
SelectContent.displayName = "SelectContent";

export { Select, SelectGroup, SelectValue, SelectTrigger, SelectContent, SelectLabel, SelectItem };
