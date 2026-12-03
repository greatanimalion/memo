// @ts-nocheck
import { useEffect, useId, useRef, useState } from "react";
import { useShallow } from "zustand/react/shallow";
import {
  Upload,
  Cloud,
  HardDrive,
  Check,
  AlertCircle,
  Loader2,
  X,
} from "@video-app/icons/lucide-compat";
import { Button, Input, Select, Modal, Radio } from "antd";
const Textarea = Input.TextArea;

import { TEMPLATE_CATEGORIES, type TemplateCategory } from "@openreel/core";
import { useProjectStore } from "../../stores/project-store";
import { saveProjectTemplate } from "../../services/project-templates";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";

interface SaveTemplateDialogProps {
  isOpen: boolean;
  onClose: () => void;
}

const inputClass =
  "h-8 w-full min-w-0 rounded-[7px] border-border bg-bg-1 px-2.5 py-1.5 text-[13px] font-medium text-(--text-primary)-2 placeholder:text-(--text-primary)-muted focus:border-accent";
const labelClass = "text-[11px] font-medium text-text-secondary";
type Phase = "idle" | "preparing" | "saving";

export function SaveTemplateDialog({
  isOpen,
  onClose,
}: SaveTemplateDialogProps) {
  const t = useT();
  const owner = useProjectStore(
    useShallow((state) => ({
      projectId: state.project.id,
      history: state.actionHistory,
    })),
  );
  const id = useId();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [category, setCategory] = useState<TemplateCategory>("custom");
  const [tags, setTags] = useState("");
  const [author, setAuthor] = useState("");
  const [location, setLocation] = useState<"local" | "cloud">("cloud");
  const [phase, setPhase] = useState<Phase>("idle");
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState(false);
  const phaseRef = useRef<Phase>("idle");
  const operation = useRef<AbortController | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const openRef = useRef(isOpen);
  const closeRef = useRef(onClose);
  openRef.current = isOpen;
  closeRef.current = onClose;

  const clearTimer = () => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
  };
  const resetDraft = () => {
    setName("");
    setDescription("");
    setCategory("custom");
    setTags("");
    setAuthor("");
    setSuccess(false);
  };

  useEffect(() => {
    setError(null);
    setSuccess(false);
    phaseRef.current = "idle";
    setPhase("idle");
    return () => {
      operation.current?.abort();
      operation.current = null;
      clearTimer();
    };
  }, [isOpen, owner.projectId, owner.history]);

  const close = () => {
    if (phaseRef.current === "saving") return;
    operation.current?.abort();
    clearTimer();
    if (success) resetDraft();
    closeRef.current();
  };

  const save = async () => {
    if (!isOpen || phaseRef.current !== "idle" || success) return;
    operation.current?.abort();
    clearTimer();
    const controller = new AbortController();
    operation.current = controller;
    phaseRef.current = "preparing";
    setPhase("preparing");
    setError(null);
    try {
      await saveProjectTemplate({
        owner,
        signal: controller.signal,
        name,
        description,
        category,
        tags,
        author,
        location,
        onWriting: () => {
          phaseRef.current = "saving";
          setPhase("saving");
        },
      });
      if (
        operation.current !== controller ||
        controller.signal.aborted ||
        !openRef.current
      )
        return;
      setSuccess(true);
      timer.current = setTimeout(() => {
        if (
          operation.current !== controller ||
          controller.signal.aborted ||
          !openRef.current
        )
          return;
        resetDraft();
        closeRef.current();
      }, 1500);
    } catch (cause) {
      if (
        operation.current === controller &&
        !controller.signal.aborted &&
        openRef.current
      )
        setError(
          cause instanceof Error ? cause.message : "Failed to save template",
        );
    } finally {
      if (operation.current === controller) {
        phaseRef.current = "idle";
        setPhase("idle");
      }
    }
  };

  // Stays mounted while closed so the dialog plays its exit animation (the owner remounts it, keyed, per opening).
  const busy = phase !== "idle";
  return (
    <Modal
  open={isOpen}
  onCancel={() => ((open) => {
        if (!open) close();
      })(false)}
  footer={null}
  title={null}
  width={512}
  closable={false}
  destroyOnHidden
  className="flex max-h-[90dvh] w-[calc(100vw-32px)] max-w-[512px] flex-col gap-0 overflow-hidden border-border bg-bg-1 p-0 text-(--text-primary) shadow-xl"
>
        <form
          className="flex max-h-[90dvh] min-h-0 flex-col"
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "shrink-0 flex-row items-start gap-3 space-y-0 border-b border-border px-5 py-4 text-left")}>
            <h3 className={cn("m-0 text-lg font-semibold", "min-w-0 flex-1 text-[15px] font-semibold leading-5")}>
              {t("Save as Template")}
            </h3>
            <p className={cn("m-0 text-sm text-(--text-primary)-2", "sr-only")}>
              {t("Save your current project's editable content as a reusable template.")}
            </p>
            <Button
              type="text"
              size="small"
              htmlType="button"
              aria-label={t("Close dialog")}
              onClick={close}
              disabled={phase === "saving"}
              className="h-7 w-7 shrink-0 text-(--text-primary)-muted"
            >
              <X size={15} aria-hidden />
            </Button>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto p-4">
            <div className="space-y-4">
              {success && (
                <div
                  role="status"
                  className="flex items-center gap-2 rounded-[7px] border-green-500/30 bg-status-success/10 p-3 text-[12px] text-green-400 shadow-none"
                >
                  <Check size={16} aria-hidden />
                  {t("Template saved successfully!")}
                </div>
              )}
              {error && (
                <div
                  role="alert"
                  className="flex items-center gap-2 rounded-[7px] border-red-500/30 bg-status-error/10 p-3 text-[12px] text-red-400 shadow-none"
                >
                  <AlertCircle size={16} aria-hidden />
                  {error}
                </div>
              )}
              <fieldset
                disabled={busy || success}
                className="min-w-0 space-y-4"
              >
                <div className="space-y-1.5">
                  <label htmlFor={`${id}-name`} className={labelClass}>
                    {t("Template Name")}
                  </label>
                  <Input
                    id={`${id}-name`}
                    required
                    maxLength={50}
                    value={name}
                    onChange={(event) =>
                      setName(event.target.value.slice(0, 50))
                    }
                    placeholder={t("My Awesome Template")}
                    className={inputClass}
                    aria-describedby={`${id}-name-length`}
                  />
                  <p id={`${id}-name-length`} className="text-[10px] text-(--text-primary)-2">
                    {name.length}/50 characters
                  </p>
                </div>
                <div className="space-y-1.5">
                  <label htmlFor={`${id}-description`} className={labelClass}>
                    {t("Description")}
                  </label>
                  <Textarea
                    id={`${id}-description`}
                    required
                    maxLength={500}
                    rows={4}
                    value={description}
                    onChange={(event) =>
                      setDescription(event.target.value.slice(0, 500))
                    }
                    placeholder={t("Describe what this template is for and how to use it...")}
                    className={cn(
                      inputClass,
                      "min-h-[5.75rem] resize-y leading-5",
                    )}
                  />
                </div>
                <div className="space-y-1.5">
                  <label htmlFor={`${id}-category`} className={labelClass}>
                    {t("Category")}
                  </label>
                  <Select
  value={category}
  disabled={busy || success}
  onChange={(value) =>
                      setCategory(value as TemplateCategory)
                    }
  id={`${id}-category`}
  className={inputClass}
  options={[
    ...(TEMPLATE_CATEGORIES.map((item) => (
                        ({ value: item.id, label: item.name })
                      )))
  ]}
/>
                </div>
                <div className="space-y-1.5">
                  <label htmlFor={`${id}-tags`} className={labelClass}>
                    {t("Tags (comma-separated)")}
                  </label>
                  <Input
                    id={`${id}-tags`}
                    value={tags}
                    onChange={(event) => setTags(event.target.value)}
                    placeholder={t("intro, animated, youtube")}
                    className={inputClass}
                  />
                </div>
                <div className="space-y-1.5">
                  <label htmlFor={`${id}-author`} className={labelClass}>
                    {t("Author Name")}
                  </label>
                  <Input
                    id={`${id}-author`}
                    value={author}
                    onChange={(event) => setAuthor(event.target.value)}
                    placeholder={t("Your name or username")}
                    className={inputClass}
                  />
                </div>
                <div className="space-y-2">
                  <label
                    id={`${id}-location`}
                    className="text-[12px] font-bold text-(--text-primary)-2"
                  >
                    {t("Save Location")}
                  </label>
                  <Radio.Group
                    value={location}
                    disabled={busy || success}
                    onChange={(e) => ((value) =>
                      setLocation(value as "cloud" | "local"))(e.target.value)}
                    aria-labelledby={`${id}-location`}
                    className="grid grid-cols-2 gap-2"
                  >
                    {(["cloud", "local"] as const).map((value) => {
                      const Icon = value === "cloud" ? Cloud : HardDrive;
                      const title = value === "cloud" ? "Cloud" : "Local";
                      return (
                        <label
                          key={value}
                          htmlFor={`${id}-${value}`}
                          className={cn(
                            "relative flex cursor-pointer items-center justify-center gap-2 rounded-[7px] border p-3 text-[12px] font-bold text-(--text-primary)-2 transition-colors focus-within:ring-2 focus-within:ring-ring",
                            location === value
                              ? "border-accent bg-selected shadow-[0_0_0_1px_var(--accent)]"
                              : "border-border bg-bg-1 hover:bg-bg-2",
                          )}
                        >
                          <Radio
                            id={`${id}-${value}`}
                            value={value}
                            aria-label={title}
                            className="sr-only"
                          />
                          <Icon size={16} aria-hidden />
                          {title}
                        </label>
                      );
                    })}
                  </Radio.Group>
                  <p className="text-[10px] text-(--text-primary)-2">
                    {location === "cloud"
                      ? t("Saves your edits to cloud. Original media must be relinked on another device.")
                      : t("Saved on this device with the original media.")}
                  </p>
                </div>
              </fieldset>
            </div>
          </div>
          <div className={cn("mt-4 flex flex-row justify-end gap-2", "shrink-0 flex-row justify-end gap-2 space-x-0 border-t border-border px-5 py-4")}>
            <Button
              type="text"
              htmlType="button"
              onClick={close}
              disabled={phase === "saving"}
              className="h-8 rounded-[7px] px-3 text-[12px]"
            >
              {t("Cancel")}
            </Button>
            <Button type="primary"
              htmlType="submit"
              disabled={busy || success || !name.trim() || !description.trim()}
              className="h-8 gap-1.5 rounded-[7px] bg-accent px-3 text-[12px] text-accent-fg hover:bg-accent/90"
            >
              {busy ? (
                <Loader2 size={16} className="animate-spin" aria-hidden />
              ) : (
                <Upload size={16} aria-hidden />
              )}
              {busy ? t("Saving...") : t("Save Template")}
            </Button>
          </div>
        </form>
      </Modal>
  );
}
