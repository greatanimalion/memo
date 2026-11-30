// @ts-nocheck
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { Button, Switch, Input, Select, Modal, Popover } from "antd";
const Textarea = Input.TextArea;

import { SUBTITLE_STYLE_PRESETS } from "@openreel/core";
import { useProjectStore } from "../../../stores/project-store";
import { useTimelineStore } from "../../../stores/timeline-store";
import { useUIStore } from "../../../stores/ui-store";
import { WHISPER_MODELS } from "../../../workers/whisper-models";
import { CAPTION_STYLE_PRESETS, WHISPER_LANGUAGES, type AutoCaptionControls } from "../inspector/useAutoCaptions";
import { MobileEditorIcon } from "./MobileEditorIcon";
import "./mobile-tools.css";
import "./mobile-captions.css";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";

const styles = [
  { id: "default", label: "Classic", sample: "Aa" },
  { id: "pop-words", label: "Pop", sample: "Aa" },
  { id: "bold", label: "Bold", sample: "AA" },
  { id: "minimal", label: "Minimal", sample: "aa" },
];
export function MobileCaptionSheet({ open, onOpenChange, controls: c, manualEditor, words, onWordsChange }: {
  open: boolean; onOpenChange: (open: boolean) => void; controls: AutoCaptionControls;
  manualEditor: ReactNode; words: number; onWordsChange: (value: number) => void;
}) {
  const t = useT();
  const contentRef = useRef<HTMLDivElement>(null);
  const [sheetTop, setSheetTop] = useState(() => 58 + Math.round(window.innerWidth * 9 / 16));
  useEffect(() => {
    const resize = () => setSheetTop(58 + Math.round(window.innerWidth * 9 / 16));
    window.addEventListener("resize", resize);
    return () => window.removeEventListener("resize", resize);
  }, []);
  const [mode, setMode] = useState("auto");
  const [manualDraft, setManualDraft] = useState("");
  const [addingManual, setAddingManual] = useState(false);
  const [manualError, setManualError] = useState("");
  const manualBusy = useRef(false);
  const android = /Android/i.test(navigator.userAgent);
  const busy = c.workerState === "loading" || c.isTranscribing || c.isAdding || addingManual;
  const language = WHISPER_LANGUAGES.find(item => item.code === c.selectedLanguage)?.name ?? c.selectedLanguage;
  const addManual = async () => {
    const text = manualDraft.trim(), store = useProjectStore.getState(), timeline = useTimelineStore.getState();
    if (!text || busy || manualBusy.current || timeline.playbackLockedReason || useUIStore.getState().exportState.isExporting) return;
    manualBusy.current = true; setAddingManual(true); setManualError(""); timeline.pause();
    const time = timeline.playheadPosition;
    store.beginHistoryGroup("Add manual caption"); timeline.lockPlayback("Adding caption");
    try {
      const created = await store.addSubtitle({ id: crypto.randomUUID(), text, startTime: time, endTime: time + 3,
        style: SUBTITLE_STYLE_PRESETS[c.selectedStyle === "pop-words" ? "modern" : c.selectedStyle],
        ...(c.highlightWords ? { animationStyle: "word-by-word" as const } : {}),
      }, { captionSource: "manual", captionMaxWordsPerLine: words });
      if (!created) throw new Error("Could not add the caption. Try again.");
      if (c.referenceTextStyle) useProjectStore.getState().updateTextStyle(created.id, c.referenceTextStyle);
      setManualDraft("");
    } catch (error) { setManualError(error instanceof Error ? error.message : "Could not add the caption."); }
    finally { store.endHistoryGroup(); timeline.unlockPlayback(); manualBusy.current = false; setAddingManual(false); }
  };
  return <Modal
  open={open}
  onCancel={() => onOpenChange(false)}
  footer={null}
  title={null}
  width={640}
  closable={false}
  destroyOnHidden
  className="mobile-editor-sheet mobile-caption-sheet"
>
      <div className="mobile-sheet-grabber" aria-hidden><span/></div>
      <div className="mobile-sheet-heading"><h3 className="m-0 text-lg font-semibold">{t("Captions")}</h3><Button type="text" onClick={() => onOpenChange(false)} aria-label={t("Close captions")}>{android ? <MobileEditorIcon name="close" size={20}/> : t("Done")}</Button></div>
      <div className={cn("relative overflow-auto", "mobile-sheet-scroll")}>
        <div className="mobile-caption-content">
          <div className="mobile-caption-modes" aria-label={t("Caption mode")}>
            <Button value="auto" type={("auto") === (mode) ? "primary" : "default"} onClick={() => (value => { if (value) setMode(value); })("auto")}>{t("Auto")}</Button><Button value="manual" type={("manual") === (mode) ? "primary" : "default"} onClick={() => (value => { if (value) setMode(value); })("manual")}>{t("Manual")}</Button>
          </div>
          {mode === "auto" ? <>
            <Popover
  trigger="click"
  arrow={false}
  content={<div className={"mobile-caption-options"}>
                <label>{t("Spoken language")}<Select
  value={c.selectedLanguage}
  onChange={c.setSelectedLanguage}
  disabled={busy}
  aria-label={t("Caption language")}
  options={[
    ...(WHISPER_LANGUAGES.map(item => ({ value: item.code, label: item.name })))
  ]}
/></label>
                <label>{t("Local caption model")}<Select
  value={c.selectedModel}
  onChange={c.handleModelChange}
  disabled={busy}
  aria-label={t("Local caption model")}
  options={[
    ...(Object.entries(WHISPER_MODELS).map(([id, model]) => ({ value: id, label: t(model.label) })))
  ]}
/></label>
                <p>{c.modelStatus}</p>
                {c.workerState === "idle" && <Button type="default" disabled={busy} onClick={() => void c.handlePrepareModel()}>{t("Download")} {WHISPER_MODELS[c.selectedModel].shortLabel}</Button>}
                <label>{t("Maximum words per caption")}<Select
  value={String(words)}
  onChange={value => onWordsChange(Number(value))}
  disabled={busy}
  aria-label={t("Maximum words per caption")}
  options={[
    ...(Array.from({ length: 10 }, (_, i) => ({ value: String(i + 2), label: (i + 2) })))
  ]}
/></label>
                <label>{t("All caption styles")}<Select
  value={c.selectedStyle}
  onChange={c.setSelectedStyle}
  disabled={busy}
  aria-label={t("Caption style")}
  options={[
    ...(CAPTION_STYLE_PRESETS.map(id => ({ value: id, label: (id === "pop-words" ? t("Pop") : id === "default" ? t("Classic") : id[0].toUpperCase() + id.slice(1)) })))
  ]}
/></label>
                <p>{t("Models run locally. Downloads are cached in this browser. Filler cleanup changes caption text only.")}</p>
              </div>}
>
  <Button type="default" className="mobile-caption-language" aria-label={t("Caption language and model options")}><span>{t("Spoken language")}</span><span>{language} ›</span></Button>
</Popover>
            <div className="mobile-caption-styles"><span>{t("Style")}</span><div>{styles.map(style => <Button type="default" key={style.id} className={`mobile-caption-style style-${style.id}`} aria-pressed={c.selectedStyle === style.id} disabled={busy} onClick={() => c.setSelectedStyle(style.id)}><span>{style.sample}</span><span>{t(style.label)}</span></Button>)}</div></div>
            <label className="mobile-caption-toggle"><span>{t("Highlight each word as it’s spoken")}</span><Switch checked={c.highlightWords} onChange={c.setHighlightWords} disabled={busy} aria-label={t("Highlight each word as it’s spoken")}/></label>
            <label className="mobile-caption-toggle" title={t("Remove um and uh from caption text; source audio stays unchanged")}><span>{t("Remove filler words (um, uh)")}</span><Switch checked={c.removeFillers} onChange={c.setRemoveFillers} disabled={busy} aria-describedby="caption-filler-help" aria-label={t("Remove filler words (um, uh)")}/></label>
            <span id="caption-filler-help" className="sr-only">{t("Changes caption text only. Source audio and caption timing stay unchanged.")}</span>
            {c.error && <p role="alert" className="mobile-caption-error">{c.error}</p>}
            {c.segments.length > 0 && <div className="mobile-caption-review" aria-label={t("Generated caption review")}><p>{t("Review captions ·")} {c.sourceName}</p><div>{c.segments.map((segment, i) => <p key={`${segment.startTime}-${i}`}><span>{segment.startTime.toFixed(1)}s</span> {segment.text}</p>)}</div></div>}
            <Button type="primary" className="mobile-caption-primary" disabled={busy || c.mutationBlocked || (!c.segments.length && !c.canTranscribe)} onClick={() => void (c.segments.length ? c.handleAddToTimeline() : c.handleTranscribe())}>{c.isAdding ? t("Adding captions…") : c.isTranscribing || c.workerState === "loading" ? t("Generating captions…") : c.segments.length ? t("Add captions to timeline") : t("Generate captions")}</Button>
            {(c.isTranscribing || c.workerState === "loading") && <Button type="default" className="mobile-caption-secondary" onClick={c.cancel}>{t("Cancel")}</Button>}
            {c.progressMessage && <p role="status" className="mobile-caption-status">{c.progressMessage}</p>}
            {!c.canTranscribe && !c.segments.length && !busy && <p className="mobile-caption-status">{t("Select a connected video or audio clip to generate captions.")}</p>}
          </> : <div className="mobile-manual-captions">
            <label>{t("New caption")}<Textarea aria-label={t("Manual caption text")} placeholder={t("Type a caption…")} value={manualDraft} onChange={event => setManualDraft(event.currentTarget.value)} disabled={busy}/></label>
            <Button type="primary" className="mobile-caption-primary" disabled={!manualDraft.trim() || busy || c.mutationBlocked} onClick={() => void addManual()}>{addingManual ? t("Adding caption…") : t("Add caption at playhead")}</Button>
            {manualError && <p role="alert" className="mobile-caption-error">{manualError}</p>}
            {manualEditor}
          </div>}
        </div>
      </div>
    </Modal>;
}
