// @ts-nocheck
import {
  BROADCAST_AUDIO_TRACK_OPTIONS,
  isBroadcastCodec,
  normalizeStartTimecode,
  type BroadcastDeliverySettings,
  type VideoExportSettings,
} from "@openreel/core";
import { Input, Select } from "antd";

import { useT } from "@openreel/i18n/react";

interface ExportBroadcastOptionsProps {
  settings: VideoExportSettings;
  onChange: (settings: VideoExportSettings) => void;
  isDesktop: boolean;
  /** The sequence's start timecode; the field falls back to it. */
  sequenceStartTimecode?: string;
}

/** Drops the broadcast block when every field is back at its default. */
function withBroadcast(settings: VideoExportSettings, patch: Partial<BroadcastDeliverySettings>): VideoExportSettings {
  const next: BroadcastDeliverySettings = { ...settings.broadcast, ...patch };
  for (const key of Object.keys(next) as (keyof BroadcastDeliverySettings)[]) {
    if (next[key] === undefined || next[key] === "") delete next[key];
  }
  if (next.audioTracks === undefined) delete next.extraTracks;
  return { ...settings, broadcast: Object.keys(next).length ? next : undefined };
}

/**
 * Broadcast delivery controls of the Export dialog: picture scan (1080i), MXF OP1a / OP-Atom, mono audio
 * tracks and the file's start timecode. The ffmpeg sidecar writes them, so the web build shows what is
 * missing instead of the controls.
 */
export function ExportBroadcastOptions({ settings, onChange, isDesktop, sequenceStartTimecode }: ExportBroadcastOptionsProps) {
  const t = useT();
  if (settings.format !== "mxf" && settings.format !== "mov") return null;
  if (!isDesktop) {
    return (
      <div className="col-span-2 space-y-1 rounded-md border border-border bg-bg-2 px-3 py-2" data-testid="export-broadcast-web-note">
        <p className="text-[11px] font-medium text-(--text-primary)-2">{t("Broadcast delivery needs the desktop app")}</p>
        <p className="text-[10px] leading-snug text-(--text-primary)-3">
          {t("XDCAM HD422 and AVC-Intra 100 in MXF OP1a, MXF OP-Atom, per-channel mono audio tracks and a start timecode are written by the OpenReel desktop app. In the browser, export H.264 / MP4.")}
        </p>
      </div>
    );
  }
  const broadcast = settings.broadcast ?? {};
  const broadcastCodec = isBroadcastCodec(settings.codec);
  const tracks = broadcast.audioTracks;
  const timecode = broadcast.startTimecode ?? "";
  const timecodeInvalid = timecode !== "" && !normalizeStartTimecode(timecode, settings.frameRate);
  return (
    <div className="col-span-2 grid grid-cols-2 gap-4 rounded-md border border-border bg-bg-2 p-3" data-testid="export-broadcast-options">
      <p className="col-span-2 text-[11px] font-medium text-(--text-primary)-2">{t("Broadcast delivery")}</p>

      {broadcastCodec && (
        <div className="space-y-1.5">
          <label htmlFor="export-scan" className="text-[11px] text-(--text-primary)-2">{t("Scan")}</label>
          <Select
  value={broadcast.scan ?? "progressive"}
  onChange={(value) => onChange(withBroadcast(settings, { scan: value === "interlaced-tff" ? "interlaced-tff" : undefined }))}
  id="export-scan"
  aria-label={t("Scan")}
  className="h-8 w-full text-xs"
  options={[
    ({ value: "progressive", className: "text-xs", label: t("Progressive") }),
    ({ value: "interlaced-tff", disabled: settings.height !== 1080, className: "text-xs", label: t("Interlaced, top field first (1080i)") })
  ]}
/>
        </div>
      )}

      {settings.format === "mxf" && (
        <div className="space-y-1.5">
          <label htmlFor="export-mxf-pattern" className="text-[11px] text-(--text-primary)-2">{t("MXF wrapper")}</label>
          <Select
  value={broadcast.mxfPattern ?? "op1a"}
  onChange={(value) => onChange(withBroadcast(settings, { mxfPattern: value === "opatom" ? "opatom" : undefined }))}
  id="export-mxf-pattern"
  aria-label={t("MXF wrapper")}
  className="h-8 w-full text-xs"
  options={[
    ({ value: "op1a", className: "text-xs", label: t("OP1a (one file)") }),
    ({ value: "opatom", className: "text-xs", label: t("OP-Atom (one file per track)") })
  ]}
/>
          {broadcast.mxfPattern === "opatom" && (
            <p className="text-[10px] leading-snug text-(--text-primary)-3" data-testid="export-opatom-note">
              {t("Writes name_V01.mxf for the picture and name_A01.mxf, name_A02.mxf... for each mono audio track beside the chosen file name.")}
            </p>
          )}
        </div>
      )}

      <div className="space-y-1.5">
        <label htmlFor="export-audio-tracks" className="text-[11px] text-(--text-primary)-2">{t("Audio tracks")}</label>
        <Select
  value={tracks === undefined ? "stereo" : String(tracks)}
  onChange={(value) => onChange(withBroadcast(settings, { audioTracks: value === "stereo" ? undefined : Number(value) }))}
  id="export-audio-tracks"
  aria-label={t("Audio tracks")}
  className="h-8 w-full text-xs"
  options={[
    ({ value: "stereo", className: "text-xs", label: t("Stereo mix (one 2-channel track)") }),
    ...(BROADCAST_AUDIO_TRACK_OPTIONS.map((count) => (
              ({ value: String(count), className: "text-xs", label: <>{count}{t("mono tracks")}</> })
            )))
  ]}
/>
      </div>

      {tracks !== undefined && tracks > 2 && (
        <div className="space-y-1.5">
          <label htmlFor="export-extra-tracks" className="text-[11px] text-(--text-primary)-2">{t("Tracks 3-")}{tracks}</label>
          <Select
  value={broadcast.extraTracks ?? "silence"}
  onChange={(value) => onChange(withBroadcast(settings, { extraTracks: value === "stems" ? "stems" : undefined }))}
  id="export-extra-tracks"
  aria-label={t("Extra audio tracks")}
  className="h-8 w-full text-xs"
  options={[
    ({ value: "silence", className: "text-xs", label: t("Silence") }),
    ({ value: "stems", className: "text-xs", label: t("Stems (Dialogue, Music, FX, Ambience)") })
  ]}
/>
        </div>
      )}
      {tracks !== undefined && (
        <p className="col-span-2 -mt-2 text-[10px] leading-snug text-(--text-primary)-3" data-testid="export-audio-tracks-note">
          {t("Tracks 1 and 2 carry the stereo mix (left, right).")}{" "}
          {tracks > 2 ? (broadcast.extraTracks === "stems" ? t("Following tracks carry the mono Essential Sound stems, in that order.") : t("The remaining tracks are silent.")) : ""}
        </p>
      )}

      <div className="space-y-1.5">
        <label htmlFor="export-start-timecode" className="text-[11px] text-(--text-primary)-2">{t("Start timecode")}</label>
        <Input
          id="export-start-timecode"
          aria-label={t("Start timecode")}
          aria-invalid={timecodeInvalid}
          spellCheck={false}
          placeholder={sequenceStartTimecode ?? "00:00:00:00"}
          value={timecode}
          onChange={(event) => onChange(withBroadcast(settings, { startTimecode: event.currentTarget.value.trim() || undefined }))}
          className="h-8 w-full font-mono text-xs"
        />
        <p className="text-[10px] leading-snug text-(--text-primary)-3">
          {timecodeInvalid
            ? t("Use HH:MM:SS:FF (a semicolon before the frames for drop frame).")
            : sequenceStartTimecode
              ? t("Blank uses the sequence start timecode.")
              : t("Blank writes none. Set the sequence start in the Preview menu.")}
        </p>
      </div>
    </div>
  );
}
