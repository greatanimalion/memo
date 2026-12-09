import React, { useEffect, useState } from "react";
import { Button, Empty, Input, Segmented, Tag, message } from "antd";
import { SaveOutlined } from "@ant-design/icons";
import { XMarkdown } from "@ant-design/x-markdown";
import { updateOutline } from "@renderer/services/book";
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

  return (
    <div className="flex-1 min-w-0 flex flex-col bg-theme-primary">
      {/* 标题栏 */}
      <div className="px-4 py-2.5 border-b border-theme-light flex items-center gap-2 shrink-0">
        {outline && (
          <>
            <span className="text-sm font-semibold text-theme-primary">
              {outline.title || "未命名大纲"}
            </span>
            {readOnly && <Tag className="m-0 text-[10px]">Agent模式·只读</Tag>}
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
        <div className="flex-1 min-h-0 flex items-center justify-center">
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description={
              <span className="text-xs text-theme-muted">暂无大纲</span>
            }
          />
        </div>
      ) : mode === "raw" ? (
        <div className="flex-1 min-h-0 p-3 flex">
          <textarea
            value={content}
            onChange={(e) => setContent(e.target.value)}
            placeholder="用 Markdown 语法编辑大纲原文"
            disabled={readOnly}
            className="flex-1 text-[13px] outline-none"
            style={{ height: "100%", resize: "none" }}
          />
        </div>
      ) : (
        <div className="flex-1 min-h-0  p-3">
          {content ? (
            <div className="text-[13px] leading-7 text-theme-secondary">
              <XMarkdown content={content} />
            </div>
          ) : (
            <div className="text-sm italic text-theme-muted">暂无内容</div>
          )}
        </div>
      )}
    </div>
  );
};

export default OutlineMarkdownPanel;
