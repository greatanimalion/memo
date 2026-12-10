import React, { useCallback, useEffect, useState } from "react";
import { Button, Input, Spin, message } from "antd";
import { RobotOutlined, SaveOutlined } from "@ant-design/icons";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { useBookUiStore } from "@renderer/store/bookUi";
import {
  generateBookBackground,
  getBookBackground,
  saveBookBackground,
} from "@renderer/services/book";
import type { AIKey } from "@renderer/types/common";
import { resolveModelConfig } from "@renderer/utils/helper";
import { getLocalStore } from "@renderer/utils/localStore";
import type { BookBackground } from "@type/book";

interface BackgroundField {
  key: keyof BookBackground;
  label: string;
  placeholder: string;
  rows?: number;
}

const FIELDS: BackgroundField[] = [
  { key: "genre", label: "类型", placeholder: "如：玄幻、都市、悬疑" },
  { key: "theme", label: "主题", placeholder: "如：成长与救赎" },
  { key: "era", label: "时代", placeholder: "如：架空古代、近未来" },
  { key: "worldview", label: "世界观", placeholder: "世界的规则、势力、体系", rows: 3 },
  { key: "setting", label: "设定", placeholder: "地理、组织、能力体系等", rows: 3 },
  { key: "tone", label: "基调", placeholder: "如：热血、轻松、压抑" },
  { key: "synopsis", label: "故事梗概", placeholder: "简述故事的核心走向", rows: 4 },
];

const BackgroundPanel: React.FC<{ readOnly?: boolean }> = ({
  readOnly = false,
}) => {
  const bookId = useWriterStore((s) => s.book.id);
  const [form, setForm] = useState<Partial<BookBackground>>({});
  const setBackgroundDraft = useBookUiStore((s) => s.setBackgroundDraft);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [generating, setGenerating] = useState(false);

  const load = useCallback(async () => {
    if (!bookId) return;
    try {
      setLoading(true);
      const bg = await getBookBackground(bookId);
      // 有未保存草稿时优先恢复草稿，避免切页后丢失正在编辑的内容
      const draft = useBookUiStore.getState().backgroundDraft;
      setForm(draft ?? bg ?? {});
    } catch {
      message.error("加载背景设定失败");
    } finally {
      setLoading(false);
    }
  }, [bookId]);

  useEffect(() => {
    load();
  }, [load]);

  const handleChange = (key: keyof BookBackground, value: string) => {
    const next = { ...form, [key]: value };
    setForm(next);
    setBackgroundDraft(next);
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await saveBookBackground(bookId, form);
      setBackgroundDraft(null);
      message.success("背景已保存");
    } catch {
      message.error("保存失败");
    } finally {
      setSaving(false);
    }
  };

  /** 读取「APIKey管理」中选中的模型配置。 */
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

  /** 根据书籍标题、简介、大纲、角色与现有设定生成背景内容。 */
  const handleGenerate = async () => {
    if (!bookId || generating) return;
    const config = resolveAgentConfig();
    if (!config) return;

    setGenerating(true);
    try {
      const current = FIELDS.map((field) => {
        const value = ((form[field.key] as string) || "").trim();
        return value ? `- ${field.label}：${value}` : "";
      })
        .filter(Boolean)
        .join("\n");
      const generated = await generateBookBackground(bookId, {
        ...config,
        prompt: current
          ? `以下是当前表单已有内容，请在此基础上补全与细化：\n${current}`
          : undefined,
      });
      const next = { ...form, ...generated };
      setForm(next);
      setBackgroundDraft(next);
      message.success("AI 背景已生成，请确认后保存");
    } catch (error: any) {
      message.error(error?.message || "生成失败，请稍后重试");
    } finally {
      setGenerating(false);
    }
  };

  if (loading) {
    return (
      <div className="flex justify-center py-10">
        <Spin size="small" />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      {FIELDS.map((field) => (
        <div key={field.key}>
          <div className="text-xs text-theme-muted mb-1">{field.label}</div>
          {field.rows ? (
            <Input.TextArea
              value={(form[field.key] as string) || ""}
              onChange={(e) => handleChange(field.key, e.target.value)}
              placeholder={field.placeholder}
              rows={field.rows}
              disabled={readOnly}
              className="resize-none text-[13px]"
            />
          ) : (
            <Input
              size="small"
              value={(form[field.key] as string) || ""}
              onChange={(e) => handleChange(field.key, e.target.value)}
              placeholder={field.placeholder}
              disabled={readOnly}
            />
          )}
        </div>
      ))}

      <div className="flex items-center gap-2">
        <Button
          size="small"
          icon={<RobotOutlined />}
          loading={generating}
          disabled={readOnly || generating}
          onClick={() => void handleGenerate()}
          className="flex-1 rounded-lg"
        >
          AI生成
        </Button>
        <Button
          type="primary"
          size="small"
          icon={<SaveOutlined />}
          loading={saving}
          disabled={readOnly || generating}
          onClick={handleSave}
          className="flex-1 rounded-lg"
        >
          保存背景
        </Button>
      </div>
    </div>
  );
};

export default BackgroundPanel;
