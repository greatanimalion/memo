// @ts-nocheck
// 顶部菜单栏：改用 antd Dropdown 提供弹层，菜单项复用统一面板实现。
import * as React from "react";
import { Dropdown as AntDropdown } from "antd";
import { ChevronRight } from "lucide-react";
import { cn } from "@openreel/ui/lib/utils";
import { flatChildren } from "@openreel/ui/lib/children";
import {
  MenuCloseContext,
  MenuItemBase,
  MenuLabelBase,
  MenuPanel,
  MenuSeparatorBase,
  MenuShortcutBase,
  useMenuClose,
} from "@openreel/ui/lib/menu-shared";

const MenubarTrigger = ({ children }: any) => <>{children}</>;
MenubarTrigger.displayName = "MenubarTrigger";

const MenubarSubTrigger = ({ children }: any) => <>{children}</>;
MenubarSubTrigger.displayName = "MenubarSubTrigger";

const MenubarSubContent = ({ children }: any) => <>{children}</>;
MenubarSubContent.displayName = "MenubarSubContent";

const MenubarContent = ({ children, className, ...props }: any) => (
  <MenuPanel className={className} {...props}>
    {children}
  </MenuPanel>
);
MenubarContent.displayName = "MenubarContent";

const Menubar = ({ className, children, ...props }: any) => (
  <div className={cn("flex items-center gap-1", className)} {...props}>
    {children}
  </div>
);
Menubar.displayName = "Menubar";

function MenubarMenu({ children, ...props }: any) {
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === MenubarTrigger) as any;
  const content = nodes.find((node: any) => node?.type === MenubarContent);
  const [open, setOpen] = React.useState(false);
  const close = React.useCallback(() => setOpen(false), []);

  return (
    <AntDropdown
      trigger={["click"]}
      open={open}
      onOpenChange={setOpen}
      popupRender={() => <MenuCloseContext.Provider value={close}>{content}</MenuCloseContext.Provider>}
      {...props}
    >
      <div
        role="menuitem"
        className={cn(
          "flex cursor-pointer select-none items-center rounded-sm px-2 py-1 text-sm outline-none hover:bg-accent hover:text-accent-foreground data-[state=open]:bg-accent",
          trigger?.props?.className,
        )}
        {...trigger?.props?.triggerProps}
      >
        {trigger?.props?.children}
      </div>
    </AntDropdown>
  );
}
MenubarMenu.displayName = "MenubarMenu";

function MenubarSub({ children, ...props }: any) {
  const close = useMenuClose();
  const nodes = flatChildren(children);
  const trigger = nodes.find((node: any) => node?.type === MenubarSubTrigger) as any;
  const content = nodes.find((node: any) => node?.type === MenubarSubContent);

  return (
    <AntDropdown
      trigger={["hover"]}
      placement="rightTop"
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
MenubarSub.displayName = "MenubarSub";

const MenubarItem = ({ className, inset, ...props }: any) => (
  <MenuItemBase className={cn(inset && "pl-8", className)} {...props} />
);
MenubarItem.displayName = "MenubarItem";

const MenubarLabel = ({ className, inset, ...props }: any) => (
  <MenuLabelBase className={cn(inset && "pl-8", className)} {...props} />
);
MenubarLabel.displayName = "MenubarLabel";

const MenubarSeparator = (props: any) => <MenuSeparatorBase {...props} />;
MenubarSeparator.displayName = "MenubarSeparator";

const MenubarShortcut = (props: any) => <MenuShortcutBase {...props} />;
MenubarShortcut.displayName = "MenubarShortcut";

export {
  Menubar,
  MenubarMenu,
  MenubarTrigger,
  MenubarContent,
  MenubarItem,
  MenubarLabel,
  MenubarSeparator,
  MenubarShortcut,
  MenubarSub,
  MenubarSubTrigger,
  MenubarSubContent,
};
