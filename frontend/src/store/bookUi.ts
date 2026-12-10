import { create } from "zustand";
import type { PanelTab } from "@renderer/pages/book/components/LeftPanel";
import type { BookBackground } from "@type/book";

/**
 * 书页 UI 状态：跨路由切换保留（内存态）。
 *
 * React 路由切换会卸载书页组件，导致 Tab、AI 面板开关、选中人物/大纲、
 * 左右栏布局等被重置。这里把这类“界面状态”提升到全局 store，
 * 切到其他页面再返回时直接复用，不再回到初始状态。
 * 只保存在内存中，刷新应用后恢复默认。
 */
interface BookUiState {
  /** 当前 UI 状态所属的书；切换书籍时整体重置 */
  bookId: string | null;
  activeTab: PanelTab;
  bookAgentOpen: boolean;
  agentRunning: boolean;
  selectedCharacterId: string | null;
  selectedOutlineId: string | null;
  /** AgentEditor 左右栏 */
  leftVisible: boolean;
  rightVisible: boolean;
  leftWidth: number | null;
  /** 大纲面板当前视图 */
  outlineViewMode: "raw" | "markdown";
  /** 未保存的大纲草稿，切页后仍可恢复 */
  outlineDraft: { id: string; content: string } | null;
  /** 背景面板未保存的表单内容 */
  backgroundDraft: Partial<BookBackground> | null;
  /** AI 写书输入框中尚未发送的内容 */
  agentPrompt: string;

  ensureBook: (bookId: string) => void;
  /** 显式返回书架时清除当前书，避免再次进入时自动恢复 */
  clearBook: () => void;
  setActiveTab: (tab: PanelTab) => void;
  setBookAgentOpen: (open: boolean) => void;
  setAgentRunning: (running: boolean) => void;
  setSelectedCharacterId: (id: string | null) => void;
  setSelectedOutlineId: (id: string | null) => void;
  setLeftVisible: (visible: boolean) => void;
  setRightVisible: (visible: boolean) => void;
  setLeftWidth: (width: number | null) => void;
  setOutlineViewMode: (mode: "raw" | "markdown") => void;
  setOutlineDraft: (id: string, content: string) => void;
  clearOutlineDraft: () => void;
  setBackgroundDraft: (form: Partial<BookBackground> | null) => void;
  setAgentPrompt: (prompt: string) => void;
}

const initialUiState = {
  activeTab: "chapters" as PanelTab,
  bookAgentOpen: false,
  agentRunning: false,
  selectedCharacterId: null,
  selectedOutlineId: null,
  leftVisible: true,
  rightVisible: true,
  leftWidth: null,
  outlineViewMode: "raw" as const,
  outlineDraft: null,
  backgroundDraft: null,
  agentPrompt: "",
};

export const useBookUiStore = create<BookUiState>((set, get) => ({
  bookId: null,
  ...initialUiState,

  ensureBook: (bookId) => {
    if (get().bookId === bookId) return;
    if (!bookId) return;
    set({ bookId, ...initialUiState });
  },

  clearBook: () => set({ bookId: null }),

  setActiveTab: (activeTab) => set({ activeTab }),
  setBookAgentOpen: (bookAgentOpen) => set({ bookAgentOpen }),
  setAgentRunning: (agentRunning) => set({ agentRunning }),
  setSelectedCharacterId: (selectedCharacterId) => set({ selectedCharacterId }),
  setSelectedOutlineId: (selectedOutlineId) => set({ selectedOutlineId }),
  setLeftVisible: (leftVisible) => set({ leftVisible }),
  setRightVisible: (rightVisible) => set({ rightVisible }),
  setLeftWidth: (leftWidth) => set({ leftWidth }),
  setOutlineViewMode: (outlineViewMode) => set({ outlineViewMode }),
  setOutlineDraft: (id, content) => set({ outlineDraft: { id, content } }),
  clearOutlineDraft: () => set({ outlineDraft: null }),
  setBackgroundDraft: (backgroundDraft) => set({ backgroundDraft }),
  setAgentPrompt: (agentPrompt) => set({ agentPrompt }),
}));
