// @ts-nocheck
// 分段切换：改用 antd Button 组成的切换组（支持 single / multiple）。
import * as React from "react";
import { Button as AntButton } from "antd";
import { cn } from "@openreel/ui/lib/utils";

const ToggleGroupContext = React.createContext<any>({
  isOn: () => false,
  toggle: () => {},
  disabled: false,
});

function ToggleGroup({
  type = "single",
  value,
  defaultValue,
  onValueChange,
  disabled,
  variant: _variant,
  size: _size,
  className,
  children,
  ...props
}: any) {
  const [internal, setInternal] = React.useState(defaultValue);
  const current = value !== undefined ? value : internal;
  const multiple = type === "multiple";

  const toggle = React.useCallback(
    (itemValue: string) => {
      let next: any;
      if (multiple) {
        const list: string[] = Array.isArray(current) ? current : [];
        next = list.includes(itemValue) ? list.filter((item) => item !== itemValue) : [...list, itemValue];
      } else {
        next = current === itemValue ? "" : itemValue;
      }
      setInternal(next);
      onValueChange?.(next);
    },
    [current, multiple, onValueChange],
  );

  const isOn = React.useCallback(
    (itemValue: string) => (multiple ? Array.isArray(current) && current.includes(itemValue) : current === itemValue),
    [current, multiple],
  );

  return (
    <ToggleGroupContext.Provider value={{ isOn, toggle, disabled }}>
      <div className={cn("flex items-center justify-center gap-1", className)} {...props}>
        {children}
      </div>
    </ToggleGroupContext.Provider>
  );
}
ToggleGroup.displayName = "ToggleGroup";

const ToggleGroupItem = React.forwardRef<HTMLButtonElement, any>(
  ({ className, value, disabled, variant: _variant, size, children, ...props }, ref) => {
    const context = React.useContext(ToggleGroupContext);
    const active = context.isOn(value);
    return (
      <AntButton
        ref={ref}
        type={active ? "primary" : "default"}
        size={size === "sm" ? "small" : "middle"}
        disabled={disabled ?? context.disabled}
        onClick={() => context.toggle(value)}
        className={cn(className)}
        {...props}
      >
        {children}
      </AntButton>
    );
  },
);
ToggleGroupItem.displayName = "ToggleGroupItem";

export { ToggleGroup, ToggleGroupItem };
