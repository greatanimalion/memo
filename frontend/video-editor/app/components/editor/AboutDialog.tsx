// @ts-nocheck
import { Button, Modal } from "antd";
import { version as webVersion } from "../../../package.json";
import { useT } from "@openreel/i18n/react";

const LICENSE_URL = "https://github.com/Augani/openreel-video/blob/main/LICENSE";

function runtimeLabel(): string {
  return "WebView2";
}

interface AboutDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/** 版本、许可与运行环境信息。 */
export function AboutDialog({ open, onOpenChange }: AboutDialogProps) {
  const t = useT();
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
        <h3 className="m-0 text-lg font-semibold">{t("About 多功能记事本")}</h3>
        <p className="m-0 text-sm text-(--text-secondary)">{t("Built-in video editor, powered by OpenReel.")}</p>
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5 text-[12px]">
        <dt className="text-(--text-muted)">{t("Version")}</dt>
        <dd className="text-(--text-primary)" data-testid="about-version">{webVersion}</dd>
        <dt className="text-(--text-muted)">{t("Running as")}</dt>
        <dd className="text-(--text-primary)">{t(runtimeLabel())}</dd>
        <dt className="text-(--text-muted)">{t("Licence")}</dt>
        <dd className="text-(--text-primary)">
          <a className="underline decoration-fg-muted underline-offset-2 hover:text-accent" href={LICENSE_URL} target="_blank" rel="noopener noreferrer">
            MIT
          </a>
        </dd>
      </dl>
    </Modal>
  );
}
