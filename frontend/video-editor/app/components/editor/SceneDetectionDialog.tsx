// @ts-nocheck
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { Button, Progress, Slider, Switch, Modal, Alert } from "antd";

import { Film, Loader2 } from "@video-app/icons/lucide-compat";
import { useProjectStore } from "../../stores/project-store";
import { useSceneDetectionDialogStore } from "../../stores/scene-detection-dialog-store";
import { toast } from "../../stores/notification-store";
import {
  analyseClipScenes,
  applySceneCuts,
  sceneDetectionBlockReason,
  type SceneAnalysis,
} from "../../services/scene-detection";
import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

function describeEdits(analysis: SceneAnalysis): string {
  const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
  const total = analysis.edits?.length ?? analysis.cuts.length;
  if (!analysis.edits || analysis.edits.every((e) => e.kind === "cut"))
    return `${total} cut${total === 1 ? "" : "s"} found`;
  const cuts = analysis.edits.filter((e) => e.kind === "cut").length;
  const dissolves = analysis.edits.filter((e) => e.kind === "dissolve").length;
  const fades = total - cuts - dissolves;
  const parts = [
    cuts ? count(cuts, "cut") : "",
    dissolves ? count(dissolves, "dissolve") : "",
    fades ? count(fades, "fade") : "",
  ].filter(Boolean);
  return `${count(total, "edit")} found (${parts.join(", ")})`;
}

type Phase = "idle" | "analysing" | "done" | "applying";

const isAbort = (error: unknown) =>
  error instanceof Error && error.name === "AbortError";

export function SceneDetectionDialog() {
  const clipId = useSceneDetectionDialogStore((state) => state.clipId);
  return clipId ? <SceneDetectionSession clipId={clipId} /> : null;
}

function SceneDetectionSession({ clipId }: { clipId: string }) {
  const t = useT();
  const id = useId();
  const close = useSceneDetectionDialogStore((state) => state.close);
  const controller = useRef<AbortController | null>(null);
  // Only the newest run may publish progress or results.
  const runId = useRef(0);
  const mounted = useRef(true);
  const [sensitivity, setSensitivity] = useState(50);
  const [minLength, setMinLength] = useState(0.5);
  const [detectDissolves, setDetectDissolves] = useState(true);
  const [detectFades, setDetectFades] = useState(true);
  const [splitClip, setSplitClip] = useState(true);
  const [createSubclips, setCreateSubclips] = useState(false);
  const [addMarkers, setAddMarkers] = useState(false);
  const [phase, setPhase] = useState<Phase>("idle");
  const [progress, setProgress] = useState(0);
  const [analysis, setAnalysis] = useState<SceneAnalysis | null>(null);
  const [error, setError] = useState<string | null>(null);

  const blockReason = useProjectStore((state) =>
    sceneDetectionBlockReason(state.project, clipId),
  );

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      runId.current++;
      controller.current?.abort();
    };
  }, []);

  // Results describe one clip of one project; drop them if either changes.
  const projectId = useProjectStore((state) => state.project.id);
  const firstProject = useRef(projectId);
  useEffect(() => {
    if (firstProject.current !== projectId) close();
  }, [projectId, close]);

  const invalidate = () => {
    if (phase === "done") {
      setAnalysis(null);
      setPhase("idle");
    }
  };

  const handleClose = useCallback(() => {
    runId.current++;
    controller.current?.abort();
    close();
  }, [close]);

  const handleAnalyse = async () => {
    controller.current?.abort();
    const run = ++runId.current;
    const abort = new AbortController();
    controller.current = abort;
    setPhase("analysing");
    setProgress(0);
    setError(null);
    setAnalysis(null);
    try {
      const found = await analyseClipScenes(clipId, {
        sensitivity: sensitivity / 100,
        minSceneLength: minLength,
        detectDissolves,
        detectFades,
        signal: abort.signal,
        onProgress: (p) => {
          if (run === runId.current && mounted.current) setProgress(p.fraction);
        },
      });
      if (run !== runId.current || !mounted.current) return;
      setAnalysis(found);
      setPhase("done");
    } catch (caught) {
      if (run !== runId.current || !mounted.current) return;
      setPhase("idle");
      if (!isAbort(caught))
        setError(caught instanceof Error ? caught.message : "Detection failed");
    } finally {
      if (controller.current === abort) controller.current = null;
    }
  };

  const handleCancel = () => {
    runId.current++;
    controller.current?.abort();
    controller.current = null;
    setPhase("idle");
    setProgress(0);
  };

  const handleApply = async () => {
    if (!analysis || phase !== "done") return;
    const run = ++runId.current;
    setPhase("applying");
    setError(null);
    try {
      const result = await applySceneCuts(analysis, { splitClip, addMarkers, createSubclips });
      if (!mounted.current || run !== runId.current) return;
      const parts: string[] = [];
      if (splitClip)
        parts.push(`${result.splits} split${result.splits === 1 ? "" : "s"}`);
      if (createSubclips)
        parts.push(
          `${result.subclips} subclip${result.subclips === 1 ? "" : "s"}`,
        );
      if (addMarkers)
        parts.push(
          `${result.markers} marker${result.markers === 1 ? "" : "s"}`,
        );
      if (result.skippedLockedLinked > 0)
        parts.push(
          `${result.skippedLockedLinked} linked clip${result.skippedLockedLinked === 1 ? "" : "s"} on locked tracks skipped`,
        );
      if (result.splits === 0 && result.markers === 0 && result.subclips === 0) {
        setPhase("done");
        setError(translateNow("None of the detected cuts fall inside the clip as it is now. Analyse again."),
        );
        return;
      }
      toast.success(translateNow("Scene edit detection applied"), parts.join(", "));
      close();
    } catch (caught) {
      if (!mounted.current || run !== runId.current) return;
      setPhase("done");
      setError(
        caught instanceof Error ? caught.message : "Could not apply the cuts",
      );
    }
  };

  const analysing = phase === "analysing";
  const busy = analysing || phase === "applying";
  const cutCount = analysis ? (analysis.edits?.length ?? analysis.cuts.length) : 0;
  const summary = analysis ? describeEdits(analysis) : "";
  const nothingToDo = !splitClip && !addMarkers && !createSubclips;

  return (
    <Modal
  open={true}
  onCancel={() => ((open) => {
        if (!open) handleClose();
      })(false)}
  footer={null}
  title={null}
  width={448}
  destroyOnHidden
  className="max-w-md border-border bg-bg-1 text-(--text-primary)"
  open
>
        <div className="mb-4 flex flex-col space-y-1.5 text-left">
          <h3 className={cn("m-0 text-lg font-semibold", "flex items-center gap-2 text-sm")}>
            <Film size={16} className="text-primary" aria-hidden />
            {t("Scene Edit Detection")}
          </h3>
          <p className={cn("m-0 text-sm text-(--text-primary)-2", "text-xs text-(--text-primary)-3")}>
            {t("Find hard cuts, cross-dissolves and fades to or from black in this clip.")}
          </p>
        </div>

        <div className="space-y-4">
          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs">
              <label htmlFor={`${id}-sensitivity`}>{t("Sensitivity")}</label>
              <span className="tabular-nums text-(--text-primary)-3">{sensitivity}%</span>
            </div>
            <Slider
              id={`${id}-sensitivity`}
              aria-label={t("Sensitivity")}
              min={0}
              max={100}
              step={1}
              value={sensitivity}
              disabled={busy}
              onChange={(value) => {
                setSensitivity(value);
                invalidate();
              }}
            />
          </div>
          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs">
              <label htmlFor={`${id}-min-length`}>{t("Minimum scene length")}</label>
              <span className="tabular-nums text-(--text-primary)-3">
                {minLength.toFixed(1)}s
              </span>
            </div>
            <Slider
              id={`${id}-min-length`}
              aria-label={t("Minimum scene length")}
              min={0.2}
              max={5}
              step={0.1}
              value={minLength}
              disabled={busy}
              onChange={(value) => {
                setMinLength(value);
                invalidate();
              }}
            />
          </div>

          <div className="space-y-3 border-t border-border pt-3">
            <div className="flex items-start justify-between gap-3">
              <label htmlFor={`${id}-dissolves`} className="text-xs">
                {t("Detect cross-dissolves")}
              </label>
              <Switch
                id={`${id}-dissolves`}
                checked={detectDissolves}
                disabled={busy}
                onChange={(value) => {
                  setDetectDissolves(value);
                  invalidate();
                }}
              />
            </div>
            <div className="flex items-start justify-between gap-3">
              <label htmlFor={`${id}-fades`} className="text-xs">
                {t("Detect fades to and from black")}
              </label>
              <Switch
                id={`${id}-fades`}
                checked={detectFades}
                disabled={busy}
                onChange={(value) => {
                  setDetectFades(value);
                  invalidate();
                }}
              />
            </div>
          </div>

          <div className="space-y-3 border-t border-border pt-3">
            <div className="flex items-start justify-between gap-3">
              <div className="space-y-0.5">
                <label htmlFor={`${id}-split`} className="text-xs">
                  {t("Apply a cut at each detected edit")}
                </label>
                <p className="text-[11px] text-(--text-primary)-3">
                  {t("One undo step. Linked audio is split too.")}
                </p>
              </div>
              <Switch
                id={`${id}-split`}
                checked={splitClip}
                disabled={busy}
                onChange={setSplitClip}
              />
            </div>
            <div className="flex items-start justify-between gap-3">
              <div className="space-y-0.5">
                <label htmlFor={`${id}-subclips`} className="text-xs">
                  {t("Create subclips for each scene")}
                </label>
                <p className="text-[11px] text-(--text-primary)-3">{t("Added to the Project panel.")}</p>
              </div>
              <Switch
                id={`${id}-subclips`}
                checked={createSubclips}
                disabled={busy}
                onChange={setCreateSubclips}
              />
            </div>
            <div className="flex items-start justify-between gap-3">
              <label htmlFor={`${id}-markers`} className="text-xs">
                {t("Add timeline markers")}
              </label>
              <Switch
                id={`${id}-markers`}
                checked={addMarkers}
                disabled={busy}
                onChange={setAddMarkers}
              />
            </div>
          </div>

          {analysing && (
            <div className="space-y-2" role="status" aria-live="polite">
              <div className="flex items-center gap-2 text-xs font-semibold">
                <Loader2
                  size={14}
                  className="animate-spin text-primary"
                  aria-hidden
                />
                {t("Analysing…")} {Math.round(progress * 100)}%
              </div>
              <Progress
                percent={Math.round(progress * 100)}
                aria-label={t("Scene detection progress")}
              />
            </div>
          )}

          {phase === "done" && analysis && !error && (
            <p className="text-xs font-semibold" role="status">
              {cutCount === 0 ? t("No cuts found. Try raising the sensitivity.") : summary}
            </p>
          )}

          {(error || blockReason) && (
            <Alert type="info" showIcon description={<>{error ?? blockReason}</>} />
          )}
        </div>

        <div className="mt-4 flex flex-row justify-end gap-2">
          {analysing ? (
            <Button
              type="default"
              size="small"
              onClick={handleCancel}
            >
              {t("Cancel")}
            </Button>
          ) : (
            <>
              <Button
                type="text"
                size="small"
                onClick={handleClose}
                disabled={busy}
              >
                {t("Close")}
              </Button>
              <Button
                type={phase === "done" && cutCount > 0 ? "primary" : "primary"}
                size="small"
                onClick={() => void handleAnalyse()}
                disabled={busy || !!blockReason}
              >
                {phase === "done" ? t("Re-analyse") : t("Analyse")}
              </Button>
              {phase !== "idle" && cutCount > 0 && (
                <Button type="primary"
                  size="small"
                  onClick={() => void handleApply()}
                  disabled={busy || nothingToDo}
                >
                  {phase === "applying" ? t("Applying…") : t("Apply")}
                </Button>
              )}
            </>
          )}
        </div>
      </Modal>
  );
}
