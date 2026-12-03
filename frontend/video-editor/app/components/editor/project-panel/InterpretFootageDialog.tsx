// @ts-nocheck
import React from "react";
import { Button, Checkbox, Input, Modal, Radio, Select } from "antd";

import {
  FOOTAGE_COLOR_PRESETS,
  CAMERA_FOOTAGE_COLOR_PRESETS,
  cameraPresetOf,
  PIXEL_ASPECT_PRESETS,
  FIELD_ORDERS,
  DEINTERLACE_MODES,
  effectivePixelAspect,
  effectiveFieldOrder,
  effectiveDeinterlace,
  interpretedDisplaySize,
  type FieldOrder,
  type DeinterlaceMode,
  validateInterpretation,
  DEFAULT_SOURCE_COLOR,
  describeSourceColor,
  effectiveSourceColor,
  inputSpaceForItem,
  isHdrTransfer,
  mapOcioColorSpaces,
  OcioConfigError,
  parseOcioConfig,
  type FootageColorPreset,
  type MediaItem,
  type OcioMapping,
} from "@openreel/core";
import { useProjectStore } from "../../../stores/project-store";
import { applyFootageInterpretation, runOrganize } from "../../../services/project-panel-commands";
import { actionTargetIds } from "./ProjectPanelMenus";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";

/**
 * Media info for colour plus "Interpret footage": what the file's tags say,
 * what the editor treats the pixels as, and a one-step undoable override.
 */
export const InterpretFootageDialog: React.FC<{ media: MediaItem; onClose: () => void }> = ({ media, onClose }) => {
  const t = useT();
  const [choice, setChoice] = React.useState<FootageColorPreset | "tagged">(media.colorInterpretation ?? "tagged");
  const detected = media.metadata.sourceColor;
  const effective = effectiveSourceColor({ ...media, colorInterpretation: choice === "tagged" ? undefined : choice });
  const willTransform = inputSpaceForItem({ ...media, colorInterpretation: choice === "tagged" ? undefined : choice }) !== null;
  const hdr = isHdrTransfer(effective);
  const cameraLog = cameraPresetOf(choice === "tagged" ? undefined : choice);
  const acesMode = useProjectStore((s) => s.project.settings.colorManagement === "aces");
  const ocioMode = useProjectStore((s) => s.project.settings.colorManagement === "ocio");
  // OCIO config import: a transient mapping of the config's colour spaces onto the built-in presets.
  const [ocio, setOcio] = React.useState<{ fileName: string; mapping: OcioMapping } | null>(null);
  const [ocioError, setOcioError] = React.useState<string | null>(null);
  const importOcio = async (file: File | undefined) => {
    if (!file) return;
    try {
      const mapping = mapOcioColorSpaces(parseOcioConfig(await file.text()));
      setOcio({ fileName: file.name, mapping });
      setOcioError(null);
    } catch (error) {
      setOcio(null);
      setOcioError(error instanceof OcioConfigError ? error.message : "The file could not be read as an OCIO config.");
    }
  };

  const isVideo = media.type === "video";
  const [fps, setFps] = React.useState(String(media.interpretation?.frameRate ?? media.metadata.frameRate ?? ""));
  const [retime, setRetime] = React.useState(true);
  const initialFps = String(media.interpretation?.frameRate ?? media.metadata.frameRate ?? "");
  const fpsEdited = fps !== initialFps;
  const draftError = isVideo && fpsEdited ? validateInterpretation({ frameRate: Number(fps) }) : null;

  const initialPar = effectivePixelAspect(media);
  const initialField = effectiveFieldOrder(media);
  const initialDeinterlace = effectiveDeinterlace(media);
  const initialParText = String(Number(initialPar.toFixed(4)));
  const [par, setPar] = React.useState(initialParText);
  // A preset's exact ratio (4/3, 10/11, ...); typing clears it so the typed number is what applies.
  const [parExact, setParExact] = React.useState<number | null>(null);
  const [field, setField] = React.useState<FieldOrder>(initialField);
  const [deinterlace, setDeinterlace] = React.useState<DeinterlaceMode>(initialDeinterlace);
  // Compared as text against the rounded initial value: an untouched dialog must not write a rounded override.
  const parEdited = par !== initialParText;
  const parValue = parExact ?? Number(par);
  const parError = isVideo && parEdited ? validateInterpretation({ pixelAspectRatio: parValue }) : null;
  const display = interpretedDisplaySize({ metadata: media.metadata, interpretation: { pixelAspectRatio: parValue > 0 ? parValue : 1 } });
  const detectedPar = media.metadata.pixelAspectRatio;

  const apply = () => {
    if (draftError || parError) return;
    const ids = actionTargetIds(media.id);
    onClose();
    // One organize action = one undo step. Only what was edited is sent; other selected items keep their overrides.
    void runOrganize(
      "Interpret footage",
      applyFootageInterpretation(ids, {
        ...(isVideo && fpsEdited ? { frameRate: Number(fps) } : {}),
        ...(isVideo && parEdited ? { pixelAspectRatio: parValue } : {}),
        ...(isVideo && field !== initialField ? { fieldOrder: field } : {}),
        ...(isVideo && deinterlace !== initialDeinterlace ? { deinterlace } : {}),
        ...(choice !== (media.colorInterpretation ?? "tagged") ? { color: choice === "tagged" ? null : choice } : {}),
        retimeClips: retime,
      }),
    );
  };

  return (
    <Modal
      open
      onCancel={onClose}
      footer={null}
      title={null}
      width={440}
      destroyOnHidden
      className="max-h-[calc(100vh-2rem)] max-w-[440px] overflow-y-auto overflow-x-hidden border-border bg-bg-1 text-(--text-primary)"
    >
      <div className="mb-4 flex flex-col space-y-1.5 text-left">
        <h3 className="m-0 text-lg font-semibold">{t("Interpret footage")}</h3>
        <p className={cn("m-0 text-sm text-(--text-primary)-2", "truncate")}>{media.name}</p>
      </div>
      <dl className="grid grid-cols-[110px_minmax(0,1fr)] gap-x-3 gap-y-1 text-xs" data-testid="media-color-info">
        <dt className="text-(--text-primary)-3">{t("Tagged as")}</dt>
        <dd data-testid="media-color-detected">{detected ? describeSourceColor(detected) : t("{value} - no colour tags", { value: String(describeSourceColor(DEFAULT_SOURCE_COLOR)) })}</dd>
        <dt className="text-(--text-primary)-3">{t("Treated as")}</dt>
        <dd data-testid="media-color-effective">{describeSourceColor(effective)}</dd>
        <dt className="text-(--text-primary)-3">{t("Input transform")}</dt>
        <dd data-testid="media-color-transform">
          {ocioMode
            ? t("OpenColorIO: the clip's OCIO input colour space (Color tab) or the project's default, then the config's looks and view; Interpret footage does not apply")
            : acesMode
              ? t("ACES input transform (IDT) to ACEScg, then the ACES output transform, identical in preview and export")
              : willTransform
                ? hdr
                  ? t("HDR to SDR working image (tone-mapped), identical in preview and export")
                  : cameraLog
                    ? t("Camera log to Rec.709 (built-in formula, highlights rolled off), identical in preview and export")
                    : t("Gamut converted to Rec.709, identical in preview and export")
                : t("None: pixels are used as decoded")}
        </dd>
      </dl>
      <fieldset className="mt-2 space-y-1" aria-label={t("Interpret footage as")}>
        <Radio.Group className="flex flex-col gap-1" value={choice} onChange={(event) => setChoice(event.target.value)}>
          <Radio value="tagged" className="text-xs" data-testid="interpret-tagged">
            {t("As tagged")}{detected ? ` (${describeSourceColor(detected)})` : t(" (Rec.709)")}
          </Radio>
          {FOOTAGE_COLOR_PRESETS.filter((preset) => !preset.camera).map((preset) => (
            <Radio key={preset.id} value={preset.id} className="text-xs" data-testid={`interpret-${preset.id}`}>
              {t(preset.label)}
            </Radio>
          ))}
        </Radio.Group>
      </fieldset>
      <div className="mt-2 grid grid-cols-[110px_minmax(0,1fr)] items-center gap-x-3 gap-y-2 text-xs">
        <label htmlFor="interpret-camera" className="text-(--text-primary)-3">{t("Camera input (log)")}</label>
        <Select
          id="interpret-camera"
          value={cameraLog ? choice : undefined}
          onChange={(value) => value && setChoice(value as typeof choice)}
          placeholder={t("None (use the option above)")}
          allowClear
          onClear={() => setChoice("tagged")}
          className="h-7 w-full text-xs"
          data-testid="interpret-camera-select"
          options={Array.from(new Set(CAMERA_FOOTAGE_COLOR_PRESETS.map((preset) => preset.camera?.maker ?? ""))).map((maker) => ({
            label: maker,
            options: CAMERA_FOOTAGE_COLOR_PRESETS.filter((preset) => (preset.camera?.maker ?? "") === maker).map((preset) => ({
              value: preset.id,
              label: t(preset.label),
            })),
          }))}
        />
      </div>
      <div className="space-y-1 text-xs" data-testid="interpret-ocio">
        <div className="grid grid-cols-[110px_minmax(0,1fr)] items-center gap-x-3">
          <label htmlFor="interpret-ocio-file" className="text-(--text-primary)-3">{t("OCIO config")}</label>
          <input
            id="interpret-ocio-file"
            type="file"
            accept=".ocio,.yaml,.yml,text/plain"
            onChange={(e) => { void importOcio(e.target.files?.[0]); e.target.value = ""; }}
            className="min-w-0 text-[11px]"
            data-testid="interpret-ocio-file"
          />
        </div>
        {ocioError && <p className="text-[10px] text-red-400" data-testid="interpret-ocio-error">{ocioError}</p>}
        {ocio && (
          <div className="space-y-1" data-testid="interpret-ocio-result">
            <div className="grid grid-cols-[110px_minmax(0,1fr)] items-center gap-x-3">
              <label htmlFor="interpret-ocio-space" className="text-(--text-primary)-3">{t("Colour space")}</label>
              <Select
                id="interpret-ocio-space"
                value={undefined}
                onChange={(value) => setChoice(value as FootageColorPreset)}
                placeholder={`${ocio.mapping.supported.length} ${t("supported of")} ${ocio.mapping.supported.length + ocio.mapping.unsupported.length} ${t("in")} ${ocio.fileName}`}
                className="h-7 w-full text-xs"
                data-testid="interpret-ocio-select"
                options={ocio.mapping.supported.map((space) => ({
                  value: space.preset,
                  label: `${space.name} → ${FOOTAGE_COLOR_PRESETS.find((p) => p.id === space.preset)?.label ?? space.preset}`,
                }))}
              />
            </div>
            {ocio.mapping.unsupported.length > 0 && (
              <details className="text-[10px] leading-snug text-(--text-primary)-3" data-testid="interpret-ocio-unsupported">
                <summary className="cursor-pointer">{ocio.mapping.unsupported.length} {t("colour spaces are not supported")}</summary>
                <ul className="mt-1 space-y-0.5">
                  {ocio.mapping.unsupported.map((space) => (
                    <li key={space.name}><span className="text-(--text-primary)-2">{space.name}</span>: {space.reason}</li>
                  ))}
                </ul>
              </details>
            )}
          </div>
        )}
        <p className="text-[10px] leading-snug text-(--text-primary)-3">
          {t("Reads the colour space list of an .ocio file and applies the matching built-in preset. The config's own transforms and LUTs are not run.")}
        </p>
      </div>
      {isVideo && (
        <div className="mt-2 grid grid-cols-[110px_minmax(0,1fr)] items-center gap-x-3 gap-y-2 text-xs" data-testid="interpret-timing">
          <label htmlFor="interpret-fps" className="text-(--text-primary)-3">{t("Frame rate")}</label>
          <Input
            id="interpret-fps"
            type="number"
            min={1}
            max={240}
            step="any"
            value={fps}
            onChange={(event) => setFps(event.target.value)}
            className="h-7 text-xs"
            data-testid="interpret-fps"
          />
          {draftError && <p className="col-span-2 text-[10px] text-status-error" data-testid="interpret-error">{draftError}</p>}
          <label htmlFor="interpret-par" className="text-(--text-primary)-3">{t("Pixel aspect")}</label>
          <div className="flex min-w-0 items-center gap-2">
            <Select
              aria-label={t("Pixel aspect preset")}
              value={PIXEL_ASPECT_PRESETS.find((p) => Math.abs(p.value - Number(par)) < 1e-3)?.id ?? ""}
              onChange={(value) => {
                const preset = PIXEL_ASPECT_PRESETS.find((p) => p.id === value);
                if (preset) {
                  setPar(String(Number(preset.value.toFixed(4))));
                  setParExact(preset.value);
                }
              }}
              className="h-7 w-full text-xs"
              data-testid="interpret-par-preset"
              options={[
                { value: "", label: t("Custom") },
                ...PIXEL_ASPECT_PRESETS.map((p) => ({ value: p.id, label: t(p.label) })),
              ]}
            />
            <Input
              id="interpret-par"
              type="number"
              min={0.25}
              max={4}
              step="any"
              value={par}
              onChange={(event) => { setPar(event.target.value); setParExact(null); }}
              className="h-7 w-20 shrink-0 text-xs"
              data-testid="interpret-par"
            />
          </div>
          {parError && <p className="col-span-2 text-[10px] text-status-error" data-testid="interpret-par-error">{parError}</p>}
          <span className="text-(--text-primary)-3">{t("Display size")}</span>
          <span data-testid="interpret-display-size">
            {display.width} x {display.height}
            {detectedPar !== undefined ? t(" (file reports pixel aspect {value})", { value: String(Number(detectedPar.toFixed(4))) }) : ""}
          </span>
          <label htmlFor="interpret-field" className="text-(--text-primary)-3">{t("Field order")}</label>
          <Select
            id="interpret-field"
            value={field}
            onChange={(value) => setField(value as FieldOrder)}
            className="h-7 w-full text-xs"
            data-testid="interpret-field"
            options={FIELD_ORDERS.map((o) => ({
              value: o,
              label: o === "progressive" ? t("Progressive (none)") : o === "upper" ? t("Upper field first") : t("Lower field first"),
            }))}
          />
          <label htmlFor="interpret-deinterlace" className="text-(--text-primary)-3">{t("Deinterlace")}</label>
          <Select
            id="interpret-deinterlace"
            value={deinterlace}
            disabled={field === "progressive"}
            onChange={(value) => setDeinterlace(value as DeinterlaceMode)}
            className="h-7 w-full text-xs"
            data-testid="interpret-deinterlace"
            options={DEINTERLACE_MODES.map((m) => ({
              value: m,
              label: m === "none" ? t("None") : m === "blend" ? t("Blend") : t("Bob"),
            }))}
          />
          <Checkbox className="col-span-2 text-xs" checked={retime} onChange={(event) => setRetime(event.target.checked)} data-testid="interpret-retime">
            {t("Apply to clips already on the timeline")}
          </Checkbox>
          <p className="col-span-2 text-[10px] leading-snug text-(--text-primary)-3">
            {t("A frame rate override conforms the footage: it plays at the interpreted rate, so a 30 fps file read as 24 fps runs 25% longer. Clips of this footage are retimed and later clips on the same track move to follow. Pixel aspect ratio stretches the frame to its display shape; field order with Blend or Bob removes combing from interlaced footage. Both apply to preview, the Program monitor, scopes and export.")}
          </p>
        </div>
      )}
      <p className="text-[10px] leading-snug text-(--text-primary)-3">
        {t("Use an override when a file is untagged or tagged wrongly (a flat, washed-out clip). On the web build the browser converts tagged HDR and wide-gamut files itself, so only an override changes them there; the desktop app decodes them through ffmpeg and applies the file's own tags.")}
      </p>
      <div className={cn("mt-4 flex flex-row justify-end gap-2", "sticky bottom-0 -mb-6 bg-bg-1 pb-6 pt-2")}>
        <Button type="default" onClick={onClose}>{t("Cancel")}</Button>
        <Button type="primary" onClick={apply} disabled={!!draftError || !!parError} data-testid="interpret-apply">{t("Apply")}</Button>
      </div>
    </Modal>
  );
};
