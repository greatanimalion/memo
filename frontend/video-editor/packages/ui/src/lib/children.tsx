// @ts-nocheck
// 组件适配层公共工具：把 Compound（组合式）组件拆成 antd 需要的“主体 + 配置”结构。
import * as React from "react";

/** 递归展开数组与 Fragment，得到扁平子节点列表 */
export function flatChildren(children: React.ReactNode): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  React.Children.forEach(children, (child) => {
    if (child === null || child === undefined || typeof child === "boolean") return;
    if (React.isValidElement(child) && child.type === React.Fragment) {
      out.push(...flatChildren((child.props as any)?.children));
      return;
    }
    out.push(child);
  });
  return out;
}

/** 按组件类型查找第一个子元素 */
export function findByType(children: React.ReactNode, type: any): React.ReactElement | undefined {
  return flatChildren(children).find(
    (child): child is React.ReactElement => React.isValidElement(child) && child.type === type,
  );
}

/** 按组件类型筛选所有子元素 */
export function filterByType(children: React.ReactNode, type: any): React.ReactElement[] {
  return flatChildren(children).filter(
    (child): child is React.ReactElement => React.isValidElement(child) && child.type === type,
  );
}

/**
 * 取出 Trigger 实际要渲染的元素。
 * asChild 时直接使用其唯一子元素（与 Radix 的 Slot 行为一致），否则用 span 包裹。
 */
export function renderTrigger(trigger: React.ReactElement | undefined): React.ReactNode {
  if (!trigger) return null;
  const props = (trigger.props as any) ?? {};
  const kids = flatChildren(props.children);
  const { asChild, children, className, ...rest } = props;

  if (asChild && kids.length === 1 && React.isValidElement(kids[0])) {
    const child = kids[0] as React.ReactElement;
    return React.cloneElement(child, { ...rest, className: cnClass(child.props?.className, className) } as any);
  }

  return (
    <span role="button" tabIndex={0} className={className} {...rest}>
      {kids}
    </span>
  );
}

function cnClass(...values: any[]) {
  return values.filter(Boolean).join(" ");
}
