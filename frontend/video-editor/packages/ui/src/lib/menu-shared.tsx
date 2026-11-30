// @ts-nocheck
// 菜单类组件的公共实现：面板样式与菜单项行为全部基于 antd 的弹出层（Dropdown）+ 现有主题 CSS。
import * as React from "react";
import { cn } from "@openreel/ui/lib/utils";

/** 关闭当前菜单（由 Dropdown 的 onOpenChange 注入） */
export const MenuCloseContext = React.createContext<() => void>(() => {});
export const useMenuClose = () => React.useContext(MenuCloseContext);

/** 菜单面板容器 */
export function MenuPanel({ children, className }: any) {
  return (
    <div
      className={cn(
        "min-w-[8rem] overflow-y-auto overflow-x-hidden rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md",
        className,
      )}
      style={{ maxHeight: "min(70vh, 480px)" }}
    >
      {children}
    </div>
  );
}

interface MenuItemBaseProps {
  children?: React.ReactNode;
  onSelect?: (event: { defaultPrevented: boolean; preventDefault: () => void }) => void;
  onClick?: React.MouseEventHandler<HTMLDivElement>;
  disabled?: boolean;
  className?: string;
  danger?: boolean;
  [key: string]: any;
}

/** 菜单项：把 Radix 的 onSelect 语义映射到普通点击，并在未被 preventDefault 时关闭菜单 */
export function MenuItemBase({ children, onSelect, onClick, disabled, className, danger, ...rest }: MenuItemBaseProps) {
  const close = useMenuClose();
  return (
    <div
      role="menuitem"
      aria-disabled={disabled || undefined}
      className={cn(
        "relative flex cursor-pointer select-none items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none transition-colors hover:bg-accent hover:text-accent-foreground",
        danger && "text-destructive",
        disabled && "pointer-events-none cursor-not-allowed opacity-50",
        className,
      )}
      onClick={(event) => {
        if (disabled) return;
        onClick?.(event);
        if (event.defaultPrevented) return;
        let prevented = false;
        onSelect?.({ defaultPrevented: false, preventDefault: () => { prevented = true; } });
        if (!prevented) close();
      }}
      {...rest}
    >
      {children}
    </div>
  );
}

/** 菜单分组标题 */
export function MenuLabelBase({ children, className, ...rest }: any) {
  return (
    <div
      className={cn("px-2 py-1.5 text-xs font-semibold text-muted-foreground", className)}
      {...rest}
    >
      {children}
    </div>
  );
}

/** 菜单分隔线 */
export function MenuSeparatorBase({ className, ...rest }: any) {
  return <div className={cn("-mx-1 my-1 h-px bg-border", className)} role="separator" {...rest} />;
}

/** 菜单快捷键提示 */
export function MenuShortcutBase({ className, ...rest }: any) {
  return <span className={cn("ml-auto text-xs tracking-widest opacity-60", className)} {...rest} />;
}
