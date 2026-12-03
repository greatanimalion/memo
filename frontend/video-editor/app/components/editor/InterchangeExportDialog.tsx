// @ts-nocheck
import { useMemo, useState } from "react";
import { Button, Select, Modal } from "antd";

import { AAF_DECISION } from "@openreel/core/interchange/aaf-decision";
import type { InterchangeFormat } from "@openreel/core/interchange/index";
import { sequenceContentDuration } from "@openreel/core";
import { useProjectStore } from "../../stores/project-store";
import { readSequences } from "../../services/sequence-commands";
import {
  EXPORT_LABELS,
  exportTimelineInterchange,
  useInterchangeExportPickerStore,
} from "../../services/timeline-interchange";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";

const FORMATS: { id: InterchangeFormat; hint: string }[] = [
  { id: "xmeml", hint: "Premiere Pro, DaVinci Resolve. Nested sequences stay nested; multicam cuts carry a multiclip." },
  { id: "fcpxml", hint: "Final Cut Pro. Nests become compound clips; multicam cuts become mc-clips." },
  { id: "edl", hint: "CMX3600, one file per video track. Nests are flattened and reported." },
  { id: "otio", hint: "OpenTimelineIO. Nested sequences stay nested (stacks)." },
  { id: "aaf", hint: "Avid Media Composer, Premiere Pro, DaVinci Resolve. Edit only: media is linked by path, never embedded; nests are flattened." },
];

const formatDuration = (seconds: number): string => {
  const whole = Math.round(seconds);
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, "0")}`;
};

/** File > Export timeline > Choose sequence: export ANY sequence, not just the active one. */
export function InterchangeExportDialog() {
  const t = useT();
  const open = useInterchangeExportPickerStore((s) => s.open);
  const includeMarkers = useInterchangeExportPickerStore((s) => s.includeMarkers);
  const setIncludeMarkers = useInterchangeExportPickerStore((s) => s.setIncludeMarkers);
  const setOpen = useInterchangeExportPickerStore((s) => s.setOpen);
  const project = useProjectStore((s) => s.project);
  const [format, setFormat] = useState<InterchangeFormat>("xmeml");
  const [chosen, setChosen] = useState<string | null>(null);
  const listing = useMemo(() => (open ? readSequences(project) : null), [open, project]);
  if (!open || !listing) return null;
  const sequenceId = chosen && listing.sequences.some((s) => s.id === chosen) ? chosen : listing.activeId;
  const close = () => {
    setOpen(false);
    setChosen(null);
  };
  const confirm = () => {
    exportTimelineInterchange(format, sequenceId);
    close();
  };
  return (
    <Modal
      open={true}
      onCancel={() => ((next) => !next && close())(false)}
      footer={null}
      title={null}
      width={480}
      destroyOnHidden
      className="flex max-h-[90dvh] w-[calc(100vw-32px)] max-w-120 flex-col gap-0 overflow-hidden border-border bg-bg-1 p-0 text-(--text-primary)"
    >
      <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "border-b border-border px-5 py-4 text-left")}>
        <h3 className={cn("m-0 text-lg font-semibold", "text-[15px] font-semibold text-(--text-primary)")}>{t("Export timeline")}</h3>
        <p className={cn("m-0 text-sm text-(--text-primary)-2", "text-[12px] text-(--text-primary)-muted")} id="interchange-picker-desc">
          {t("Pick any sequence, open or not, and a format.")}
        </p>
      </div>
      <div className="min-h-0 space-y-4 overflow-y-auto p-5 text-[13px]">
        <div className="space-y-1.5">
          <span id="interchange-sequence-label" className="font-medium">{t("Sequence")}</span>
          <Select
            value={sequenceId}
            onChange={setChosen}
            aria-labelledby="interchange-sequence-label"
            data-testid="interchange-sequence-select"
            className="h-8 w-full bg-bg-2 px-2 text-[12px]"
            options={[
              ...(listing.sequences.map((sequence) => (
                ({ value: sequence.id, label: <>{sequence.name}{sequence.id === listing.activeId ? t(" (active)") : ""}· {formatDuration(sequenceContentDuration(sequence.timeline))}</> })
              )))
            ]}
          />
        </div>
        <fieldset className="space-y-2">
          <legend className="mb-1 font-medium">{t("Format")}</legend>
          {FORMATS.map((f) => (
            <label key={f.id} className="flex cursor-pointer items-start gap-2">
              <input
                type="radio"
                name="interchange-format"
                checked={format === f.id}
                onChange={() => setFormat(f.id)}
                className="mt-1"
                data-testid={`interchange-format-${f.id}`}
              />
              <span>
                {EXPORT_LABELS[f.id]}
                <span className="block text-[12px] text-(--text-primary)-muted">{f.hint}</span>
              </span>
            </label>
          ))}
        </fieldset>
        <label className="flex cursor-pointer items-center gap-2">
          <input
            type="checkbox"
            checked={includeMarkers}
            onChange={(event) => setIncludeMarkers(event.target.checked)}
            data-testid="interchange-include-markers"
          />
          <span>
            {t("Include markers")}
            <span className="block text-[12px] text-(--text-primary)-muted">
              {t("Names, comments and range lengths where the format has a place for them.")}
            </span>
          </span>
        </label>
        <p className="text-[12px] text-(--text-primary)-muted" data-testid="interchange-verification-note">
          {t("Tested against OpenReel's own importer and spec validators; round-trip in other NLEs not yet verified.")}
        </p>
        <p className="rounded-md border border-border bg-bg-2 p-3 text-[12px] text-(--text-primary)-muted" data-testid="interchange-aaf-note">
          <span className="font-medium text-(--text-primary)">AAF: </span>
          {AAF_DECISION.summary} {t("It carries clips, speed, dissolves, levels and markers, but not effects, nested sequences or embedded media.")}
        </p>
      </div>
      <div className={cn("mt-4 flex flex-row justify-end gap-2", "border-t border-border px-5 py-3")}>
        <Button type="text" onClick={close}>
          {t("Cancel")}
        </Button>
        <Button type="primary" onClick={confirm} data-testid="interchange-export-confirm">
          {t("Export")}
        </Button>
      </div>
    </Modal>
  );
}
