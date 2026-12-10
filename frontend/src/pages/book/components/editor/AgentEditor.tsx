import { useCallback, useEffect, useRef, useState } from "react";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { useBookUiStore } from "@renderer/store/bookUi";
import { DiffText } from "./diffText";
import { BookAgentPanel } from "./bookAgent";
import CharacterStagePanel from "@renderer/pages/book/components/character/CharacterStagePanel";
import OutlineMarkdownPanel from "@renderer/pages/book/components/outline/OutlineMarkdownPanel";
import type { Outline, StoryCharacter } from "@type/book";

interface AgentEditorProps {
  /** 返回普通编辑器（由 book.tsx 控制 AgentEditor / ManusEditor 的切换） */
  onClose?: () => void;
  /** 左侧选中的角色：有值时左栏显示人物详情，否则显示章节正文 */
  character?: StoryCharacter | null;
  /** 处于角色面板模式：即使没有人物，左栏也显示人物空状态 */
  characterMode?: boolean;
  /** 选中的大纲：大纲模式下左栏显示其 Markdown 内容 */
  outline?: Outline | null;
  /** 处于大纲面板模式：即使没有大纲，左栏也显示大纲空状态 */
  outlineMode?: boolean;
  /** AI 正在生成：仅此时锁定大纲与角色 */
  agentRunning?: boolean;
  /** AI 运行状态变化回调（由 book.tsx 汇总，用于左侧面板只读） */
  onRunningChange?: (running: boolean) => void;
}

export function AgentEditor({
  onClose,
  character,
  characterMode,
  outline,
  outlineMode,
  agentRunning,
  onRunningChange,
}: AgentEditorProps) {
  const currentChapter = useWriterStore((s) => s.currentChapter);

  // 左右两栏的显示状态与宽度存在全局 store，切换页面后返回时保持原样
  const leftVisible = useBookUiStore((s) => s.leftVisible);
  const rightVisible = useBookUiStore((s) => s.rightVisible);
  const leftWidth = useBookUiStore((s) => s.leftWidth);
  const setLeftVisible = useBookUiStore((s) => s.setLeftVisible);
  const setRightVisible = useBookUiStore((s) => s.setRightVisible);
  const setLeftWidth = useBookUiStore((s) => s.setLeftWidth);
  // Writer 正在流式写出的正文，实时展示在左侧章节预览
  const [writerDraft, setWriterDraft] = useState("");

  // 只在章节真正变化时自动展开左侧预览；挂载时沿用上次的收起状态
  const lastChapterIdRef = useRef(currentChapter?.id);
  useEffect(() => {
    const id = currentChapter?.id;
    if (id && id !== lastChapterIdRef.current) {
      setLeftVisible(true);
    }
    lastChapterIdRef.current = id;
  }, [currentChapter?.id, setLeftVisible]);

  // 选中角色或进入角色/大纲模式时自动展开左栏；挂载时不强制展开
  const lastModeRef = useRef<string>("");
  useEffect(() => {
    const key = `${character?.id ?? ""}|${characterMode}|${outlineMode}`;
    if (
      lastModeRef.current !== "" &&
      key !== lastModeRef.current &&
      (character?.id || characterMode || outlineMode)
    ) {
      setLeftVisible(true);
    }
    lastModeRef.current = key;
  }, [character?.id, characterMode, outlineMode, setLeftVisible]);

  // ───────── 左右分栏拖拽 ─────────
  const splitContainerRef = useRef<HTMLDivElement | null>(null);
  const resizeCleanupRef = useRef<(() => void) | null>(null);

  // 组件卸载时移除拖拽监听，避免残留
  useEffect(() => () => resizeCleanupRef.current?.(), []);

  const startResize = useCallback((event: React.MouseEvent) => {
    event.preventDefault();
    const container = splitContainerRef.current;
    if (!container) return;
    resizeCleanupRef.current?.();
    document.body.style.cursor = "col-resize";
    document.body.style.userSelect = "none";

    const onMove = (ev: MouseEvent) => {
      const rect = container.getBoundingClientRect();
      const min = 320;
      // 右侧至少保留 420px，左侧最多 720px
      const max = Math.max(min, Math.min(rect.width - 420, 720));
      setLeftWidth(Math.min(Math.max(ev.clientX - rect.left, min), max));
    };
    const cleanup = () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", cleanup);
      document.body.style.cursor = "";
      document.body.style.userSelect = "";
      resizeCleanupRef.current = null;
    };
    resizeCleanupRef.current = cleanup;
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", cleanup);
  }, []);

  return (
    <div ref={splitContainerRef} className="flex h-full w-full min-w-0">
      {/* ───────── 左侧：人物详情 / 章节正文 / diff ───────── */}
      {leftVisible && characterMode ? (
        <div
          style={
            !rightVisible
              ? { flex: 1, width: "auto", maxWidth: "none" }
              : leftWidth !== null
                ? { width: leftWidth }
                : undefined
          }
          className="flex h-full w-[45%] min-w-75 max-w-180 shrink-0 flex-col border-r border-theme-light bg-theme-primary/40"
        >
          <CharacterStagePanel character={character ?? null} readOnly={agentRunning} />
        </div>
      ) : leftVisible && outlineMode ? (
        <div
          style={
            !rightVisible
              ? { flex: 1, width: "auto", maxWidth: "none" }
              : leftWidth !== null
                ? { width: leftWidth }
                : undefined
          }
          className="flex h-full w-[45%] min-w-75 max-w-180 shrink-0 flex-col border-r border-theme-light bg-theme-primary/40"
        >
          <OutlineMarkdownPanel outline={outline ?? null} readOnly={agentRunning} />
        </div>
      ) : leftVisible && (currentChapter || writerDraft) ? (
        <DiffText
          rightVisible={rightVisible}
          onToggleRight={() => setRightVisible(!rightVisible)}
          streamDraft={writerDraft}
          style={
            !rightVisible
              ? { flex: 1, width: "auto", maxWidth: "none" }
              : leftWidth !== null
                ? { width: leftWidth }
                : undefined
          }
        />
      ) : null}

      {/* 左右分栏拖拽条：拖动改变宽度，双击恢复默认 */}
      {(characterMode || outlineMode || character || currentChapter || writerDraft) && leftVisible && rightVisible && (
        <div
          role="separator"
          aria-orientation="vertical"
          title="拖动调整宽度，双击恢复默认"
          onMouseDown={startResize}
          onDoubleClick={() => setLeftWidth(null)}
          className="group relative h-full w-1.5 shrink-0 cursor-col-resize"
        >
          <div
            className="absolute inset-y-0 left-1/2 w-px -translate-x-1/2"
            style={{ backgroundColor: "var(--border-light)" }}
          />
          <div className="absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-accent opacity-0 transition-opacity group-hover:opacity-100" />
        </div>
      )}

      {/* ───────── 右侧：AI 写书对话 ───────── */}
      {rightVisible && (
        <BookAgentPanel
          leftVisible={leftVisible}
          onToggleLeft={() => setLeftVisible(!leftVisible)}
          onClose={onClose}
          onRunningChange={onRunningChange}
          onWriterStream={setWriterDraft}
        />
      )}
    </div>
  );
}
