import React, { useCallback, useEffect, useState } from "react";
import {
  Button,
  Empty,
  Modal,
  Popconfirm,
  Spin,
  Tag,
  message,
} from "antd";
import {
  DeleteOutlined,
  HistoryOutlined,
  RobotOutlined,
  UndoOutlined,
  UserOutlined,
} from "@ant-design/icons";
import dayjs from "dayjs";
import { useWriterStore } from "@renderer/store/useWriterStore";
import {
  deleteChapterVersion,
  getChapterVersions,
} from "@renderer/services/book";
import type { ChapterVersion } from "@type/book";

interface ChapterVersionModalProps {
  open: boolean;
  chapterId: string | null;
  chapterTitle?: string;
  onClose: () => void;
}

const ChapterVersionModal: React.FC<ChapterVersionModalProps> = ({
  open,
  chapterId,
  chapterTitle,
  onClose,
}) => {
  const restoreChapterVersion = useWriterStore((s) => s.restoreChapterVersion);
  const [versions, setVersions] = useState<ChapterVersion[]>([]);
  const [loading, setLoading] = useState(false);
  const [restoringId, setRestoringId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!chapterId) return;
    try {
      setLoading(true);
      const list = await getChapterVersions(chapterId);
      setVersions(list);
    } catch {
      message.error("加载章节版本失败");
    } finally {
      setLoading(false);
    }
  }, [chapterId]);

  useEffect(() => {
    if (open && chapterId) {
      load();
    } else {
      setVersions([]);
    }
  }, [open, chapterId, load]);

  const handleSwitch = async (versionId: string) => {
    if (!chapterId) return;
    try {
      setRestoringId(versionId);
      await restoreChapterVersion(chapterId, versionId);
      message.success("已切换到所选版本");
      await load();
    } catch {
      message.error("切换章节版本失败");
    } finally {
      setRestoringId(null);
    }
  };

  const handleDelete = async (versionId: string) => {
    if (!chapterId) return;
    try {
      setDeletingId(versionId);
      await deleteChapterVersion(chapterId, versionId);
      message.success("版本已删除");
      await load();
    } catch {
      message.error("删除版本失败");
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      width={620}
      title={
        <div className="flex items-center gap-2">
          <HistoryOutlined className="text-accent" />
          <span>章节版本切换</span>
        </div>
      }
    >
      <div className="mb-3 text-[13px] text-theme-muted">
        {chapterTitle ? `《${chapterTitle}》` : ""}
        用户可手动新建版本，AI 生成正文时会自动创建版本，可切换到任意历史版本。
      </div>

      {loading ? (
        <div className="flex justify-center py-12">
          <Spin />
        </div>
      ) : versions.length === 0 ? (
        <Empty description="暂无版本记录" />
      ) : (
        <div className="max-h-[420px] overflow-y-auto pr-1 space-y-2">
          {versions.map((version) => {
            const isAI = version.createdBy === "ai";
            const isCurrent = version.isCurrent === 1;
            return (
              <div
                key={version.id}
                className={`flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 transition-colors ${
                  isCurrent
                    ? "border-accent-light bg-accent-light"
                    : "border-theme-light hover:bg-theme-hover"
                }`}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-[13px] font-medium text-theme-primary">
                      {dayjs(version.createdAt).format("YYYY-MM-DD HH:mm:ss")}
                    </span>
                    <Tag
                      color={isAI ? "purple" : "green"}
                      icon={isAI ? <RobotOutlined /> : <UserOutlined />}
                      className="m-0!"
                    >
                      {isAI ? "AI" : "用户"}
                    </Tag>
                    {isCurrent && (
                      <Tag color="gold" className="m-0!">
                        当前版本
                      </Tag>
                    )}
                  </div>
                  <div className="mt-1 text-[11px] text-theme-muted">
                    {version.wordCount} 字 · 版本 {version.id.slice(0, 8)}
                  </div>
                </div>
                {isCurrent ? (
                  <span className="shrink-0 text-[12px] text-theme-muted">
                    使用中
                  </span>
                ) : (
                  <div className="flex shrink-0 items-center gap-1">
                    <Popconfirm
                      title="切换到该版本？"
                      description="切换后会以该版本正文作为当前内容，之后的修改会覆盖此版本。"
                      okText="切换"
                      cancelText="取消"
                      onConfirm={() => handleSwitch(version.id)}
                    >
                      <Button
                        size="small"
                        type="text"
                        icon={<UndoOutlined />}
                        loading={restoringId === version.id}
                        className="text-accent hover:bg-accent-light!"
                      >
                        切换
                      </Button>
                    </Popconfirm>
                    <Popconfirm
                      title="删除该版本？"
                      description="该版本及其本地文件会被一并移除，且无法恢复。"
                      okText="删除"
                      cancelText="取消"
                      okButtonProps={{ danger: true }}
                      onConfirm={() => handleDelete(version.id)}
                    >
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        loading={deletingId === version.id}
                      >
                        删除
                      </Button>
                    </Popconfirm>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </Modal>
  );
};

export default ChapterVersionModal;
