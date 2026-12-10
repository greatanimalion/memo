import React, { useEffect, useState } from "react";
import { Button, Empty, Input, Modal, Segmented, Tag, message } from "antd";
import { FileTextOutlined, SaveOutlined } from "@ant-design/icons";
import { XMarkdown } from "@ant-design/x-markdown";
import { generateBookOutline, updateOutline } from "@renderer/services/book";
import { useWriterStore } from "@renderer/store/useWriterStore";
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

/** 右侧大纲内容：Markdown 只读预览 / 原文可编辑 */
const OutlineMarkdownPanel: React.FC<OutlineMarkdownPanelProps> = ({
  outline,
  readOnly = false,
}) => {
  const [mode, setMode] = useState<ViewMode>("raw");
  const [content, setContent] = useState(outline?.content || "");
  const [savedContent, setSavedContent] = useState(outline?.content || "");
  const [saving, setSaving] = useState(false);
  // AI 大纲编写：根据作品设定生成全书大纲并创建主线/支线
  const [outlineOpen, setOutlineOpen] = useState(false);
  const [outlinePrompt, setOutlinePrompt] = useState("");
  const [outlineGenerating, setOutlineGenerating] = useState(false);
  // 切换大纲时重置内容与视图（默认原文模式）
  useEffect(() => {
    setMode("raw");
    setContent(outline?.content || "");
    setSavedContent(outline?.content || "");
  }, [outline?.id]);


  const handleSave = async () => {
    if (!outline || saving) return;
    setSaving(true);
    try {
      await updateOutline(outline.id, { content });
      setSavedContent(content);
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
    try {
      await generateBookOutline(bookId, {
        prompt: outlinePrompt.trim(),
        ...config,
      });
      message.success("大纲与主线已生成");
      setOutlineOpen(false);
      setOutlinePrompt("");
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
        onCancel={() => setOutlineOpen(false)}
        okText="生成大纲"
        cancelText="取消"
        confirmLoading={outlineGenerating}
        width={520}
        destroyOnHidden
      >
        <div className="flex flex-col gap-2">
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
              onChange={(e) => setContent(e.target.value)}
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
