// @ts-nocheck
import type { ReactNode } from "react";
import { PluginManagerHost } from "./editor/plugins/PluginManagerHost";

/** 编辑器只借用宿主应用的主题变量，不再维护自己的主题状态。 */
export function AppProviders({ children }: { children: ReactNode }) {
  return (
    <>
      {children}
      <PluginManagerHost />
    </>
  );
}
