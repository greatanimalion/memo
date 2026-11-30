// @ts-nocheck
// 对话框：改用 antd Modal。原 <Dialog> + <DialogContent> 的组合式写法保留不变。
import * as React from "react";
import { Modal, Typography } from "antd";
import { cn } from "@openreel/ui/lib/utils";
import { findByType } from "@openreel/ui/lib/children";

const DialogContext = React.createContext<{ close: () => void }>({ close: () => {} });

/** 由原 max-w-* 类推断弹窗宽度，保持各对话框原有大小 */
const MAX_W: Record<string, number> = {
  xs: 320,
  sm: 384,
  md: 448,
  lg: 512,
  xl: 576,
  "2xl": 672,
  "3xl": 768,
  "4xl": 896,
  "5xl": 1024,
  "6xl": 1152,
  "7xl": 1280,
};

function widthFromClassName(className?: string): number {
  const match = /max-w-(xs|sm|md|lg|xl|[2-7]xl)\b/.exec(className ?? "");
  if (match) return MAX_W[match[1]] ?? 640;
  const px = /(?:max-)?w-\[(\d+)px\]/.exec(className ?? "");
  if (px) return Number(px[1]);
  return 640;
}

function Dialog({ open, defaultOpen, onOpenChange, children, ...props }: any) {
  const content = findByType(children, DialogContent) as any;
  const close = React.useCallback(() => onOpenChange?.(false), [onOpenChange]);

  return (
    <DialogContext.Provider value={{ close }}>
      <Modal
        open={open ?? defaultOpen ?? false}
        onCancel={close}
        footer={null}
        title={null}
        width={widthFromClassName(content?.props?.className)}
        closable={!content?.props?.hideCloseButton}
        destroyOnHidden
        className={content?.props?.className}
        {...props}
      >
        {content?.props?.children}
      </Modal>
    </DialogContext.Provider>
  );
}
Dialog.displayName = "Dialog";

function DialogContent(_props: any) {
  return null;
}
DialogContent.displayName = "DialogContent";

const DialogClose = ({ children, asChild, ...props }: any) => {
  const { close } = React.useContext(DialogContext);
  if (asChild && React.isValidElement(children)) {
    const child = children as React.ReactElement<any>;
    return React.cloneElement(child, {
      onClick: (event: any) => {
        child.props?.onClick?.(event);
        close();
      },
    });
  }
  return (
    <span className="contents" onClick={close} {...props}>
      {children}
    </span>
  );
};
DialogClose.displayName = "DialogClose";

const DialogHeader = ({ className, ...props }: any) => (
  <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", className)} {...props} />
);
DialogHeader.displayName = "DialogHeader";

const DialogFooter = ({ className, ...props }: any) => (
  <div className={cn("mt-4 flex flex-row justify-end gap-2", className)} {...props} />
);
DialogFooter.displayName = "DialogFooter";

const DialogTitle = ({ className, ...props }: any) => (
  <Typography.Title level={4} className={cn("!mb-0 !mt-0 text-lg", className)} {...props} />
);
DialogTitle.displayName = "DialogTitle";

const DialogDescription = ({ className, ...props }: any) => (
  <Typography.Paragraph className={cn("!mb-0 text-sm", className)} type="secondary" {...props} />
);
DialogDescription.displayName = "DialogDescription";

export { Dialog, DialogClose, DialogContent, DialogHeader, DialogFooter, DialogTitle, DialogDescription };
