// @ts-nocheck
import React from "react";
import { useT } from "@openreel/i18n/react";
import { Button, Modal } from "antd";


interface WhichProjectDialogProps {
  /** How many caption files are waiting for a project. */
  fileCount: number;
  onChoose: () => void;
  onCancel: () => void;
}

/**
 * Shown when the operating system opens caption files with OpenReel and no project is open: the files need a
 * project to go into, so the user picks one (the project file picker opens) or backs out. Loaded on demand by
 * `askWhichProject` in services/open-files.ts, never at startup.
 */
export const WhichProjectDialog: React.FC<WhichProjectDialogProps> = ({ fileCount, onChoose, onCancel }) => {
  const t = useT();
  return (
    <Modal
  open={true}
  onCancel={() => ((open) => (open ? undefined : onCancel()))(false)}
  footer={null}
  title={null}
  width={448}
  destroyOnHidden
  className="max-w-md"
  open
>
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className="m-0 text-lg font-semibold">{t("Which project?")}</h3>
          <p className="m-0 text-sm text-(--text-primary)-2">
            {t("No project is open. Choose the project to import {target} into.", {
              target:
                fileCount === 1
                  ? t("this caption file")
                  : t("these {count} caption files", { count: fileCount }),
            })}
          </p>
        </div>
        <div className="mt-4 flex flex-row justify-end gap-2">
          <Button type="text" onClick={onCancel} data-testid="which-project-cancel">
            {t("Cancel")}
          </Button>
          <Button type="primary" onClick={onChoose} data-testid="which-project-choose" autoFocus>
            {t("Choose project…")}
          </Button>
        </div>
      </Modal>
  );
};
