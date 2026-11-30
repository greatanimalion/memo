// @ts-nocheck
// 提示条：改用 antd Alert。原 <AlertTitle> / <AlertDescription> 收拢为 message / description。
import * as React from "react";
import { Alert as AntAlert } from "antd";
import { flatChildren } from "@openreel/ui/lib/children";

const AlertTitle = ({ children }: any) => <>{children}</>;
AlertTitle.displayName = "AlertTitle";

const AlertDescription = ({ children }: any) => <>{children}</>;
AlertDescription.displayName = "AlertDescription";

const Alert = React.forwardRef<HTMLDivElement, any>(({ className, children, variant, ...props }, ref) => {
  const nodes = flatChildren(children);
  const titles = nodes.filter((node: any) => node?.type === AlertTitle);
  const descriptions = nodes.filter((node: any) => node?.type === AlertDescription);
  const others = nodes.filter((node: any) => node?.type !== AlertTitle && node?.type !== AlertDescription);

  const message = titles.length ? titles.map((node: any) => node.props.children) : undefined;
  const description = descriptions.length || others.length ? (
    <>
      {descriptions.map((node: any) => node.props.children)}
      {others}
    </>
  ) : undefined;

  return (
    <AntAlert
      ref={ref as any}
      type={variant === "destructive" ? "error" : "info"}
      showIcon
      message={message}
      description={description}
      className={className}
      {...props}
    />
  );
});
Alert.displayName = "Alert";

export { Alert, AlertTitle, AlertDescription };
