export interface BookUtilsAttribute {
  id: string;
  BookUtilsID: string;
  key: string;
  value: string;
}

export interface BookUtils {
  id: string;
  BookID: string;
  image: string[];
  type: string;
  description: string;
  list: BookUtilsAttribute[];
  createTime: number;
}

export interface ChapterMetadata {
  aiEnhanced: boolean;
  tags: string[];
  summary: string;
}

export interface BookSettings {
  maxChapterWords: number;
  wordCountMode: "chinese" | "english"|'all';
}

// 章节接口
export interface Chapter {
  id: string;
  bookId: string;
  title: string;
  content: string;
  /** AI 回答正文，isAi=1 时 AI 读取该字段 */
  aiRes?: string;
  /** 1 表示 AI 写的章节，0 表示人工写的章节 */
  isAi?: number;
  wordCount?: number;
  order?: number;
  volumeId?: string;
  createdAt?: number;
  updatedAt?: number;
  metadata?: ChapterMetadata;
  /** 当前生效的章节版本 id，对应 chapterVersions 表 */
  currentVersionId?: string;
}

/** 章节版本快照：记录正文存放位置、修改时间与创建者 */
export interface ChapterVersion {
  id: string;
  chapterId: string;
  bookId: string;
  /** 人工正文文件在 uploads 下的相对路径 */
  contentFile: string;
  /** AI 正文文件在 uploads 下的相对路径 */
  aiResFile: string;
  wordCount: number;
  /** 1 表示该版本生效时读 aiRes 正文 */
  isAi: number;
  /** user=用户创建，ai=AI 创建 */
  createdBy: "user" | "ai" | string;
  createdAt: number;
  /** 1 表示当前生效版本 */
  isCurrent: number;
}

// 书籍接口
export interface Book {
  id: string;
  title: string;
  cover: string;
  tags: string[];
  description?: string;
  createdAt?: number;
  updatedAt?: number;
  settings?: BookSettings;
}

export interface Volume {
  id: string;
  bookId: string;
  title: string;
  order?: number;
  createdAt?: number;
}

// 带章节和卷的完整书籍（用于查询返回）
export interface BookDetail extends Book {
  chapters: Chapter[];
  volumes: Volume[];
}

// 书籍搜索匹配结果
export interface SearchMatch {
  volumeId?: string;
  chapterId: string;
  chapterTitle: string;
  keyword: string;
  context: string;
  position: number;
}

// Book Agent 对话消息
export interface BookAgentMessage {
  agent: string;
  role: string;
  content: string;
  /** 工具类型（find/write/control 等），仅 tool 记录携带 */
  type?: string;
  timestamp: number;
}

// Book Agent 对话记录
export interface BookAgent {
  id: string;
  bookId: string;
  title: string;
  messages: BookAgentMessage[];
  status: "running" | "done" | "error" | "cancelled";
  createdAt: number;
  updatedAt: number;
}

// ========== 长篇创作资料 ==========

// 小说背景设定（一本书一条）
export interface BookBackground {
  bookId: string;
  genre: string;
  theme: string;
  era: string;
  worldview: string;
  setting: string;
  tone: string;
  synopsis: string;
  rules: string[];
  keywords: string[];
  createdAt?: number;
  updatedAt?: number;
}

// 大纲节点层级：总纲 / 卷纲 / 章纲
export type OutlineLevel = "book" | "volume" | "chapter";

export interface Outline {
  id: string;
  bookId: string;
  parentId: string;
  volumeId: string;
  chapterId: string;
  level: OutlineLevel;
  title: string;
  content: string;
  sortOrder: number;
  status: "planned" | "writing" | "done";
  createdAt?: number;
  updatedAt?: number;
}

// 主线 / 支线
export interface Storyline {
  id: string;
  bookId: string;
  title: string;
  type: "main" | "sub" | "romance" | "growth" | string;
  description: string;
  goal: string;
  status: "active" | "done" | "dropped";
  priority: number;
  startChapter: number;
  endChapter: number;
  progress: string;
  sortOrder: number;
  createdAt?: number;
  updatedAt?: number;
}

// 人物关系
export interface CharacterRelation {
  name: string;
  relation: string;
  note?: string;
}

// 人物档案
export interface StoryCharacter {
  id: string;
  bookId: string;
  name: string;
  importance: "main" | "support" | "bit";
  profile: string;
  status: string;
  firstChapter: number;
  lastChapter: number;
  avatar: string;
  aliases: string[];
  role: string;
  gender: string;
  age: string;
  appearance: string;
  personality: string;
  background: string;
  goal: string;
  relations: CharacterRelation[];
  createdAt?: number;
  updatedAt?: number;
}

// 人物阶段：结构近似人物表（无姓名），可含多张图片
export interface CharacterStage {
  id: string;
  bookId: string;
  characterId: string;
  importance: "main" | "support" | "bit";
  status: string;
  profile: string;
  role: string;
  gender: string;
  age: string;
  appearance: string;
  personality: string;
  background: string;
  images: string[];
  sortOrder: number;
  createdAt?: number;
  updatedAt?: number;
}

// 人物章节快照：某一章时该人物的完整状态
export interface CharacterSnapshot {
  id: string;
  bookId: string;
  characterId: string;
  chapter: number;
  chapterId: string;
  snapshot: Partial<StoryCharacter> & Record<string, unknown>;
  summary: string;
  createdAt?: number;
}

// 人物阶段图片：同一人物不同阶段可有多张图片
export interface CharacterImage {
  id: string;
  bookId: string;
  characterId: string;
  /** 阶段名称，如“少年期”“黑化后” */
  stage: string;
  /** 该阶段适用起始章节，0 表示不限 */
  startChapter: number;
  /** 该阶段适用结束章节，0 表示不限 */
  endChapter: number;
  image: string;
  description: string;
  /** 1 表示该阶段主图 */
  isCover: number;
  sortOrder: number;
  createdAt?: number;
  updatedAt?: number;
}
