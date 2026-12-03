// @ts-nocheck
import { lazy, Suspense } from "react";
import { useEditorWorkspaceStore } from "../../stores/editor-workspace-store";
import { useT } from "@openreel/i18n/react";
import { Modal } from "antd";
import { cn } from "@video-app/utils/cn";

const MultiCameraPanel = lazy(() => import("./inspector/MultiCameraPanel"));

/** Sequence-level tools stay reachable with one, several, or no selected clips. */
export function MultiCameraDialog() {
  const t = useT();
  const open = useEditorWorkspaceStore((state) => state.multiCameraOpen);
  const setOpen = useEditorWorkspaceStore((state) => state.setMultiCameraOpen);
  return (
    <Modal
  open={open}
  onCancel={() => setOpen(false)}
  footer={null}
  title={null}
  width={1024}
  destroyOnHidden
  className="flex max-h-[90dvh] w-[95vw] max-w-5xl flex-col gap-0 overflow-hidden rounded-xl border-border bg-bg-1 p-0 text-(--text-primary)"
>
        <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "shrink-0 border-b border-border px-5 py-4 text-left sm:text-left")}>
          <h3 className={cn("m-0 text-lg font-semibold", "text-[15px] font-semibold")}>
            {t("Multi-camera editing")}
          </h3>
          <p className={cn("m-0 text-sm text-(--text-secondary)", "text-[12px] leading-5 text-(--text-secondary)")}>
            {t("Synchronize camera clips, choose angles, and apply the cut to your timeline.")}
          </p>
        </div>
        <div className="min-h-0 overflow-y-auto p-5">
          <Suspense
            fallback={
              <p role="status" className="text-[12px] text-(--text-secondary)">
                {t("Loading camera tools…")}
              </p>
            }
          >
            <MultiCameraPanel />
          </Suspense>
        </div>
      </Modal>
  );
}
