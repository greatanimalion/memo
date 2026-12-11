import React, { useState } from "react";
import { Button, Input, Popconfirm, message } from "antd";
import {
  PlusOutlined,
  FolderOpenOutlined,
  FolderOutlined,
  DeleteOutlined,
  FileTextOutlined,
} from "@ant-design/icons";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { validateSafeName } from "@renderer/utils";

const ChapterPanel: React.FC = () => {
  const [editingVolumeId, setEditingVolumeId] = useState<string | null>(null);
  const [editingVolumeTitle, setEditingVolumeTitle] = useState("");

  const book = useWriterStore((s) => s.book);
  const currentChapter = useWriterStore((s) => s.currentChapter);
  const setCurrentChapter = useWriterStore((s) => s.setCurrentChapter);
  const selectedVolumeId = useWriterStore((s) => s.selectedVolumeId);
  const setSelectedVolumeId = useWriterStore((s) => s.setSelectedVolumeId);
  const addChapter = useWriterStore((s) => s.addChapter);
  const addVolume = useWriterStore((s) => s.addVolume);
  const deleteVolume = useWriterStore((s) => s.deleteVolume);
  const deleteChapter = useWriterStore((s) => s.deleteChapter);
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
              <Popconfirm
                title="确认删除"
                description="删除后无法恢复，是否继续？"
                onConfirm={(e) => {
                  e?.stopPropagation();
                  deleteChapter(chapter.id);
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
                  className="text-theme-muted hover:text-error hover:bg-error/10 rounded-md w-6 h-6 min-w-0 shrink-0"
                />
              </Popconfirm>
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
                        <Popconfirm
                          title="确认删除"
                          description="删除后无法恢复，是否继续？"
                          onConfirm={(e) => {
                            e?.stopPropagation();
                            deleteChapter(chapter.id);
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
                            className="text-theme-muted hover:text-error hover:bg-error/10 rounded-md w-6 h-6 min-w-0 shrink-0"
                          />
                        </Popconfirm>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </>
  );
};

export default ChapterPanel;
