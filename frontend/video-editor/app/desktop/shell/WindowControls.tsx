// @ts-nocheck
import type { JSX } from "react";
import type React from "react";
import { Button } from "antd";

import { Icon } from "@video-app/icons/Icon";
import { useT } from "@openreel/i18n/react";

export function WindowControls({ platform }: { platform: string }): JSX.Element | null {
  const t = useT();
  if (platform === "darwin") return null;
  const api = typeof window !== "undefined" ? window.openreel?.win : undefined;
  if (!api) return null;
  return (
    <div className="flex items-center" style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}>
      <Button type="text" size="small" onClick={() => void api.minimize()} htmlType="button" aria-label={t("Minimize")} title={t("Minimize")} className="shrink-0 items-center justify-center rounded-[7px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 bg-transparent hover:text-(--text-primary) grid h-10 w-11 place-items-center text-(--text-primary)-2 hover:bg-hover">
        {<Icon name="minus" size={14} />}
      </Button>
      <Button type="text" size="small" onClick={() => void api.toggleMaximize()} htmlType="button" aria-label={t("Maximize")} title={t("Maximize")} className="shrink-0 items-center justify-center rounded-[7px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 bg-transparent hover:text-(--text-primary) grid h-10 w-11 place-items-center text-(--text-primary)-2 hover:bg-hover">
        {<Icon name="square.on.square" size={13} />}
      </Button>
      <Button type="text" size="small" onClick={() => void api.close()} htmlType="button" aria-label={t("Close")} title={t("Close")} className="shrink-0 items-center justify-center rounded-[7px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 bg-transparent grid h-10 w-11 place-items-center text-(--text-primary)-2 hover:bg-red-600 hover:text-white">
        {<Icon name="xmark" size={14} />}
      </Button>
    </div>
  );
}
