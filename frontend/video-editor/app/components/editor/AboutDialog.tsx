// @ts-nocheck
import { useEffect, useState } from "react";
import { Button, Modal } from "antd";
import { version as webVersion } from "../../../package.json";

// 源码集成时未引入 desktop 目录，桌面版版本号改为运行时从 window.openreel 读取
// import { version as desktopVersion } from "../../../desktop/package.json";
const desktopVersion = webVersion;
import { DOCS_URL, ISSUES_URL } from "./about-links";
import { useT } from "@openreel/i18n/react";

export { DOCS_URL, ISSUES_URL };
const LICENSE_URL = "https://github.com/Augani/openreel-video/blob/main/LICENSE";

function runtimeLabel(): string {
  return typeof window !== "undefined" && window.openreel?.platform === "desktop" ? "Desktop app" : "Browser";
}

interface AboutDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/** Version, licence and where to find help. */
export function AboutDialog({ open, onOpenChange }: AboutDialogProps) {
  const desktop = window.openreel?.platform === "desktop";
  const [nativeVersion, setNativeVersion] = useState(desktopVersion);
  useEffect(() => {
    if (!open || !desktop) return;
    let active = true;
    window.openreel?.mcp?.getAppInfo?.().then(info => {
      if (active && info.appVersion) setNativeVersion(info.appVersion);
    }).catch(() => {});
    return () => { active = false; };
  }, [desktop, open]);
  const t = useT();
  const link = (href: string, label: string) => (
    <Button
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      type="default"
      size="small"
    >
      {label}
    </Button>
  );
  return (
    <Modal
  open={open}
  onCancel={() => onOpenChange(false)}
  footer={null}
  title={null}
  width={384}
  destroyOnHidden
  className="max-w-sm"
>
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className="m-0 text-lg font-semibold">{t("About OpenReel")}</h3>
          <p className="m-0 text-sm text-(--text-primary)-2">{t("An open source video editor for the browser and desktop.")}</p>
        </div>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5 text-[12px]">
          <dt className="text-(--text-primary)-muted">{t("Version")}</dt>
          <dd className="text-(--text-primary)" data-testid="about-version">{desktop ? nativeVersion : webVersion}</dd>
          <dt className="text-(--text-primary)-muted">{t("Running as")}</dt>
          <dd className="text-(--text-primary)">{t(runtimeLabel())}</dd>
          <dt className="text-(--text-primary)-muted">{t("Licence")}</dt>
          <dd className="text-(--text-primary)">
            <a className="underline decoration-fg-muted underline-offset-2 hover:text-accent" href={LICENSE_URL} target="_blank" rel="noopener noreferrer">
              MIT
            </a>
          </dd>
        </dl>
        <div className="flex flex-wrap gap-2 pt-1">
          {link(DOCS_URL, "Documentation")}
          {link(ISSUES_URL, "Report an issue")}
        </div>
      </Modal>
  );
}
