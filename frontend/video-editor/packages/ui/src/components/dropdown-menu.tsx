// @ts-nocheck
// 下拉菜单：改用 antd Dropdown 提供定位/弹层，菜单项渲染走统一的面板实现。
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

/** 声明式占位组件：真正的渲染由父级 DropdownMenu 统一完成 */
const DropdownMenuTrigger = ({ children }: any) => <>{children}</>;
DropdownMenuTrigger.displayName = "DropdownMenuTrigger";

const DropdownMenuSubTrigger = ({ children }: any) => <>{children}</>;
DropdownMenuSubTrigger.displayName = "DropdownMenuSubTrigger";

const DropdownMenuSubContent = ({ children }: any) => <>{children}</>;
DropdownMenuSubContent.displayName = "DropdownMenuSubContent";

const DropdownMenuRadioGroup = ({ children }: any) => <>{children}</>;
DropdownMenuRadioGroup.displayName = "DropdownMenuRadioGroup";

const DropdownMenuContent = ({ children, className, ...props }: any) => (
  <MenuPanel className={className} {...props}>
    {children}
  </MenuPanel>
);
DropdownMenuContent.displayName = "DropdownMenuContent";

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

function DropdownMenu({ children, open, defaultOpen, onOpenChange, modal: _modal, ...props }: any) {
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === DropdownMenuTrigger);
  const contentNodes = nodes.filter((node: any) => node?.type !== DropdownMenuTrigger);
  const triggerNode = renderTrigger(trigger);
  const [isOpen, setOpen] = useOpenState(open, defaultOpen, onOpenChange);
  const close = React.useCallback(() => setOpen(false), [setOpen]);

  return (
    <AntDropdown
      trigger={["click"]}
      open={isOpen}
      onOpenChange={setOpen}
      popupRender={() => <MenuCloseContext.Provider value={close}>{contentNodes}</MenuCloseContext.Provider>}
      {...props}
    >
      {React.isValidElement(triggerNode) ? (triggerNode as React.ReactElement) : <span>{triggerNode}</span>}
    </AntDropdown>
  );
}
DropdownMenu.displayName = "DropdownMenu";

function DropdownMenuSub({ children, open, defaultOpen, onOpenChange, ...props }: any) {
  const close = useMenuClose();
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === DropdownMenuSubTrigger) as any;
  const content = nodes.find((node: any) => node?.type === DropdownMenuSubContent);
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
DropdownMenuSub.displayName = "DropdownMenuSub";

const DropdownMenuItem = ({ className, inset, ...props }: any) => (
  <MenuItemBase className={cn(inset && "pl-8", className)} {...props} />
);
DropdownMenuItem.displayName = "DropdownMenuItem";

const DropdownMenuCheckboxItem = ({ className, checked, onCheckedChange, onSelect, children, ...props }: any) => (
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
DropdownMenuCheckboxItem.displayName = "DropdownMenuCheckboxItem";

const DropdownMenuRadioItem = ({ className, checked, onSelect, children, ...props }: any) => (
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
DropdownMenuRadioItem.displayName = "DropdownMenuRadioItem";

const DropdownMenuLabel = ({ className, inset, ...props }: any) => (
  <MenuLabelBase className={cn(inset && "pl-8", className)} {...props} />
);
DropdownMenuLabel.displayName = "DropdownMenuLabel";

const DropdownMenuSeparator = (props: any) => <MenuSeparatorBase {...props} />;
DropdownMenuSeparator.displayName = "DropdownMenuSeparator";

const DropdownMenuShortcut = (props: any) => <MenuShortcutBase {...props} />;
DropdownMenuShortcut.displayName = "DropdownMenuShortcut";

export {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuCheckboxItem,
  DropdownMenuRadioItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuRadioGroup,
};
