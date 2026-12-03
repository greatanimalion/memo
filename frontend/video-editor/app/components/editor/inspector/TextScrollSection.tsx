// @ts-nocheck
import { v4 as uuidv4 } from "uuid";
import type { TextScroll } from "@openreel/core";
import { Switch, Select } from "antd";

import { ScrollModeGlyph } from "./motion-glyphs";
import { useProjectStore } from "../../../stores/project-store";
import { useT } from "@openreel/i18n/react";

type Mode = "none" | "roll" | "crawl";

const DIRECTIONS: Record<"roll" | "crawl", ReadonlyArray<{ value: NonNullable<TextScroll["direction"]>; label: string }>> = {
  roll: [{ value: "up", label: "Up (credits)" }, { value: "down", label: "Down" }],
  crawl: [{ value: "left", label: "Left (ticker)" }, { value: "right", label: "Right" }],
};

/** Roll (vertical) / crawl (horizontal) scrolling over the clip's duration. */
export function TextScrollSection({ clipId }: { clipId: string }) {
  const t = useT();
  const scroll = useProjectStore((state) => state.project.textClips?.find((c) => c.id === clipId)?.scroll);
  const mode: Mode = scroll?.mode ?? "none";

  const commit = (next: TextScroll | null) =>
    useProjectStore.getState().executeAction({
      type: "text/update",
      id: uuidv4(),
      timestamp: Date.now(),
      params: next ? { clipId, updates: { scroll: next } } : { clipId, updates: {}, unset: ["scroll"] },
    });

  return (
    <div className="space-y-3" data-text-scroll>
      <div role="radiogroup" aria-label={t("Scroll mode")} className="grid grid-cols-3 gap-1.5">
        {(["none", "roll", "crawl"] as const).map((value) => (
          <button
            key={value}
            type="button"
            role="radio"
            aria-checked={mode === value}
            aria-label={value === "none" ? t("No scroll") : value === "roll" ? t("Roll") : t("Crawl")}
            onClick={() => {
              if (value === "none") void commit(null);
              else if (mode !== value) {
                void commit({ mode: value, startOffscreen: scroll?.startOffscreen ?? true, endOffscreen: scroll?.endOffscreen ?? true });
              }
            }}
            className={`flex flex-col items-center gap-1 rounded-[7px] border px-1.5 py-2 text-[11px] transition-colors focus-visible:ring-2 focus-visible:ring-ring ${
              mode === value ? "border-accent bg-selected text-(--text-primary)" : "border-border bg-bg-1 text-(--text-primary)-2 hover:bg-bg-2 hover:text-(--text-primary)"
            }`}
          >
            <ScrollModeGlyph
              mode={value}
              direction={mode === value ? scroll?.direction ?? DIRECTIONS[value === "none" ? "roll" : value][0].value : undefined}
              className={`!h-8 !w-full ${mode === value ? "text-accent" : ""}`}
            />
            {value === "none" ? t("None") : value === "roll" ? t("Roll") : t("Crawl")}
          </button>
        ))}
      </div>
      {scroll && (
        <>
          <label className="flex items-center justify-between gap-2 text-xs font-normal text-(--text-primary)-2">
            <span>{t("Direction")}</span>
            <Select
  value={scroll.direction ?? DIRECTIONS[scroll.mode][0].value}
  onChange={(direction) => void commit({ ...scroll, direction: direction as TextScroll["direction"] })}
  aria-label={t("Scroll direction")}
  className="h-7 w-32 rounded-[5px] bg-bg-2 px-2 py-1 text-xs"
  options={[
    ...(DIRECTIONS[scroll.mode].map((d) => ({ value: d.value, label: t(d.label) })))
  ]}
/>
          </label>
          <label className="flex items-center justify-between gap-2 text-xs font-normal text-(--text-primary)-2">
            <span>{t("Start off-screen")}</span>
            <Switch aria-label={t("Start off-screen")} checked={scroll.startOffscreen}
              onChange={(startOffscreen) => void commit({ ...scroll, startOffscreen })} />
          </label>
          <label className="flex items-center justify-between gap-2 text-xs font-normal text-(--text-primary)-2">
            <span>{t("End off-screen")}</span>
            <Switch aria-label={t("End off-screen")} checked={scroll.endOffscreen}
              onChange={(endOffscreen) => void commit({ ...scroll, endOffscreen })} />
          </label>
          <p className="text-[10px] text-(--text-primary)-3">{t("Moves across the whole clip duration. Not applied to 3D titles.")}</p>
        </>
      )}
    </div>
  );
}
