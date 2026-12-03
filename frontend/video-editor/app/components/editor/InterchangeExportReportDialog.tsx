// @ts-nocheck
import { useMemo } from "react";
import { Button, Modal } from "antd";

import type { ReportItem } from "@openreel/core/interchange/index";
import { toast } from "../../stores/notification-store";
import {
  formatExportReport,
  useInterchangeExportReportStore,
} from "../../services/timeline-interchange";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

interface FeatureGroup {
  readonly key: string;
  readonly feature: string;
  readonly severity: ReportItem["severity"];
  readonly items: ReportItem[];
}

function groupByFeature(items: readonly ReportItem[]): FeatureGroup[] {
  const groups = new Map<string, FeatureGroup>();
  for (const item of items) {
    const key = `${item.severity}:${item.feature}`;
    const group = groups.get(key) ?? { key, feature: item.feature, severity: item.severity, items: [] };
    group.items.push(item);
    groups.set(key, group);
  }
  return [...groups.values()];
}

/** Shown after an interchange export: every feature that was dropped or approximated, per clip. */
export function InterchangeExportReportDialog() {
  const t = useT();
  const view = useInterchangeExportReportStore((s) => s.view);
  const setView = useInterchangeExportReportStore((s) => s.setView);
  const groups = useMemo(() => (view ? groupByFeature(view.report.items) : []), [view]);
  if (!view) return null;
  const { report } = view;
  const copy = () => {
    void navigator.clipboard
      .writeText(formatExportReport(view))
      .then(() => toast.success(translateNow("Report copied")))
      .catch(() => toast.error(translateNow("Could not copy the report")));
  };
  return (
    <Modal
      open={true}
      onCancel={() => ((open) => !open && setView(null))(false)}
      footer={null}
      title={null}
      width={560}
      destroyOnHidden
      className="flex max-h-[90dvh] w-[calc(100vw-32px)] max-w-140 flex-col gap-0 overflow-hidden border-border bg-bg-1 p-0 text-(--text-primary)"
    >
      <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "border-b border-border px-5 py-4 text-left")}>
        <h3 className={cn("m-0 text-lg font-semibold", "text-[15px] font-semibold text-(--text-primary)")}>{t("Export report")}</h3>
        <p className={cn("m-0 text-sm text-(--text-primary)-2", "text-[12px] text-(--text-primary)-muted")} id="interchange-report-desc">
          {t(view.label)} · {view.filenames.join(", ")}
        </p>
      </div>
      <div className="min-h-0 space-y-3 overflow-y-auto p-5 text-[13px]">
        <p data-testid="interchange-report-summary">
          <span data-testid="report-dropped-count" className="font-medium">{report.dropped}</span> {t("dropped,")}{" "}
          <span data-testid="report-approximated-count" className="font-medium">{report.approximated}</span> approximated.
          <span className="block text-[12px] text-(--text-primary)-muted">
            {t("The file was saved. These parts of the project could not be carried into this format.")}
          </span>
        </p>
        <ul className="space-y-2">
          {groups.map((group) => (
            <li
              key={group.key}
              className="rounded-md border border-border bg-bg-2 p-3"
              data-testid="interchange-report-group"
              data-feature={group.feature}
              data-severity={group.severity}
            >
              <div className="flex items-baseline justify-between gap-3">
                <span className="font-medium">{group.feature}</span>
                <span className="shrink-0 text-[11px] uppercase tracking-wide text-(--text-primary)-muted">
                  {group.severity} · {group.items.length}
                </span>
              </div>
              <ul className="mt-2 space-y-1.5 text-[12px]">
                {group.items.map((item, i) => (
                  <li key={`${i}-${item.clipId ?? item.trackName ?? ""}`} data-testid="interchange-report-item">
                    {(item.trackName || item.clipName) && (
                      <span className="font-medium">
                        {[item.trackName, item.clipName].filter(Boolean).join(" / ")}
                      </span>
                    )}
                    <span className="block break-words text-(--text-primary)-muted">{item.detail}</span>
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
        {report.notes.length > 0 && (
          <ul className="space-y-1 text-[12px] text-(--text-primary)-muted" data-testid="interchange-report-notes">
            {report.notes.map((note) => (
              <li key={note}>{note}</li>
            ))}
          </ul>
        )}
      </div>
      <div className={cn("mt-4 flex flex-row justify-end gap-2", "border-t border-border px-5 py-3")}>
        <Button type="text" onClick={copy}>
          {t("Copy report")}
        </Button>
        <Button type="primary" onClick={() => setView(null)}>{t("Done")}</Button>
      </div>
    </Modal>
  );
}
