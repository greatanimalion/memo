import React, { useCallback, useEffect, useState } from "react";
import {
  Button,
  Empty,
  Input,
  Modal,
  Popconfirm,
  Select,
  Spin,
  Tag,
  message,
} from "antd";
import { DeleteOutlined, EditOutlined, PlusOutlined } from "@ant-design/icons";
import { useWriterStore } from "@renderer/store/useWriterStore";
import {
  getOutlines,
  createOutline,
  updateOutline,
  deleteOutline,
} from "@renderer/services/book";
import type { Outline, OutlineLevel } from "@type/book";

const LEVEL_OPTIONS: { value: OutlineLevel; label: string }[] = [
  { value: "book", label: "总纲" },
  { value: "volume", label: "卷纲" },
  { value: "chapter", label: "章纲" },
];

const LEVEL_LABEL: Record<OutlineLevel, string> = {
  book: "总纲",
  volume: "卷纲",
  chapter: "章纲",
};

const LEVEL_COLOR: Record<OutlineLevel, string> = {
  book: "purple",
  volume: "blue",
  chapter: "green",
};

interface OutlinePanelProps {
  /** AI 写书模式下只读：不可新建/编辑/删除 */
  readOnly?: boolean;
  selectedOutlineId: string | null;
  onSelectOutline: (outline: Outline | null) => void;
}

const OutlinePanel: React.FC<OutlinePanelProps> = ({
  readOnly = false,
  selectedOutlineId,
  onSelectOutline,
}) => {
  const bookId = useWriterStore((s) => s.book.id);
  const [outlines, setOutlines] = useState<Outline[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<Outline | null>(null);
  const [title, setTitle] = useState("");
  const [content, setContent] = useState("");
  const [level, setLevel] = useState<OutlineLevel>("chapter");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!bookId) return;
    try {
      setLoading(true);
      setOutlines(await getOutlines(bookId));
    } catch {
      message.error("加载大纲失败");
    } finally {
      setLoading(false);
    }
  }, [bookId]);

  useEffect(() => {
    load();
  }, [load]);

  // AI 大纲编写完成后刷新列表
  useEffect(() => {
    const onUpdated = () => {
      void load();
    };
    window.addEventListener("book-outline-updated", onUpdated);
    return () =>
      window.removeEventListener("book-outline-updated", onUpdated);
  }, [load]);

  // 大纲列表为空时清空选中；有数据时恢复上次选中的大纲，找不到则选中第一个
  useEffect(() => {
    if (outlines.length === 0) {
      if (selectedOutlineId) {
        onSelectOutline(null);
      }
      return;
    }
    const target =
      outlines.find((item) => item.id === selectedOutlineId) || outlines[0];
    onSelectOutline(target);
  }, [outlines, selectedOutlineId, onSelectOutline]);

  const openCreate = () => {
    setEditing(null);
    setTitle("");
    setContent("");
    setLevel("chapter");
    setModalOpen(true);
  };

  const openEdit = (outline: Outline) => {
    if (readOnly) return;
    setEditing(outline);
    setTitle(outline.title);
    setContent(outline.content);
    setLevel(outline.level);
    setModalOpen(true);
  };

  const handleSave = async () => {
    const nextTitle = title.trim();
    if (!nextTitle) {
      message.error("请输入大纲标题");
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        await updateOutline(editing.id, { title: nextTitle, content, level });
      } else {
        await createOutline(bookId, {
          title: nextTitle,
          content,
          level,
          sortOrder: outlines.length,
          status: "planned",
        });
      }
      message.success("已保存");
      setModalOpen(false);
      load();
    } catch {
      message.error("保存失败");
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteOutline(id);
      message.success("已删除");
      load();
    } catch {
      message.error("删除失败");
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
    <div className="flex flex-col gap-2">
      {!readOnly && (
        <Button
          size="small"
          icon={<PlusOutlined className="text-xs" />}
          onClick={openCreate}
          className="w-full border-dashed border-theme-light hover:border-accent hover:bg-accent-light/50 hover:text-accent text-theme-muted rounded-lg transition-all"
        >
          新建大纲
        </Button>
      )}

      {outlines.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          className="py-8"
          description={<span className="text-xs text-theme-muted">暂无大纲</span>}
        />
      ) : (
        outlines.map((outline) => {
          const isSelected = selectedOutlineId === outline.id;
          return (
          <div
            key={outline.id}
            onClick={() => onSelectOutline(outline)}
            className={`group rounded-lg border px-2.5 py-2 cursor-pointer transition-colors ${
              isSelected
                ? "border-accent bg-accent-light/40"
                : "border-theme-light bg-theme-secondary/30 hover:border-accent"
            }`}
          >
            <div className="flex items-center gap-1.5">
              <Tag
                color={LEVEL_COLOR[outline.level] || "default"}
                className="m-0 shrink-0 rounded-md px-1 text-[10px] leading-4"
              >
                {LEVEL_LABEL[outline.level] || outline.level}
              </Tag>
              <span className="flex-1 text-[13px] font-medium text-theme-primary truncate">
                {outline.title || "未命名大纲"}
              </span>
              <Button
                size="small"
                type="text"
                icon={<EditOutlined className="text-[10px]" />}
                disabled={readOnly}
                onClick={(e) => {
                  e.stopPropagation();
                  openEdit(outline);
                }}
                className="text-theme-muted hover:text-accent hover:bg-accent-light rounded-md w-6 h-6 min-w-0 shrink-0"
              />
              <Popconfirm
                title="确认删除这条大纲？"
                onConfirm={(e) => {
                  e?.stopPropagation();
                  handleDelete(outline.id);
                }}
                onCancel={(e) => e?.stopPropagation()}
                okText="删除"
                cancelText="取消"
                okButtonProps={{ danger: true }}
              >
                <Button
                  size="small"
                  type="text"
                  disabled={readOnly}
                  icon={<DeleteOutlined className="text-[10px]" />}
                  onClick={(e) => e.stopPropagation()}
                  className="text-theme-muted hover:text-error hover:bg-error/10 rounded-md w-6 h-6 min-w-0 shrink-0"
                />
              </Popconfirm>
            </div>
            {outline.content && (
              <div className="mt-1 text-[11px] leading-4 text-theme-muted line-clamp-2">
                {outline.content}
              </div>
            )}
          </div>
          );
        })
      )}

      <Modal
        title={editing ? "编辑大纲" : "新建大纲"}
        open={modalOpen}
        onOk={handleSave}
        onCancel={() => setModalOpen(false)}
        okText="保存"
        cancelText="取消"
        confirmLoading={saving}
        width={420}
        destroyOnHidden
      >
        <div className="flex flex-col gap-3">
          <div>
            <div className="text-xs text-theme-muted mb-1">层级</div>
            <Select
              value={level}
              onChange={setLevel}
              options={LEVEL_OPTIONS}
              className="w-full"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">标题</div>
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="请输入大纲标题"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">内容</div>
            <Input.TextArea
              value={content}
              onChange={(e) => setContent(e.target.value)}
              placeholder="请输入大纲内容"
              rows={5}
              className="resize-none"
            />
          </div>
        </div>
      </Modal>
    </div>
  );
};

export default OutlinePanel;
