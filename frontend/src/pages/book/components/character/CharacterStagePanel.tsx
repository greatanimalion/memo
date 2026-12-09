import React, { useCallback, useEffect, useRef, useState } from "react";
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
import {
  CloseOutlined,
  DeleteOutlined,
  EditOutlined,
  UploadOutlined,
  UserOutlined,
} from "@ant-design/icons";
import {
  getCharacterStages,
  updateCharacterStage,
  deleteCharacterStage,
} from "@renderer/services/book";
import { uploadImage } from "@renderer/services/memeoy";
import { getLocalUrl } from "@renderer/utils";
import type { CharacterStage, StoryCharacter } from "@type/book";
import {
  GENDER_OPTIONS,
  IMPORTANCE_COLOR,
  IMPORTANCE_LABEL,
  IMPORTANCE_OPTIONS,
  type Importance,
} from "./constants";

interface CharacterStagePanelProps {
  character: StoryCharacter | null;
}

const DETAIL_FIELDS: { key: keyof CharacterStage; label: string }[] = [
  { key: "role", label: "定位" },
  { key: "gender", label: "性别" },
  { key: "age", label: "年龄" },
  { key: "appearance", label: "外貌" },
  { key: "personality", label: "性格" },
  { key: "background", label: "背景" },
  { key: "goal", label: "目标" },
  { key: "profile", label: "简介" },
];

/** 右侧人物阶段：上下排列、可滚动，阶段可编辑/删除，一个阶段可多张图片 */
const CharacterStagePanel: React.FC<CharacterStagePanelProps> = ({
  character,
}) => {
  const [stages, setStages] = useState<CharacterStage[]>([]);
  const [loading, setLoading] = useState(false);

  // 编辑阶段
  const [editOpen, setEditOpen] = useState(false);
  const [editing, setEditing] = useState<CharacterStage | null>(null);
  const [role, setRole] = useState("");
  const [gender, setGender] = useState("");
  const [age, setAge] = useState("");
  const [importance, setImportance] = useState<Importance>("support");
  const [appearance, setAppearance] = useState("");
  const [personality, setPersonality] = useState("");
  const [background, setBackground] = useState("");
  const [goal, setGoal] = useState("");
  const [profile, setProfile] = useState("");
  const [images, setImages] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [imageUploading, setImageUploading] = useState(false);
  const imageInputRef = useRef<HTMLInputElement>(null);

  const characterId = character?.id;
  const characterUpdatedAt = character?.updatedAt;

  const load = useCallback(async () => {
    if (!characterId) {
      setStages([]);
      return;
    }
    try {
      setLoading(true);
      setStages(await getCharacterStages(characterId));
    } catch {
      message.error("加载阶段失败");
    } finally {
      setLoading(false);
    }
  }, [characterId, characterUpdatedAt]);

  useEffect(() => {
    load();
  }, [load]);

  const openEdit = (stage: CharacterStage) => {
    setEditing(stage);
    setRole(stage.role || "");
    setGender(stage.gender || "");
    setAge(stage.age || "");
    setImportance(stage.importance || "support");
    setAppearance(stage.appearance || "");
    setPersonality(stage.personality || "");
    setBackground(stage.background || "");
    setGoal(stage.goal || "");
    setProfile(stage.profile || "");
    setImages([...(stage.images || [])]);
    setEditOpen(true);
  };

  const handleImageUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files || []);
    if (!files.length) return;
    setImageUploading(true);
    try {
      for (const file of files) {
        const { url } = await uploadImage(file);
        setImages((prev) => [...prev, url]);
      }
    } catch {
      message.error("图片上传失败");
    } finally {
      setImageUploading(false);
      e.target.value = "";
    }
  };

  const handleRemoveImage = (url: string) => {
    setImages((prev) => prev.filter((item) => item !== url));
  };

  const handleSave = async () => {
    if (!editing) return;
    setSaving(true);
    try {
      await updateCharacterStage(editing.id, {
        role,
        age,
        importance,
        appearance,
        personality,
        background,
        goal,
        profile,
        images,
      });
      message.success("已保存");
      setEditOpen(false);
      load();
    } catch {
      message.error("保存失败");
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteCharacterStage(id);
      message.success("已删除");
      load();
    } catch {
      message.error("删除失败");
    }
  };

  return (
    <div className="flex-1 min-w-0 flex flex-col bg-theme-primary">
      {/* 标题栏 */}
      <div className="h-12 px-4 py-2.5 border-b border-theme-light flex items-center justify-between shrink-0">
        <div className="flex items-center gap-2 min-w-0">
          <span className="text-sm font-semibold text-theme-primary">
            人物阶段
          </span>
          {character && (
            <span className="text-xs text-theme-muted truncate">
              {character.name}
            </span>
          )}
        </div>
      </div>

      {/* 阶段列表：上下滚动 */}
      <div className="flex-1 min-h-0 overflow-y-auto p-4">
        {!character ? (
          <div className="h-full flex items-center justify-center">
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={
                <span className="text-xs text-theme-muted">暂无人物</span>
              }
            />
          </div>
        ) : loading ? (
          <div className="flex justify-center py-10">
            <Spin size="small" />
          </div>
        ) : stages.length === 0 ? (
          <div className="h-full flex items-center justify-center">
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={
                <span className="text-xs text-theme-muted">
                  该人物暂无阶段
                </span>
              }
            />
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            {stages.map((stage, index) => (
              <div
                key={stage.id}
                className="rounded-xl border border-theme-light bg-theme-secondary/30 p-3"
              >
                <div className="flex items-center gap-1.5">
                  <span className="text-[13px] font-semibold text-theme-primary">
                    阶段 {index + 1}
                  </span>
                  <Tag
                    color={IMPORTANCE_COLOR[stage.importance] || "default"}
                    className="m-0 shrink-0 rounded-md px-1 text-[10px] leading-4"
                  >
                    {IMPORTANCE_LABEL[stage.importance] || "配角"}
                  </Tag>
                  <div className="flex-1" />
                  <Button
                    size="small"
                    type="text"
                    icon={<EditOutlined className="text-[11px]" />}
                    onClick={() => openEdit(stage)}
                    className="text-theme-muted hover:text-accent hover:bg-accent-light rounded-md w-6 h-6 min-w-0 shrink-0"
                  />
                  <Popconfirm
                    title="确认删除这个阶段？"
                    okText="删除"
                    cancelText="取消"
                    okButtonProps={{ danger: true }}
                    onConfirm={() => handleDelete(stage.id)}
                  >
                    <Button
                      size="small"
                      type="text"
                      icon={<DeleteOutlined className="text-[11px]" />}
                      className="text-theme-muted hover:text-error hover:bg-error/10 rounded-md w-6 h-6 min-w-0 shrink-0"
                    />
                  </Popconfirm>
                </div>

                {/* 阶段图片（可多张） */}
                {(stage.images || []).length > 0 && (
                  <div className="flex flex-wrap gap-2 mt-2">
                    {stage.images.map((url) => (
                      <div
                        key={url}
                        className="w-16 h-16 rounded-md overflow-hidden border border-theme-light bg-theme-secondary/50"
                      >
                        <img
                          src={getLocalUrl(url)}
                          alt="阶段图片"
                          className="w-full h-full object-cover"
                        />
                      </div>
                    ))}
                  </div>
                )}

                {/* 阶段字段 */}
                <div className="mt-2 flex flex-col gap-1">
                  {DETAIL_FIELDS.map(({ key, label }) => {
                    const value = (stage[key] as string) || "";
                    if (!value) return null;
                    return (
                      <div key={key} className="flex gap-2 text-[11px] leading-4">
                        <span className="text-theme-muted shrink-0 w-8">
                          {label}
                        </span>
                        <span className="text-theme-secondary break-all">
                          {value}
                        </span>
                      </div>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* 编辑阶段弹窗 */}
      <Modal
        title="编辑阶段"
        open={editOpen}
        onOk={handleSave}
        onCancel={() => setEditOpen(false)}
        okText="保存"
        cancelText="取消"
        confirmLoading={saving}
        width={460}
        destroyOnHidden
      >
        <div className="flex flex-col gap-3 max-h-[60vh] overflow-y-auto pr-1">
          <div>
            <div className="flex items-center justify-between mb-1">
              <div className="text-xs text-theme-muted">阶段图片（可多张）</div>
              <Button
                size="small"
                icon={<UploadOutlined />}
                loading={imageUploading}
                onClick={() => imageInputRef.current?.click()}
              >
                上传图片
              </Button>
            </div>
            <input
              ref={imageInputRef}
              type="file"
              accept="image/*"
              multiple
              className="hidden"
              onChange={handleImageUpload}
            />
            {images.length === 0 ? (
              <div className="flex items-center gap-2 text-[10px] text-theme-muted">
                <UserOutlined /> 暂无图片
              </div>
            ) : (
              <div className="flex flex-wrap gap-2">
                {images.map((url) => (
                  <div
                    key={url}
                    className="relative w-16 h-16 rounded-md overflow-hidden border border-theme-light bg-theme-secondary/50"
                  >
                    <img
                      src={getLocalUrl(url)}
                      alt="阶段图片"
                      className="w-full h-full object-cover"
                    />
                    <span
                      onClick={() => handleRemoveImage(url)}
                      className="absolute top-0 right-0 w-4 h-4 flex items-center justify-center bg-black/50 text-white cursor-pointer"
                    >
                      <CloseOutlined className="text-[8px]" />
                    </span>
                  </div>
                ))}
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
                options={GENDER_OPTIONS}
                placeholder="未设置"
                disabled
                className="w-full"
              />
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
            <div className="text-xs text-theme-muted mb-1">年龄</div>
            <Input
              value={age}
              onChange={(e) => setAge(e.target.value)}
              placeholder="如：18"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">外貌</div>
            <Input.TextArea
              value={appearance}
              onChange={(e) => setAppearance(e.target.value)}
              rows={2}
              className="resize-none"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">性格</div>
            <Input.TextArea
              value={personality}
              onChange={(e) => setPersonality(e.target.value)}
              rows={2}
              className="resize-none"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">背景</div>
            <Input.TextArea
              value={background}
              onChange={(e) => setBackground(e.target.value)}
              rows={2}
              className="resize-none"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">目标</div>
            <Input.TextArea
              value={goal}
              onChange={(e) => setGoal(e.target.value)}
              rows={2}
              className="resize-none"
            />
          </div>
          <div>
            <div className="text-xs text-theme-muted mb-1">简介</div>
            <Input.TextArea
              value={profile}
              onChange={(e) => setProfile(e.target.value)}
              rows={3}
              className="resize-none"
            />
          </div>
        </div>
      </Modal>
    </div>
  );
};

export default CharacterStagePanel;
