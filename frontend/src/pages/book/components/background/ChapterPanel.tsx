import React, { useState } from "react";
import { Button, Input, Modal, Popconfirm, Popover, message } from "antd";
import {
  PlusOutlined,
  FolderOpenOutlined,
  FolderOutlined,
  DeleteOutlined,
  FileAddOutlined,
  FileTextOutlined,
  HistoryOutlined,
  MoreOutlined,
} from "@ant-design/icons";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { validateSafeName } from "@renderer/utils";
import ChapterVersionModal from "./ChapterVersionModal";

interface ChapterMoreMenuProps {
  chapterId: string;
  chapterTitle: string;
  onDelete: (chapterId: string, chapterTitle: string) => void;
  onCreateVersion: (chapterId: string) => void;
  onShowVersions: (chapter: { id: string; title: string }) => void;
}

const ChapterMoreMenu: React.FC<ChapterMoreMenuProps> = ({
  chapterId,
  chapterTitle,
  onDelete,
  onCreateVersion,
  onShowVersions,
}) => {
  const [open, setOpen] = useState(false);
  return (
    <Popover
      open={open}
      onOpenChange={setOpen}
      trigger="click"
      placement="bottomRight"
      content={
        <div
          className="flex flex-col gap-0.5"
          onClick={(e) => e.stopPropagation()}
        >
          <Button
            type="text"
            size="small"
            icon={<FileAddOutlined />}
            onClick={() => {
              setOpen(false);
              onCreateVersion(chapterId);
            }}
            className="justify-start!"
          >
            新建版本
          </Button>
          <Button
            type="text"
            size="small"
            icon={<HistoryOutlined />}
            onClick={() => {
              setOpen(false);
              onShowVersions({ id: chapterId, title: chapterTitle });
            }}
            className="justify-start!"
          >
            版本切换
          </Button>
          <Button
            type="text"
            size="small"
            danger
            icon={<DeleteOutlined />}
            onClick={() => {
              setOpen(false);
              onDelete(chapterId, chapterTitle);
            }}
            className="justify-start!"
          >
            删除
          </Button>
        </div>
      }
    >
      <Button
        size="small"
        type="text"
        icon={<MoreOutlined className="text-[12px]" />}
        onClick={(e) => e.stopPropagation()}
        className="text-theme-muted hover:text-accent hover:bg-accent-light rounded-md w-6 h-6 min-w-0 shrink-0"
      />
    </Popover>
  );
};

const ChapterPanel: React.FC = () => {
  const [editingVolumeId, setEditingVolumeId] = useState<string | null>(null);
  const [editingVolumeTitle, setEditingVolumeTitle] = useState("");
  const [versionChapter, setVersionChapter] = useState<{
    id: string;
    title: string;
  } | null>(null);

  const book = useWriterStore((s) => s.book);
  const currentChapter = useWriterStore((s) => s.currentChapter);
  const setCurrentChapter = useWriterStore((s) => s.setCurrentChapter);
  const selectedVolumeId = useWriterStore((s) => s.selectedVolumeId);
  const setSelectedVolumeId = useWriterStore((s) => s.setSelectedVolumeId);
  const addChapter = useWriterStore((s) => s.addChapter);
  const addVolume = useWriterStore((s) => s.addVolume);
  const deleteVolume = useWriterStore((s) => s.deleteVolume);
  const deleteChapter = useWriterStore((s) => s.deleteChapter);
  const createChapterVersion = useWriterStore((s) => s.createChapterVersion);
  const saveCurrentChapter = useWriterStore((s) => s.saveCurrentChapter);
  const updateVolumeTitle = useWriterStore((s) => s.updateVolumeTitle);

  const ungroupedChapters = book.chapters.filter((c) => !c.volumeId);

  const getChaptersByVolume = (volumeId: string) => {
    return book.chapters.filter((c) => c.volumeId === volumeId);
  };

  const toggleVolume = (volumeId: string) => {
    setSelectedVolumeId(selectedVolumeId === volumeId ? null : volumeId);
  };

  const startEditVolume = (volume: { id: string; title: string }) => {
    setEditingVolumeId(volume.id);
    setEditingVolumeTitle(volume.title);
  };

  const saveVolumeTitle = () => {
    if (editingVolumeId) {
      const title = editingVolumeTitle.trim();
      const titleError = validateSafeName(title, "卷名");
      if (titleError) {
        message.error(titleError);
        return;
      }
      updateVolumeTitle(editingVolumeId, title);
    }
    setEditingVolumeId(null);
    setEditingVolumeTitle("");
  };

  const handleAddChapter = (volumeId?: string) => {
    addChapter(volumeId);
  };

  const handleCreateVersion = async (chapterId: string) => {
    try {
      if (currentChapter?.id === chapterId) {
        await saveCurrentChapter();
      }
      await createChapterVersion(chapterId);
      message.success("已创建新版本");
    } catch {
      message.error("创建新版本失败");
    }
  };

  const confirmDeleteChapter = (chapterId: string, chapterTitle: string) => {
    Modal.confirm({
      title: "确认删除章节",
      content: `删除《${chapterTitle}》后无法恢复，是否继续？`,
      okText: "删除",
      cancelText: "取消",
      okButtonProps: { danger: true },
      onOk: () => deleteChapter(chapterId),
    });
  };

  return (
    <>
      {/* 新建章节 / 新建分卷 */}
      <div className="px-2 mb-3 flex items-center gap-2">
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined className="text-xs" />}
          onClick={() => addChapter()}
        >
          新建章节
        </Button>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined className="text-xs" />}
          onClick={addVolume}
        >
          新建分卷
        </Button>
      </div>
      {/* 未分组章节 */}
      {ungroupedChapters.length > 0 && (
        <div>
          <div className="text-[11px] font-medium text-theme-muted uppercase tracking-wider mb-1.5 px-2">
            未分组
          </div>
          {ungroupedChapters.map((chapter, i) => (
            <div
              key={chapter.id}
              onClick={() => setCurrentChapter(chapter.id)}
              className={`flex items-center gap-2 px-2.5 py-2 mb-0.5 rounded-lg cursor-pointer transition-all duration-150 ${
                currentChapter?.id === chapter.id
                  ? "bg-accent-light text-accent shadow-theme-sm"
                  : "hover:bg-theme-hover text-theme-secondary hover:text-theme-primary"
              }`}
            >
              <FileTextOutlined
                className={`text-xs shrink-0 ${
                  currentChapter?.id === chapter.id
                    ? "text-accent"
                    : "text-theme-muted"
                }`}
              />
              <span className="text-[13px] truncate flex-1">{chapter.title}</span>
              <span className="text-[10px] text-theme-muted shrink-0">
                {chapter.wordCount || 0}字
              </span>
              <ChapterMoreMenu
                chapterId={chapter.id}
                chapterTitle={chapter.title}
                onDelete={confirmDeleteChapter}
                onCreateVersion={handleCreateVersion}
                onShowVersions={setVersionChapter}
              />
            </div>
          ))}
        </div>
      )}
      {/* 分卷 */}
      {book.volumes.length > 0 && (
        <div>
          {book.volumes.map((volume) => {
            const isExpanded = selectedVolumeId === volume.id;
            const volumeChapters = getChaptersByVolume(volume.id);
            return (
              <div key={volume.id} className="mb-1">
                {/* 分卷标题 */}
                <div
                  className={`flex items-center gap-2 px-2.5 py-2 rounded-lg cursor-pointer transition-all duration-150 ${
                    isExpanded ? "bg-accent-light/60" : "hover:bg-theme-hover"
                  }`}
                  onClick={() => toggleVolume(volume.id)}
                >
                  {isExpanded ? (
                    <FolderOpenOutlined className="text-sm text-accent shrink-0" />
                  ) : (
                    <FolderOutlined className="text-sm text-theme-muted shrink-0" />
                  )}
                  {editingVolumeId === volume.id ? (
                    <Input
                      size="small"
                      value={editingVolumeTitle}
                      onChange={(e) => setEditingVolumeTitle(e.target.value)}
                      onBlur={saveVolumeTitle}
                      onPressEnter={saveVolumeTitle}
                      className="flex-1 rounded-md! border-accent-light! text-sm!"
                      autoFocus
                    />
                  ) : (
                    <span
                      className="flex-1 text-[13px] font-medium text-theme-primary truncate"
                      onDoubleClick={() => startEditVolume(volume)}
                    >
                      {volume.title}
                    </span>
                  )}
                  {editingVolumeId !== volume.id && (
                    <div className="flex items-center gap-0.5">
                      <Button
                        size="small"
                        type="text"
                        icon={<PlusOutlined className="text-[10px]" />}
                        onClick={(e) => {
                          e.stopPropagation();
                          handleAddChapter(volume.id);
                        }}
                        className="text-theme-muted hover:text-accent hover:bg-accent-light rounded-md w-6 h-6 min-w-0"
                      />
                      <Popconfirm
                        title="确认删除分卷"
                        description="分卷下的章节将一并移除，删除后无法恢复，是否继续？"
                        onConfirm={(e) => {
                          e?.stopPropagation();
                          deleteVolume(volume.id);
                        }}
                        onCancel={(e) => e?.stopPropagation()}
                        okText="删除"
                        cancelText="取消"
                        okButtonProps={{ danger: true }}
                      >
                        <Button
                          size="small"
                          type="text"
                          icon={<DeleteOutlined className="text-[10px]" />}
                          onClick={(e) => e.stopPropagation()}
                          className="text-theme-muted hover:text-error hover:bg-error/10 rounded-md w-6 h-6 min-w-0"
                        />
                      </Popconfirm>
                    </div>
                  )}
                </div>
                {/* 分卷下的章节 */}
                {isExpanded && volumeChapters.length > 0 && (
                  <div className="ml-3 pl-2 border-l border-accent-light mt-0.5">
                    {volumeChapters.map((chapter) => (
                      <div
                        key={chapter.id}
                        onClick={() => setCurrentChapter(chapter.id)}
                        className={`flex items-center gap-2 px-2.5 py-1.5 mb-0.5 rounded-md cursor-pointer transition-all duration-150 ${
                          currentChapter?.id === chapter.id
                            ? "bg-accent-light text-accent"
                            : "hover:bg-theme-hover text-theme-secondary hover:text-theme-primary"
                        }`}
                      >
                        <FileTextOutlined
                          className={`text-[10px] shrink-0 ${
                            currentChapter?.id === chapter.id
                              ? "text-accent"
                              : "text-theme-muted"
                          }`}
                        />
                        <span className="text-[13px] truncate flex-1">
                          {chapter.title}
                        </span>
                        <span className="text-[10px] text-theme-muted shrink-0">
                          {chapter.wordCount || 0}字
                        </span>
                        <ChapterMoreMenu
                          chapterId={chapter.id}
                          chapterTitle={chapter.title}
                          onDelete={confirmDeleteChapter}
                          onCreateVersion={handleCreateVersion}
                          onShowVersions={setVersionChapter}
                        />
                      </div>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <ChapterVersionModal
        open={!!versionChapter}
        chapterId={versionChapter?.id ?? null}
        chapterTitle={versionChapter?.title}
        onClose={() => setVersionChapter(null)}
      />
    </>
  );
};

export default ChapterPanel;
