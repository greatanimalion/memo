import React from "react";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { useBookUiStore } from "@renderer/store/bookUi";
import { useNavigate } from "react-router-dom";
import { Button, Select } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import { Bot, Undo2 } from "lucide-react";
import ChapterPanel from "./background/ChapterPanel";
import OutlinePanel from "./background/OutlinePanel";
import CharacterPanel from "./background/CharacterPanel";
import BackgroundPanel from "./background/BackgroundPanel";
import type { Outline, StoryCharacter } from "@type/book";

export type PanelTab = "outline" | "characters" | "background" | "chapters";

interface LeftPanelProps {
  isBookScreen: boolean;
  onOpenBookAgent: () => void;
  /** AI 写书（agent）面板已打开 */
  agentMode: boolean;
  /** AI 正在生成：仅此时大纲/角色/背景只读，章节不受影响 */
  agentRunning: boolean;
  activeTab: PanelTab;
  onTabChange: (tab: PanelTab) => void;
  selectedCharacterId: string | null;
  onSelectCharacter: (character: StoryCharacter | null) => void;
  selectedOutlineId: string | null;
  onSelectOutline: (outline: Outline | null) => void;
}

const LeftPanel: React.FC<LeftPanelProps> = ({
  isBookScreen,
  onOpenBookAgent,
  agentMode,
  agentRunning,
  activeTab,
  onTabChange,
  selectedCharacterId,
  onSelectCharacter,
  selectedOutlineId,
  onSelectOutline,
}) => {
  const navigate = useNavigate();

  const book = useWriterStore((s) => s.book);
  const setCurrentChapter = useWriterStore((s) => s.setCurrentChapter);
  const setSelectedVolumeId = useWriterStore((s) => s.setSelectedVolumeId);
  const addChapter = useWriterStore((s) => s.addChapter);

  const backHome = () => {
    // 显式返回书架：清除记忆中的书，下次进入 /book 不再自动恢复
    useBookUiStore.getState().clearBook();
    navigate("/book");
    setSelectedVolumeId(null);
    setCurrentChapter(null);
  };
  if (isBookScreen) {
    return null;
  }

  return (
    <div className="w-56 shrink-0 border-r border-theme-light flex flex-col bg-theme-primary/70 backdrop-blur-sm max-md:hidden transition-all duration-300">
      {/* 左侧标题栏 */}
      <div className="px-4 py-2.5 border-b border-theme-light flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <Button
            type="text"
            size="small"
            icon={<Undo2 size={20} />}
            onClick={backHome}
            className="text-theme-muted hover:text-accent"
          />
          <span className="text-sm font-semibold text-theme-primary tracking-wide">
            {book.title}
          </span>
        </div>
        <div className="flex items-center gap-1">
          <Button
            size="small"
            type="text"
            icon={<Bot />}
            onClick={onOpenBookAgent}
            className={`rounded-lg transition-all ${
              agentMode
                ? "text-accent bg-accent-light"
                : "text-theme-muted hover:text-accent hover:bg-accent-light"
            }`}
            title={agentMode ? "退出 AI 写书模式" : "AI 写书助手"}
          />
          <Button
            size="small"
            type="text"
            icon={<PlusOutlined className="text-xs" />}
            onClick={() => addChapter()}
            className="text-theme-muted hover:text-accent hover:bg-accent-light rounded-lg transition-all"
          />
        </div>
      </div>
      {/* 大纲，角色，背景，章节 */}
      <div className="px-3 py-2 border-b border-theme-light">
        <Select
          size="small"
          value={activeTab}
          onChange={onTabChange}
          className="w-full"
          options={[
            { value: "outline", label: "大纲" },
            { value: "characters", label: "角色" },
            { value: "background", label: "背景" },
            { value: "chapters", label: "章节" },
          ]}
        />
      </div>
      {/* 面板内容 */}
      <div className="flex-1 overflow-y-auto py-2 px-2">
        {activeTab === "chapters" && <ChapterPanel />}
        {activeTab === "outline" && (
          <OutlinePanel
            readOnly={agentRunning}
            selectedOutlineId={selectedOutlineId}
            onSelectOutline={onSelectOutline}
          />
        )}
        {activeTab === "characters" && (
          <CharacterPanel
            readOnly={agentRunning}
            selectedCharacterId={selectedCharacterId}
            onSelectCharacter={onSelectCharacter}
          />
        )}
        {activeTab === "background" && <BackgroundPanel readOnly={agentRunning} />}
      </div>
    </div>
  );
};

export default LeftPanel;
