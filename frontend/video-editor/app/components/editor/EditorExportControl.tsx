// @ts-nocheck
import type { CSSProperties } from "react";
import { Button } from "antd";

import { Check, X } from "lucide-react";
import type { ExportRunnerState } from "../../services/export-runner";
import { EditorHeaderIcon } from "./EditorHeaderIcon";
import { useT } from "@openreel/i18n/react";

export function EditorExportControl({ state, disabled, style, onOpen, onCancel, onDismissError }: {
  state: ExportRunnerState;
  disabled: boolean;
  style?: CSSProperties;
  onOpen: () => void;
  onCancel: () => void;
  onDismissError: () => void;
}) {
  const t = useT();
  const status = state.isExporting ? "exporting" : state.error ? "error" : state.complete ? "complete" : "idle";
  const title = status === "error" ? state.error!
    : status === "exporting" ? `Cancel export (${Math.round(state.progress)}%)`
      : status === "complete" ? "Export saved"
        : disabled ? "Add media or text to the timeline to export" : "Choose export settings";
  return <Button type="primary"
    htmlType="button"
    className="workspace-export"
    data-editor-export-control=""
    data-export-state={status}
    style={style}
    title={title}
    aria-label={status === "exporting" ? t("Cancel export") : status === "error" ? t("Dismiss export error") : undefined}
    disabled={status === "complete" || (status === "idle" && disabled)}
    onClick={status === "exporting" ? onCancel : status === "error" ? onDismissError : onOpen}
  >
    {status === "idle" ? <div className="flex items-center gap-1"><EditorHeaderIcon kind="export" />{t("Export")}</div>
      : status === "exporting" ? <div className="flex items-center gap-1"><span className="tabular-nums">{Math.round(state.progress)}%</span><X className="editor-export-state-icon" /></div>
        : status === "error" ? <div className="flex items-center gap-1"><span className="min-w-0 truncate">{state.error}</span><X className="editor-export-state-icon" /></div>
          : <div className="flex items-center gap-1"><Check className="editor-export-state-icon" />{t("Saved!")}</div>}
  </Button>;
}
