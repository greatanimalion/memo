// @ts-nocheck
import React from "react";
import { Button, Checkbox, Input, Modal, Select } from "antd";

import type { AssemblyMethod, AssemblyOrder } from "@openreel/core";
import { toast } from "../../../stores/notification-store";
import {
  DEFAULT_ASSEMBLY_REQUEST,
  automateToSequence,
  defaultTransitionLabel,
  getAssemblySelection,
  previewAssembly,
  type AssemblyRequest,
} from "../../../services/assembly-commands";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";

const field = "h-7 w-full text-xs";

/**
 * Automate to Sequence (Premiere): the Project panel selection, laid end to end from the playhead as one undo step.
 * Ordering, insert/overwrite, still length, the default video / audio transition and which streams to ignore.
 */
export const AutomateToSequenceDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const t = useT();
  const [request, setRequest] = React.useState<AssemblyRequest>(DEFAULT_ASSEMBLY_REQUEST);
  const [still, setStill] = React.useState(String(DEFAULT_ASSEMBLY_REQUEST.stillDuration));
  const selected = React.useMemo(() => getAssemblySelection(), []);
  const transition = React.useMemo(() => defaultTransitionLabel(), []);
  const stillValue = Number(still);
  const effective: AssemblyRequest = { ...request, stillDuration: stillValue };
  const preview = React.useMemo(() => (stillValue > 0 ? previewAssembly(effective) : null), [effective.order, effective.method, effective.videoTransition, effective.audioTransition, effective.ignoreAudio, effective.ignoreVideo, stillValue]); // eslint-disable-line react-hooks/exhaustive-deps
  const set = <K extends keyof AssemblyRequest>(key: K, value: AssemblyRequest[K]) => setRequest((current) => ({ ...current, [key]: value }));
  const blocked = !(stillValue > 0) ? "Enter a still clip duration longer than zero." : preview && !preview.ok ? preview.message : null;

  const apply = () => {
    if (blocked) return;
    const outcome = automateToSequence(effective);
    if (outcome.success) {
      toast.success(translateNow("Automate to Sequence"), outcome.message ?? translateNow("Done"));
      onClose();
    } else {
      toast.warning(translateNow("Automate to Sequence"), outcome.message ?? translateNow("Nothing was placed."));
    }
  };

  return (
    <Modal
      open
      onCancel={onClose}
      footer={null}
      title={null}
      width={420}
      destroyOnHidden
      className="max-w-[420px] border-border bg-bg-1 text-(--text-primary)"
    >
      <div className="mb-4 flex flex-col space-y-1.5 text-left">
        <h3 className="m-0 text-lg font-semibold">{t("Automate to Sequence")}</h3>
        <p className="m-0 text-sm text-(--text-primary)-2">
          {selected.length} {t("item")}{selected.length === 1 ? "" : "s"} {t("selected. Clips are placed one after another from the playhead.")}
        </p>
      </div>
      <div className="grid grid-cols-[120px_minmax(0,1fr)] items-center gap-x-3 gap-y-2 text-xs">
        <label htmlFor="assembly-order" className="text-(--text-primary)-3">{t("Ordering")}</label>
        <Select
          id="assembly-order"
          data-testid="assembly-order"
          className={field}
          value={request.order}
          onChange={(value) => set("order", value as AssemblyOrder)}
          options={[
            { value: "selection", label: t("Selection order") },
            { value: "name", label: t("Sort order (name)") },
            { value: "date", label: t("Date imported") },
          ]}
        />
        <span className="text-(--text-primary)-3">{t("Placement")}</span>
        <span>{t("Sequentially at playhead")}</span>
        <label htmlFor="assembly-method" className="text-(--text-primary)-3">{t("Method")}</label>
        <Select
          id="assembly-method"
          data-testid="assembly-method"
          className={field}
          value={request.method}
          onChange={(value) => set("method", value as AssemblyMethod)}
          options={[
            { value: "insert", label: t("Insert edit") },
            { value: "overwrite", label: t("Overwrite edit") },
          ]}
        />
        <label htmlFor="assembly-still" className="text-(--text-primary)-3">{t("Still clip duration")}</label>
        <span className={row}>
          <Input
            id="assembly-still"
            data-testid="assembly-still"
            type="number"
            min={0.1}
            step={0.5}
            className="h-7 w-20 text-xs"
            value={still}
            onChange={(event) => setStill(event.target.value)}
          />
          {t("seconds")}
        </span>
      </div>
      <fieldset className="mt-2 space-y-1.5" aria-label={t("Options")}>
        <Checkbox className="text-xs" data-testid="assembly-video-transition" checked={request.videoTransition} onChange={(event) => set("videoTransition", event.target.checked)}>
          {t("Apply default video transition (")}{transition})
        </Checkbox>
        <Checkbox className="text-xs" data-testid="assembly-audio-transition" checked={request.audioTransition} onChange={(event) => set("audioTransition", event.target.checked)}>
          {t("Apply default audio transition (fade at each cut)")}
        </Checkbox>
        <Checkbox className="text-xs" data-testid="assembly-ignore-audio" checked={request.ignoreAudio} onChange={(event) => set("ignoreAudio", event.target.checked)}>
          {t("Ignore audio")}
        </Checkbox>
        <Checkbox className="text-xs" data-testid="assembly-ignore-video" checked={request.ignoreVideo} onChange={(event) => set("ignoreVideo", event.target.checked)}>
          {t("Ignore video")}
        </Checkbox>
      </fieldset>
      <p className="min-h-4 text-[11px] text-(--text-primary)-3" data-testid="assembly-summary" role="status">
        {blocked ?? (preview?.ok && <>
          {preview.placed.length === 1 ? t("1 clip") : t("{count} clips", { count: preview.placed.length })}
          {", "}{(preview.end - preview.start).toFixed(1)}s
          {preview.skipped.length > 0 && t(", {count} skipped", { count: preview.skipped.length })}
        </>)}
      </p>
      <div className="mt-4 flex flex-row justify-end gap-2">
        <Button type="default" onClick={onClose}>{t("Cancel")}</Button>
        <Button type="primary" data-testid="assembly-apply" disabled={Boolean(blocked)} onClick={apply}>OK</Button>
      </div>
    </Modal>
  );
};
