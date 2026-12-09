import React, { useEffect, useRef, useState } from "react";
import { Input, Modal, Select, Spin, message } from "antd";
import { CloseOutlined, PlusOutlined } from "@ant-design/icons";
import { createCharacter, updateCharacter } from "@renderer/services/book";
import { uploadImage } from "@renderer/services/memeoy";
import { getLocalUrl } from "@renderer/utils";
import type { StoryCharacter } from "@type/book";
import {
  GENDER_OPTIONS,
  IMPORTANCE_OPTIONS,
  type Importance,
} from "./constants";

interface CharacterFormModalProps {
  open: boolean;
  bookId: string;
  /** 传入时为编辑，否则为新建 */
  character?: StoryCharacter | null;
  onCancel: () => void;
  onSuccess: (saved: StoryCharacter) => void;
}

const CharacterFormModal: React.FC<CharacterFormModalProps> = ({
  open,
  bookId,
  character,
  onCancel,
  onSuccess,
}) => {
  const [name, setName] = useState("");
  const [role, setRole] = useState("");
  const [gender, setGender] = useState("");
  const [importance, setImportance] = useState<Importance>("support");
  const [profile, setProfile] = useState("");
  const [avatar, setAvatar] = useState("");
  const [avatarUploading, setAvatarUploading] = useState(false);
  const [saving, setSaving] = useState(false);
  const avatarInputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    setName(character?.name || "");
    setRole(character?.role || "");
    setGender(character?.gender || "");
    setImportance(character?.importance || "support");
    setProfile(character?.profile || "");
    setAvatar(character?.avatar || "");
  }, [open, character]);

  const handleAvatarUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      setAvatarUploading(true);
      const { url } = await uploadImage(file);
      setAvatar(url);
    } catch {
      message.error("头像上传失败");
    } finally {
      setAvatarUploading(false);
      e.target.value = "";
    }
  };

  const handleRemoveAvatar = (e: React.MouseEvent) => {
    e.stopPropagation();
    setAvatar("");
  };

  const handleSave = async () => {
    const nextName = name.trim();
    if (!nextName) {
      message.error("请输入角色名称");
      return;
    }
    if (!bookId) {
      message.error("缺少作品信息");
      return;
    }
    setSaving(true);
    try {
      let saved: StoryCharacter;
      if (character) {
        saved = await updateCharacter(character.id, {
          name: nextName,
          role,
          gender,
          importance,
          profile,
          avatar,
        });
      } else {
        saved = await createCharacter(bookId, {
          name: nextName,
          role,
          gender,
          importance,
          profile,
          avatar,
          status: "alive",
        });
      }
      message.success("已保存");
      onSuccess(saved);
    } catch {
      message.error("保存失败");
    } finally {
      setSaving(false);
    }
  };

  const locked = !!character; // 姓名/性别仅在创建时设置，之后不可修改

  return (
    <Modal
      title={character ? "编辑角色" : "新建角色"}
      open={open}
      onOk={handleSave}
      onCancel={onCancel}
      okText="保存"
      cancelText="取消"
      confirmLoading={saving}
      width={420}
      destroyOnHidden
    >
      <div className="flex flex-col gap-3">
        <div className="flex items-center gap-3">
          <div
            onClick={() => avatarInputRef.current?.click()}
            className="relative w-16 h-16 rounded-lg overflow-hidden border border-theme-light bg-theme-secondary/50 flex items-center justify-center cursor-pointer hover:border-accent transition-colors shrink-0"
          >
            {avatarUploading ? (
              <Spin size="small" />
            ) : avatar ? (
              <>
                <img
                  src={getLocalUrl(avatar)}
                  alt="角色头像"
                  className="w-full h-full object-cover"
                />
                <span
                  onClick={handleRemoveAvatar}
                  className="absolute top-0 right-0 w-4 h-4 flex items-center justify-center bg-black/50 text-white"
                >
                  <CloseOutlined className="text-[8px]" />
                </span>
              </>
            ) : (
              <PlusOutlined className="text-theme-muted" />
            )}
          </div>
          <input
            ref={avatarInputRef}
            type="file"
            accept="image/*"
            className="hidden"
            onChange={handleAvatarUpload}
          />
          <div className="text-xs text-theme-muted">
            <div>角色头像（可选）</div>
            <div className="mt-0.5 text-[10px]">点击左侧上传图片</div>
          </div>
        </div>
        <div>
          <div className="text-xs text-theme-muted mb-1">姓名</div>
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="请输入角色姓名"
            disabled={locked}
          />
          {locked && (
            <div className="mt-1 text-[10px] text-theme-muted">
              姓名创建后不可修改
            </div>
          )}
        </div>
        <div className="flex gap-2">
          <div className="flex-1 min-w-0">
            <div className="text-xs text-theme-muted mb-1">定位</div>
            <Input
              value={role}
              onChange={(e) => setRole(e.target.value)}
              placeholder="如：男主、反派"
            />
          </div>
          <div className="w-24 shrink-0">
            <div className="text-xs text-theme-muted mb-1">性别</div>
            <Select
              value={gender || undefined}
              onChange={(value) => setGender(value || "")}
              options={GENDER_OPTIONS}
              placeholder="未设置"
              allowClear
              disabled={locked}
              className="w-full"
            />
            {locked && (
              <div className="mt-1 text-[10px] text-theme-muted">不可修改</div>
            )}
          </div>
          <div className="w-28 shrink-0">
            <div className="text-xs text-theme-muted mb-1">重要度</div>
            <Select
              value={importance}
              onChange={setImportance}
              options={IMPORTANCE_OPTIONS}
              className="w-full"
            />
          </div>
        </div>
        <div>
          <div className="text-xs text-theme-muted mb-1">简介</div>
          <Input.TextArea
            value={profile}
            onChange={(e) => setProfile(e.target.value)}
            placeholder="角色的性格、经历、目标等"
            rows={5}
            className="resize-none"
          />
        </div>
      </div>
    </Modal>
  );
};

export default CharacterFormModal;
