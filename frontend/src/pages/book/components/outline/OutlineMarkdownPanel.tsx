import React, { useEffect, useState } from "react";
import { Button, Empty, Input, Modal, Segmented, Tag, message } from "antd";
import { SaveOutlined } from "@ant-design/icons";
import { XMarkdown } from "@ant-design/x-markdown";
import { streamBookOutline, updateOutline } from "@renderer/services/book";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { useBookUiStore } from "@renderer/store/bookUi";
import type { AIKey } from "@renderer/types/common";
import { resolveModelConfig } from "@renderer/utils/helper";
import { getLocalStore } from "@renderer/utils/localStore";
import type { Outline } from "@type/book";

interface OutlineMarkdownPanelProps {
  outline: Outline | null;
  /** AI 写书模式下只读 */
  readOnly?: boolean;
}
type ViewMode = "markdown" | "raw";

/** 生成大纲时的等待文案，模拟 AI 逐字思考的过程。 */
const OUTLINE_THINKING_LINES = [
  "正在读取作品背景与人物档案…",
  "正在梳理故事主线与支线…",
  "正在设计全书结构与章节节奏…",
  "正在生成大纲并创建主线…",
];

/** 右侧大纲内容：Markdown 只读预览 / 原文可编辑 */
const OutlineMarkdownPanel: React.FC<OutlineMarkdownPanelProps> = ({
  outline,
  readOnly = false,
}) => {
  // 视图模式与未保存草稿存在全局 store，切换页面后返回时保留
  const mode = useBookUiStore((s) => s.outlineViewMode);
  const setMode = useBookUiStore((s) => s.setOutlineViewMode);
  const setOutlineDraft = useBookUiStore((s) => s.setOutlineDraft);
  const clearOutlineDraft = useBookUiStore((s) => s.clearOutlineDraft);
  const [content, setContent] = useState(outline?.content || "");
  const [savedContent, setSavedContent] = useState(outline?.content || "");
  const [saving, setSaving] = useState(false);
  // AI 大纲编写：根据作品设定生成全书大纲并创建主线/支线
  const [outlineOpen, setOutlineOpen] = useState(false);
  const [outlinePrompt, setOutlinePrompt] = useState("");
  const [outlineGenerating, setOutlineGenerating] = useState(false);
  // 流式生成的大纲正文，边生成边展示
  const [streamText, setStreamText] = useState("");
  // 打字机效果：逐字展示等待文案
  const [typedText, setTypedText] = useState("");
  const [thinkingIndex, setThinkingIndex] = useState(0);
  const [charIndex, setCharIndex] = useState(0);
  const [linePausing, setLinePausing] = useState(false);

  useEffect(() => {
    if (!outlineGenerating) {
      setTypedText("");
      setThinkingIndex(0);
      setCharIndex(0);
      setLinePausing(false);
      return;
    }
    const line =
      OUTLINE_THINKING_LINES[thinkingIndex % OUTLINE_THINKING_LINES.length];
    if (linePausing) {
      const timer = setTimeout(() => {
        setLinePausing(false);
        setThinkingIndex((i) => i + 1);
        setCharIndex(0);
        setTypedText("");
      }, 700);
      return () => clearTimeout(timer);
    }
    if (charIndex >= line.length) {
      setLinePausing(true);
      return;
    }
    const timer = setTimeout(() => {
      setCharIndex((i) => i + 1);
      setTypedText(line.slice(0, charIndex + 1));
    }, 45);
    return () => clearTimeout(timer);
  }, [outlineGenerating, thinkingIndex, charIndex, linePausing]);

  // 切换大纲时恢复该大纲的未保存草稿，没有草稿则用已保存内容
  useEffect(() => {
    const draft = useBookUiStore.getState().outlineDraft;
    setContent(
      draft && draft.id === outline?.id ? draft.content : outline?.content || "",
    );
    setSavedContent(outline?.content || "");
  }, [outline?.id, outline?.content]);


  const handleSave = async () => {
    if (!outline || saving) return;
    setSaving(true);
    try {
      await updateOutline(outline.id, { content });
      setSavedContent(content);
      clearOutlineDraft();
      message.success("大纲已保存");
    } catch {
      message.error("保存失败");
    } finally {
      setSaving(false);
    }
  };

  /** 读取「APIKey管理」中选中的模型配置，供大纲编写复用。 */
  const resolveAgentConfig = () => {
    const aiKeys = (getLocalStore<AIKey[]>("model")?.value || []) as AIKey[];
    const selected = getLocalStore<string>("selectedAI")?.value || "";
    const chosen = aiKeys.find((item) => item.model === selected) || aiKeys[0];
    if (!chosen?.model || !chosen.key) {
      message.warning("请先在「APIKey管理」中配置模型密钥");
      return null;
    }
    const config = resolveModelConfig(chosen.model);
    return { model: config.model, baseUrl: config.url, apiKey: chosen.key };
  };

  /** 生成全书大纲并创建主线/支线，完成后通知大纲列表刷新。 */
  const handleGenerateOutline = async () => {
    if (outlineGenerating) return;
    const bookId = useWriterStore.getState().book?.id;
    if (!bookId) {
      message.warning("请先打开一本书");
      return;
    }
    const config = resolveAgentConfig();
    if (!config) return;

    setOutlineGenerating(true);
    setStreamText("");
    try {
      await streamBookOutline(
        bookId,
        {
          prompt: outlinePrompt.trim(),
          ...config,
        },
        {
          onDelta: (text) => setStreamText((prev) => prev + text),
        },
      );
      message.success("大纲与主线已生成");
      setOutlineOpen(false);
      setOutlinePrompt("");
      setStreamText("");
      window.dispatchEvent(new CustomEvent("book-outline-updated"));
    } catch (error: any) {
      message.error(error?.message || "生成失败，请稍后重试");
    } finally {
      setOutlineGenerating(false);
    }
  };

  return (
    <>
      <Modal
        title="AI 大纲编写"
        open={outlineOpen}
        onOk={() => void handleGenerateOutline()}
        onCancel={() => {
          if (!outlineGenerating) setOutlineOpen(false);
        }}
        okText="生成大纲"
        cancelText="取消"
        confirmLoading={outlineGenerating}
        closable={!outlineGenerating}
        maskClosable={!outlineGenerating}
        cancelButtonProps={{ disabled: outlineGenerating }}
        width={520}
        destroyOnHidden
      >
        <div className="flex flex-col gap-2">
          {outlineGenerating ? (
            <div className="flex flex-col gap-3 py-2">
              {streamText ? (
                <div className="max-h-80 overflow-y-auto whitespace-pre-wrap rounded-lg border border-theme-light bg-theme-secondary/30 p-3 text-[12px] leading-6 text-theme-secondary">
                  {streamText}
                  <span className="animate-pulse text-accent">▍</span>
                </div>
              ) : (
                <>
                  <div className="flex min-h-6 items-center gap-1 text-sm text-theme-secondary">
                    <span>{typedText}</span>
                    <span className="animate-pulse text-accent">▍</span>
                  </div>
                  <div className="flex flex-col gap-2">
                    <div className="h-2 w-full animate-pulse rounded bg-theme-light" />
                    <div className="h-2 w-4/5 animate-pulse rounded bg-theme-light" />
                    <div className="h-2 w-3/5 animate-pulse rounded bg-theme-light" />
                  </div>
                </>
              )}
              <div className="text-xs text-theme-muted">
                正在流式生成，完成后会自动刷新大纲列表。
              </div>
            </div>
          ) : (
            <>
              <div className="text-xs text-theme-muted">
                将根据作品背景与已有角色生成全书大纲，并创建主线/支线。重复生成会更新总纲、跳过同名主线。
              </div>
              <Input.TextArea
                value={outlinePrompt}
                onChange={(e) => setOutlinePrompt(e.target.value)}
                placeholder="补充写作要求（可选），例如：三幕式结构，主线围绕主角复仇展开"
                rows={4}
                className="resize-none"
              />
            </>
          )}
        </div>
      </Modal>
      <div className="grid h-full w-full min-h-0 grid-rows-[auto_minmax(0,1fr)] overflow-hidden bg-theme-primary">
        {/* 标题栏 */}
        <div className="flex items-center gap-2 border-b border-theme-light px-4 py-2.5">
          {outline && (
            <>
              <span className="text-sm font-semibold text-theme-primary">
                {outline.title || "未命名大纲"}
              </span>
              {readOnly && (
                <Tag className="m-0 text-[10px]">Agent模式·只读</Tag>
              )}
            </>
          )}
          <div className="flex-1" />
          <Segmented
            size="small"
            value={mode}
            onChange={(value) => setMode(value as ViewMode)}
            options={[
              { label: "原文", value: "raw" },
              { label: "Markdown", value: "markdown" },
            ]}
          />

          <Button
            type="text"
            size="small"
            disabled={readOnly || outlineGenerating}
            onClick={() => setOutlineOpen(true)}
            title="根据作品设定生成全书大纲并创建主线"
          >
            AI大纲编写
          </Button>
          <Button
            type="primary"
            size="small"
            icon={<SaveOutlined />}
            loading={saving}
            disabled={readOnly || mode === "markdown"}
            onClick={() => void handleSave()}
          >
            保存
          </Button>
        </div>

        {/* 内容区 */}
        {!outline ? (
          <div className="flex min-h-0 items-center justify-center overflow-hidden">
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={
                <span className="text-xs text-theme-muted">暂无大纲</span>
              }
            />
          </div>
        ) : mode === "raw" ? (
          <div className="min-h-0 overflow-hidden">
            <textarea
              value={content}
              onChange={(e) => {
                const next = e.target.value;
                setContent(next);
                if (outline) setOutlineDraft(outline.id, next);
              }}
              placeholder="用 Markdown 语法编辑大纲原文"
              disabled={readOnly}
              className="h-full w-full resize-none text-[13px] outline-none p-3"
            />
          </div>
        ) : (
          <div className="min-h-0 overflow-y-auto overflow-x-hidden p-3">
            {content ? (
              <div className="text-[13px] leading-7 text-theme-secondary wrap-break-word [&_pre]:overflow-x-auto [&_pre]:max-w-full [&_table]:block [&_table]:max-w-full [&_table]:overflow-x-auto [&_img]:max-w-full [&_code]:break-words">
                <XMarkdown content={content} />
              </div>
            ) : (
              <div className="text-sm italic text-theme-muted">暂无内容</div>
            )}
          </div>
        )}
      </div>
    </>
  );
};

export default OutlineMarkdownPanel;
