// @ts-nocheck
import { useRef } from "react";
import { Button, Modal, Popover } from "antd";

import type { VideoExportSettings } from "@openreel/core";
import type { ExportDeliveryMode } from "../../../services/export-runner";
import { getProjectPreview } from "../../../services/project-preview-cache";
import { useProjectStore } from "../../../stores/project-store";
import { MobileEditorIcon } from "./MobileEditorIcon";
import "./mobile-tools.css";
import "./mobile-export.css";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";

/** Keep the chosen aspect ratio and round to the even dimensions required by H.264. */
export function mobileExportResolution(width: number, height: number, shortEdge: number) {
  const scale = shortEdge / Math.min(width, height);
  return { width: Math.max(2, Math.round(width * scale / 2) * 2), height: Math.max(2, Math.round(height * scale / 2) * 2) };
}

function ratioLabel(width: number, height: number) {
  const standard = [[16, 9], [9, 16], [1, 1], [4, 5], [4, 3], [3, 4]];
  const ratio = standard.find(([w, h]) => Math.abs(width / height - w / h) < .003);
  return ratio ? ratio.join(":") : `${width}×${height}`;
}

const shares = [
  { label: "TikTok", glyph: "T", platform: "TikTok" },
  { label: "Reels", glyph: "R", platform: "Instagram" },
  { label: "Shorts", glyph: "S", platform: "YouTube" },
];

export function MobileExportSheet({ open, onOpenChange, settings, onSettingsChange, duration,
  onExport, onAdvanced, disabled, checking, error, adjustment, nativeEncoderRequired,
  fallbackAcknowledged, onAcknowledgeFallback, section, delivery, onAddToQueue,
}: {
  open: boolean; onOpenChange: (open: boolean) => void; settings: VideoExportSettings;
  onSettingsChange: (settings: Partial<VideoExportSettings>) => void; duration: number;
  onExport: () => void; onAdvanced: (platform?: string) => void; disabled: boolean;
  checking: boolean; error: string | null; adjustment: VideoExportSettings | null;
  nativeEncoderRequired: boolean; fallbackAcknowledged: boolean; onAcknowledgeFallback: () => void;
  section: "all" | "range"; delivery: ExportDeliveryMode;
  /** When set, a secondary "Add to queue" action sits under the primary export button. */
  onAddToQueue?: () => void;
}) {
  const t = useT();
  const contentRef = useRef<HTMLDivElement>(null);
  const project = useProjectStore(state => state.project);
  const preview = getProjectPreview(project.id, project.modifiedAt);
  const android = /Android/i.test(navigator.userAgent);
  const shortEdge = Math.min(settings.width, settings.height);
  const resolution = [720, 1080, 2160].find(value => Math.abs(shortEdge - value) <= 1);
  const seconds = Math.max(0, Number.isFinite(duration) ? duration : 0);
  const time = `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;
  // Both rates are kilobits per second. This is an estimate, not the final muxed file size.
  const bytes = ((settings.bitrate || 0) + (settings.audioSettings?.bitrate || 0)) * 1000 * seconds / 8;
  const size = bytes >= 1024 ** 3 ? `${(bytes / 1024 ** 3).toFixed(2)} GB` : `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return <Modal
  open={open}
  onCancel={() => onOpenChange(false)}
  footer={null}
  title={null}
  width={640}
  closable={false}
  destroyOnHidden
  className="mobile-editor-sheet mobile-export-sheet"
>
      <div className="mobile-sheet-grabber" aria-hidden><span/></div>
      <div className="mobile-sheet-heading"><h3 className="m-0 text-lg font-semibold">{t("Export")}</h3>
        <Button type="text" className="mobile-export-options" aria-label={t("Advanced export settings")} onClick={() => onAdvanced()}>•••</Button>
        <Button type="text" onClick={() => onOpenChange(false)} aria-label={t("Close export")}>{android ? <MobileEditorIcon name="close" size={20}/> : t("Done")}</Button>
      </div>
      <div className={cn("relative overflow-auto", "mobile-sheet-scroll")}>
        <div className="mobile-export-content">
          <div className="mobile-export-summary">
            <div className="mobile-export-thumbnail">{preview?.thumbnailUrl ? <img src={preview.thumbnailUrl} alt={t("Project preview")}/> : <MobileEditorIcon name="play" size={24}/>}</div>
            <div><div className="mobile-export-name">{project.name || t("Untitled project")}</div><div className="mobile-export-meta">{time} · {ratioLabel(settings.width, settings.height)} · ~{size}{section === "range" ? t(" · In/Out") : ""}</div></div>
          </div>
          <div className="mobile-export-field"><span>{t("Resolution")}</span>
            <div aria-label={t("Resolution")} className="mobile-export-segmented">
              <Button value="720" type={("720") === (resolution ? String(resolution) : "custom") ? "primary" : "default"} onClick={() => (value => {
              if (value && value !== "custom") onSettingsChange(mobileExportResolution(settings.width, settings.height, Number(value)));
            })("720")}>720p</Button><Button value="1080" type={("1080") === (resolution ? String(resolution) : "custom") ? "primary" : "default"} onClick={() => (value => {
              if (value && value !== "custom") onSettingsChange(mobileExportResolution(settings.width, settings.height, Number(value)));
            })("1080")}>1080p</Button><Button value="2160" type={("2160") === (resolution ? String(resolution) : "custom") ? "primary" : "default"} onClick={() => (value => {
              if (value && value !== "custom") onSettingsChange(mobileExportResolution(settings.width, settings.height, Number(value)));
            })("2160")}>4K</Button>
              {!resolution && <Button value="custom" onClick={() => onAdvanced()} type={("custom") === (resolution ? String(resolution) : "custom") ? "primary" : "default"}>{settings.width}×{settings.height}</Button>}
            </div>
          </div>
          <div className="mobile-export-field"><span>{t("Frame rate")}</span>
            <div aria-label={t("Frame rate")} className="mobile-export-segmented">
              <Button value="30" type={("30") === (String(settings.frameRate)) ? "primary" : "default"} onClick={() => (value => { if (value) onSettingsChange({ frameRate: Number(value), keyframeInterval: Math.round(Number(value) * 2) }); })("30")}>30 fps</Button><Button value="60" type={("60") === (String(settings.frameRate)) ? "primary" : "default"} onClick={() => (value => { if (value) onSettingsChange({ frameRate: Number(value), keyframeInterval: Math.round(Number(value) * 2) }); })("60")}>60 fps</Button>
              {![30, 60].includes(settings.frameRate) && <Button value={String(settings.frameRate)} type={(String(settings.frameRate)) === (String(settings.frameRate)) ? "primary" : "default"} onClick={() => (value => { if (value) onSettingsChange({ frameRate: Number(value), keyframeInterval: Math.round(Number(value) * 2) }); })(String(settings.frameRate))}>{settings.frameRate} fps</Button>}
            </div>
          </div>
          {error && <p role="alert" className="mobile-export-error">{error}</p>}
          {adjustment && <p role="alert" className="mobile-export-notice">{t("Browser safety limits:")} {adjustment.width}×{adjustment.height} · {adjustment.frameRate} fps.</p>}
          {nativeEncoderRequired && <div className="mobile-export-notice"><p>{t("ProRes, transparency and high bit depth require the desktop encoder.")}</p>{fallbackAcknowledged ? <p>{t("Will export H.264 without transparency.")}</p> : <Button type="default" onClick={onAcknowledgeFallback}>{t("Use H.264 without transparency")}</Button>}</div>}
          <Button type="primary" className="mobile-export-primary" disabled={disabled} onClick={onExport}>{checking ? t("Checking encoder…") : delivery === "file" ? t("Choose a file location") : t("Save to device")}</Button>
          {onAddToQueue && <Button type="default" className="mobile-export-queue" disabled={disabled} onClick={onAddToQueue}>{t("Add to queue")}</Button>}
          <div className="mobile-export-share"><span>{t("Share to")}</span><div>
            {shares.map(share => <Popover
  key={share.label}
  trigger="click"
  arrow={false}
  content={<div className={"mobile-export-share-options"}>
                <strong>{t("Export for")} {t(share.label)}</strong><p>{t("Save the video, then upload it in")} {t(share.label)}. Your current canvas and framing are preserved.</p>
                <Button type="primary" disabled={disabled} onClick={onExport}>{t("Export current settings")}</Button>
                <Button type="default" onClick={() => onAdvanced(share.platform)}>{t("Choose")} {t(share.label)} {t("preset")}</Button>
              </div>}
>
  <Button type="text" className="mobile-export-share-target" aria-label={t("Export for {label}", { label: share.label })}><span>{share.glyph}</span><span>{t(share.label)}</span></Button>
</Popover>)}
            <Button type="text" className="mobile-export-share-target" aria-label={t("More export options")} onClick={() => onAdvanced()}><span>•••</span><span>{t("More")}</span></Button>
          </div></div>
        </div>
      </div>
    </Modal>;
}
