// @ts-nocheck
// 右键菜单：改用 antd Dropdown 的 contextMenu 触发方式。
import * as React from "react";
import { Dropdown as AntDropdown } from "antd";
import { Check, ChevronRight, Circle } from "lucide-react";
import { cn } from "@openreel/ui/lib/utils";
import { flatChildren, renderTrigger } from "@openreel/ui/lib/children";
import {
  MenuCloseContext,
  MenuItemBase,
  MenuLabelBase,
  MenuPanel,
  MenuSeparatorBase,
  MenuShortcutBase,
  useMenuClose,
} from "@openreel/ui/lib/menu-shared";

const ContextMenuSubTrigger = ({ children }: any) => <>{children}</>;
ContextMenuSubTrigger.displayName = "ContextMenuSubTrigger";

const ContextMenuSubContent = ({ children }: any) => <>{children}</>;
ContextMenuSubContent.displayName = "ContextMenuSubContent";

const ContextMenuRadioGroup = ({ children }: any) => <>{children}</>;
ContextMenuRadioGroup.displayName = "ContextMenuRadioGroup";

const ContextMenuContent = ({ children, className, ...props }: any) => (
  <MenuPanel className={className} {...props}>
    {children}
  </MenuPanel>
);
ContextMenuContent.displayName = "ContextMenuContent";

function useOpenState(open: any, defaultOpen: any, onOpenChange: any) {
  const [internal, setInternal] = React.useState(defaultOpen ?? false);
  const isOpen = open !== undefined ? open : internal;
  const setOpen = React.useCallback(
    (next: boolean) => {
      if (open === undefined) setInternal(next);
      onOpenChange?.(next);
    },
    [open, onOpenChange],
  );
  return [isOpen, setOpen] as const;
}

/** 键盘（Shift+F10 / 菜单键）打开右键菜单：转发为一次 contextmenu 事件 */
function withKeyboardTrigger(node: React.ReactNode, triggerProps: any, disabled?: boolean) {
  if (!React.isValidElement(node)) return node;
  return React.cloneElement(node as React.ReactElement<any>, {
    onKeyDown: (event: React.KeyboardEvent) => {
      triggerProps?.onKeyDown?.(event);
      if (event.defaultPrevented || disabled) return;
      if (event.key !== "ContextMenu" && !(event.shiftKey && event.key === "F10")) return;
      event.preventDefault();
      event.stopPropagation();
      const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
      event.currentTarget.dispatchEvent(
        new window.MouseEvent("contextmenu", {
          bubbles: true,
          cancelable: true,
          button: 2,
          clientX: rect.left + rect.width / 2,
          clientY: rect.top + rect.height / 2,
        }),
      );
    },
  });
}

function ContextMenu({ children, open, defaultOpen, onOpenChange, ...props }: any) {
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === ContextMenuTrigger);
  const contentNodes = nodes.filter((node: any) => node?.type !== ContextMenuTrigger);
  const triggerProps = trigger?.props ?? {};
  const triggerNode = withKeyboardTrigger(renderTrigger(trigger), triggerProps, triggerProps.disabled);
  const [isOpen, setOpen] = useOpenState(open, defaultOpen, onOpenChange);
  const close = React.useCallback(() => setOpen(false), [setOpen]);

  return (
    <AntDropdown
      trigger={["contextMenu"]}
      open={isOpen}
      onOpenChange={setOpen}
      disabled={triggerProps.disabled}
      popupRender={() => <MenuCloseContext.Provider value={close}>{contentNodes}</MenuCloseContext.Provider>}
      {...props}
    >
      {React.isValidElement(triggerNode) ? (triggerNode as React.ReactElement) : <span>{triggerNode}</span>}
    </AntDropdown>
  );
}
ContextMenu.displayName = "ContextMenu";

const ContextMenuTrigger = ({ children }: any) => <>{children}</>;
ContextMenuTrigger.displayName = "ContextMenuTrigger";

function ContextMenuSub({ children, open, defaultOpen, onOpenChange, ...props }: any) {
  const close = useMenuClose();
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === ContextMenuSubTrigger) as any;
  const content = nodes.find((node: any) => node?.type === ContextMenuSubContent);
  const [isOpen, setOpen] = useOpenState(open, defaultOpen, onOpenChange);

  return (
    <AntDropdown
      trigger={["hover"]}
      placement="rightTop"
      open={isOpen}
      onOpenChange={setOpen}
      popupRender={() => <MenuCloseContext.Provider value={close}>{content}</MenuCloseContext.Provider>}
      {...props}
    >
      <div
        className={cn(
          "flex cursor-pointer select-none items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent hover:text-accent-foreground",
          trigger?.props?.className,
        )}
      >
        {trigger?.props?.children}
        <ChevronRight className="ml-auto h-4 w-4" />
      </div>
    </AntDropdown>
  );
}
ContextMenuSub.displayName = "ContextMenuSub";

const ContextMenuItem = ({ className, inset, ...props }: any) => (
  <MenuItemBase className={cn(inset && "pl-8", className)} {...props} />
);
ContextMenuItem.displayName = "ContextMenuItem";

const ContextMenuCheckboxItem = ({ className, checked, onCheckedChange, onSelect, children, ...props }: any) => (
  <MenuItemBase
    className={cn("pl-8", className)}
    onSelect={(event: any) => {
      onCheckedChange?.(!checked);
      onSelect?.(event);
      event.preventDefault();
    }}
    {...props}
  >
    <span className="absolute left-2 flex h-3.5 w-3.5 items-center justify-center">
      {checked ? <Check className="h-4 w-4" /> : null}
    </span>
    {children}
  </MenuItemBase>
);
ContextMenuCheckboxItem.displayName = "ContextMenuCheckboxItem";

const ContextMenuRadioItem = ({ className, checked, onSelect, children, ...props }: any) => (
  <MenuItemBase
    className={cn("pl-8", className)}
    onSelect={(event: any) => {
      onSelect?.(event);
      event.preventDefault();
    }}
    {...props}
  >
    <span className="absolute left-2 flex h-3.5 w-3.5 items-center justify-center">
      {checked ? <Circle className="h-2 w-2 fill-current" /> : null}
    </span>
    {children}
  </MenuItemBase>
);
ContextMenuRadioItem.displayName = "ContextMenuRadioItem";

const ContextMenuLabel = ({ className, inset, ...props }: any) => (
  <MenuLabelBase className={cn(inset && "pl-8", className)} {...props} />
);
ContextMenuLabel.displayName = "ContextMenuLabel";

const ContextMenuSeparator = (props: any) => <MenuSeparatorBase {...props} />;
ContextMenuSeparator.displayName = "ContextMenuSeparator";

const ContextMenuShortcut = (props: any) => <MenuShortcutBase {...props} />;
ContextMenuShortcut.displayName = "ContextMenuShortcut";

export {
  ContextMenu,
  ContextMenuTrigger,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuCheckboxItem,
  ContextMenuRadioItem,
  ContextMenuLabel,
  ContextMenuSeparator,
  ContextMenuShortcut,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuRadioGroup,
};
