import React, { useCallback, useEffect, useState } from "react";
import { Button, Input, Spin, message } from "antd";
import { SaveOutlined } from "@ant-design/icons";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { getBookBackground, saveBookBackground } from "@renderer/services/book";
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
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!bookId) return;
    try {
      setLoading(true);
      const bg = await getBookBackground(bookId);
      setForm(bg || {});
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
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await saveBookBackground(bookId, form);
      message.success("背景已保存");
    } catch {
      message.error("保存失败");
    } finally {
      setSaving(false);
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

      <Button
        type="primary"
        size="small"
        icon={<SaveOutlined />}
        loading={saving}
        disabled={readOnly}
        onClick={handleSave}
        className="w-full rounded-lg"
      >
        保存背景
      </Button>
    </div>
  );
};

export default BackgroundPanel;
