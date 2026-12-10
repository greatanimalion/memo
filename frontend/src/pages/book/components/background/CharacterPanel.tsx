import React, { useCallback, useEffect, useState } from "react";
import { Button, Empty, Popconfirm, Spin, Tag, message } from "antd";
import { DeleteOutlined, EditOutlined, PlusOutlined } from "@ant-design/icons";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { getCharacters, deleteCharacter } from "@renderer/services/book";
import { getLocalUrl } from "@renderer/utils";
import type { StoryCharacter } from "@type/book";
import CharacterFormModal from "../character/CharacterFormModal";
import { IMPORTANCE_COLOR, IMPORTANCE_LABEL } from "../character/constants";

interface CharacterPanelProps {
  /** AI 写书模式下只读：不可新建/编辑/删除 */
  readOnly?: boolean;
  selectedCharacterId: string | null;
  onSelectCharacter: (character: StoryCharacter | null) => void;
}

const CharacterPanel: React.FC<CharacterPanelProps> = ({
  readOnly = false,
  selectedCharacterId,
  onSelectCharacter,
}) => {
  const bookId = useWriterStore((s) => s.book.id);
  const [characters, setCharacters] = useState<StoryCharacter[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<StoryCharacter | null>(null);

  const load = useCallback(async () => {
    if (!bookId) return;
    try {
      setLoading(true);
      setCharacters(await getCharacters(bookId));
    } catch {
      message.error("加载角色失败");
    } finally {
      setLoading(false);
    }
  }, [bookId]);

  useEffect(() => {
    load();
  }, [load]);

  // 人物列表为空时清空选中；有数据时恢复上次选中的人物，找不到则选中第一个
  useEffect(() => {
    if (characters.length === 0) {
      if (selectedCharacterId) {
        onSelectCharacter(null);
      }
      return;
    }
    const target =
      characters.find((item) => item.id === selectedCharacterId) ||
      characters[0];
    onSelectCharacter(target);
  }, [characters, selectedCharacterId, onSelectCharacter]);

  const openCreate = () => {
    setEditing(null);
    setModalOpen(true);
  };

  const openEdit = (character: StoryCharacter) => {
    if (readOnly) return;
    setEditing(character);
    setModalOpen(true);
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteCharacter(id);
      message.success("已删除");
      if (selectedCharacterId === id) {
        onSelectCharacter(null);
      }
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
          新建角色
        </Button>
      )}

      {characters.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          className="py-8"
          description={<span className="text-xs text-theme-muted">暂无角色</span>}
        />
      ) : (
        characters.map((character) => {
          const isSelected = selectedCharacterId === character.id;
          return (
            <div
              key={character.id}
              onClick={() => onSelectCharacter(character)}
              className={`group rounded-lg border px-2.5 py-2 cursor-pointer transition-colors ${
                isSelected
                  ? "border-accent bg-accent-light/40"
                  : "border-theme-light bg-theme-secondary/30 hover:border-accent"
              }`}
            >
              <div className="flex items-center gap-1.5">
                <div className="w-7 h-7 rounded-full overflow-hidden bg-accent-light flex items-center justify-center shrink-0">
                  {character.avatar ? (
                    <img
                      src={getLocalUrl(character.avatar)}
                      alt={character.name}
                      className="w-full h-full object-cover"
                    />
                  ) : (
                    <span className="text-[11px] font-medium text-accent">
                      {character.name.slice(0, 1)}
                    </span>
                  )}
                </div>
                <Tag
                  color={IMPORTANCE_COLOR[character.importance] || "default"}
                  className="m-0 shrink-0 rounded-md px-1 text-[10px] leading-4"
                >
                  {IMPORTANCE_LABEL[character.importance] || "配角"}
                </Tag>
                <span className="flex-1 text-[13px] font-medium text-theme-primary truncate">
                  {character.name}
                </span>
                <Button
                  size="small"
                  type="text"
                  disabled={readOnly}
                  icon={<EditOutlined className="text-[10px]" />}
                  onClick={(e) => {
                    e.stopPropagation();
                    openEdit(character);
                  }}
                  className="text-theme-muted hover:text-accent hover:bg-accent-light rounded-md w-6 h-6 min-w-0 shrink-0"
                />
                <Popconfirm
                  title="确认删除这个角色？"
                  onConfirm={(e) => {
                    e?.stopPropagation();
                    handleDelete(character.id);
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
              {(character.role || character.profile) && (
                <div className="mt-1 text-[11px] leading-4 text-theme-muted line-clamp-2">
                  {character.role ? `${character.role} · ` : ""}
                  {character.profile}
                </div>
              )}
            </div>
          );
        })
      )}

      <CharacterFormModal
        open={modalOpen}
        bookId={bookId}
        character={editing}
        onCancel={() => setModalOpen(false)}
        onSuccess={(saved) => {
          setModalOpen(false);
          if (saved.id === selectedCharacterId) {
            onSelectCharacter(saved);
          }
          load();
        }}
      />
    </div>
  );
};

export default CharacterPanel;
