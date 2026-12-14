
import api from ".";
import { getApiUrl } from "@renderer/utils";
import { getAuthHeaders } from "@renderer/utils/apiBase";
import { parseSSEBuffer } from "@renderer/utils/sse";
import type {
  Book,
  BookDetail,
  Chapter,
  ChapterVersion,
  Volume,
  BookBackground,
  Outline,
  Storyline,
  StoryCharacter,
  CharacterStage,
  CharacterSnapshot,
  CharacterImage,
} from "@type/book";

/** 通用 CRUD 工厂：三套接口完全同构，仅 base 路径与类型不同。 */
function createCrudApi<Item, CreateInput = Partial<Item>, CreateResult = Item>(base: string) {
  return {
    list: async (): Promise<Item[]> => {
      const res = await api.get(base);
      return res.data.data || [];
    },
    get: async (id: string): Promise<Item> => {
      const res = await api.get(`${base}/${id}`);
      return res.data.data;
    },
    create: async (data: CreateInput): Promise<CreateResult> => {
      const res = await api.post(base, data);
      return res.data.data;
    },
    update: async (id: string, data: Partial<Item>): Promise<Item> => {
      const res = await api.put(`${base}/${id}`, data);
      return res.data.data;
    },
    remove: async (id: string): Promise<void> => {
      await api.delete(`${base}/${id}`);
    },
  };
}

// ========== Search ==========

export interface SearchMatch {
  volumeId?: string;
  chapterId: string;
  chapterTitle: string;
  keyword: string;
  context: string;
  position: number;
}

export async function searchBook(
  bookId: string,
  keyword: string,
): Promise<SearchMatch[]> {
  const res = await api.post("/api/book/search", { bookId, keyword });
  return res.data.data || [];
}

// ========== Book ==========

const bookApi = createCrudApi<Book, Book, BookDetail>("/api/books");
export const getBooks = bookApi.list;
export const getBookById = bookApi.get;
export const createBook = bookApi.create;
export const updateBook = bookApi.update;
export const deleteBook = bookApi.remove;

/** 书架详情：books 下单独的 /detail 子路径，属特例。 */
export async function getBookDetail(id: string): Promise<BookDetail> {
  const res = await api.get(`/api/books/${id}/detail`);
  return res.data.data;
}

// ========== Chapter ==========

const chapterApi = createCrudApi<Chapter>("/api/chapters");
export const getChapterById = chapterApi.get;
export const createChapter = chapterApi.create;
export const updateChapter = chapterApi.update;
export const deleteChapter = chapterApi.remove;

/** 某本书的章节列表：嵌套在 book 下，属特例。 */
export async function getChapters(bookId: string): Promise<Chapter[]> {
  const res = await api.get(`/api/books/${bookId}/chapters`);
  return res.data.data || [];
}

/** 把 AI 正文（aiRes）覆盖到 content，并将章节标记为人工内容（isAi=0）。 */
export async function mergeChapterAI(id: string): Promise<Chapter> {
  const res = await api.post(`/api/chapters/${id}/merge-ai`);
  return res.data.data;
}

// ========== 章节版本 ==========

/** 列出章节的所有历史版本（新版本在前，isCurrent 标记当前版本）。 */
export async function getChapterVersions(
  chapterId: string,
): Promise<ChapterVersion[]> {
  const res = await api.get(`/api/chapters/${chapterId}/versions`);
  return res.data.data || [];
}

/** 以章节当前正文新建一个用户版本，返回更新后的章节。 */
export async function createChapterVersion(
  chapterId: string,
): Promise<Chapter> {
  const res = await api.post(`/api/chapters/${chapterId}/versions`);
  return res.data.data;
}

/** 删除指定历史版本，当前版本不可删除；会一并移除该版本的本地文件。 */
export async function deleteChapterVersion(
  chapterId: string,
  versionId: string,
): Promise<void> {
  await api.delete(`/api/chapters/${chapterId}/versions/${versionId}`);
}

/** 把章节切换到指定历史版本，返回更新后的章节。 */
export async function restoreChapterVersion(
  chapterId: string,
  versionId: string,
): Promise<Chapter> {
  const res = await api.post(
    `/api/chapters/${chapterId}/versions/${versionId}/restore`,
  );
  return res.data.data;
}

// ========== Volume ==========

const volumeApi = createCrudApi<Volume>("/api/volumes");
export const getVolumeById = volumeApi.get;
export const createVolume = volumeApi.create;
export const updateVolume = volumeApi.update;
export const deleteVolume = volumeApi.remove;

/** 某本书的卷列表：嵌套在 book 下，属特例。 */
export async function getVolumes(bookId: string): Promise<Volume[]> {
  const res = await api.get(`/api/books/${bookId}/volumes`);
  return res.data.data || [];
}

// ========== 小说背景 ==========

export async function getBookBackground(bookId: string): Promise<BookBackground> {
  const res = await api.get(`/api/books/${bookId}/background`);
  return res.data.data;
}

export async function saveBookBackground(
  bookId: string,
  data: Partial<BookBackground>,
): Promise<BookBackground> {
  const res = await api.put(`/api/books/${bookId}/background`, data);
  return res.data.data;
}

/** AI 背景生成：根据书籍信息生成背景设定（仅返回生成结果，需用户确认后保存）。 */
export interface BackgroundGeneratePayload {
  prompt?: string;
  model: string;
  baseUrl: string;
  apiKey: string;
}

export async function generateBookBackground(
  bookId: string,
  data: BackgroundGeneratePayload,
): Promise<Partial<BookBackground>> {
  const res = await api.post(`/api/books/${bookId}/background/generate`, data);
  return res.data.data;
}

// ========== 大纲 ==========

export async function getOutlines(bookId: string): Promise<Outline[]> {
  const res = await api.get(`/api/books/${bookId}/outlines`);
  return res.data.data || [];
}

export async function createOutline(
  bookId: string,
  data: Partial<Outline>,
): Promise<Outline> {
  const res = await api.post(`/api/books/${bookId}/outlines`, data);
  return res.data.data;
}

export async function updateOutline(
  id: string,
  data: Partial<Outline>,
): Promise<Outline> {
  const res = await api.put(`/api/outlines/${id}`, data);
  return res.data.data;
}

export async function deleteOutline(id: string): Promise<void> {
  await api.delete(`/api/outlines/${id}`);
}

// ========== 主线 / 支线 ==========

export async function getStorylines(bookId: string): Promise<Storyline[]> {
  const res = await api.get(`/api/books/${bookId}/storylines`);
  return res.data.data || [];
}

export async function createStoryline(
  bookId: string,
  data: Partial<Storyline>,
): Promise<Storyline> {
  const res = await api.post(`/api/books/${bookId}/storylines`, data);
  return res.data.data;
}

export async function updateStoryline(
  id: string,
  data: Partial<Storyline>,
): Promise<Storyline> {
  const res = await api.put(`/api/storylines/${id}`, data);
  return res.data.data;
}

export async function deleteStoryline(id: string): Promise<void> {
  await api.delete(`/api/storylines/${id}`);
}

/** AI 大纲编写：生成全书大纲并创建主线/支线。 */
export interface OutlineGeneratePayload {
  prompt?: string;
  model: string;
  baseUrl: string;
  apiKey: string;
}

export async function generateBookOutline(
  bookId: string,
  data: OutlineGeneratePayload,
): Promise<{ outline: Outline; storylines: Storyline[] }> {
  const res = await api.post(`/api/books/${bookId}/outline/generate`, data);
  return res.data.data;
}

export interface OutlineStreamCallbacks {
  /** 大纲正文增量（Markdown 文本） */
  onDelta?: (text: string) => void;
  /** 阶段切换，例如 storylines（开始生成主线 JSON） */
  onPhase?: (phase: string) => void;
  /** 生成完成并已写入数据库 */
  onDone?: (data: { outline: Outline; storylines: Storyline[] }) => void;
}

/** 流式生成全书大纲：总纲逐段推送，完成后返回落库结果。 */
export async function streamBookOutline(
  bookId: string,
  data: OutlineGeneratePayload,
  callbacks: OutlineStreamCallbacks,
  signal?: AbortSignal,
): Promise<void> {
  const response = await fetch(
    getApiUrl(`/api/books/${bookId}/outline/generate/stream`),
    {
      method: "POST",
      headers: { "Content-Type": "application/json", ...getAuthHeaders() },
      body: JSON.stringify(data),
      signal,
    },
  );
  if (!response.ok || !response.body) {
    throw new Error(`大纲生成请求失败（${response.status}）`);
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder("utf-8");
  let buffer = "";
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const { events, remaining } = parseSSEBuffer(buffer);
    buffer = remaining;
    for (const evt of events) {
      let payload: {
        type?: string;
        text?: string;
        phase?: string;
        message?: string;
        outline?: Outline;
        storylines?: Storyline[];
      };
      try {
        payload = JSON.parse(evt.data);
      } catch {
        continue;
      }
      if (payload.type === "delta") {
        callbacks.onDelta?.(payload.text || "");
      } else if (payload.type === "phase") {
        callbacks.onPhase?.(payload.phase || "");
      } else if (payload.type === "done") {
        callbacks.onDone?.({
          outline: payload.outline as Outline,
          storylines: payload.storylines || [],
        });
      } else if (payload.type === "error") {
        throw new Error(payload.message || "生成失败");
      }
    }
  }
}

// ========== 人物 ==========

export async function getCharacters(bookId: string): Promise<StoryCharacter[]> {
  const res = await api.get(`/api/books/${bookId}/characters`);
  return res.data.data || [];
}

export async function createCharacter(
  bookId: string,
  data: Partial<StoryCharacter>,
): Promise<StoryCharacter> {
  const res = await api.post(`/api/books/${bookId}/characters`, data);
  return res.data.data;
}

export async function updateCharacter(
  id: string,
  data: Partial<StoryCharacter>,
): Promise<StoryCharacter> {
  const res = await api.put(`/api/characters/${id}`, data);
  return res.data.data;
}

export async function deleteCharacter(id: string): Promise<void> {
  await api.delete(`/api/characters/${id}`);
}

// ========== 人物阶段 ==========

export async function getCharacterStages(
  characterId: string,
): Promise<CharacterStage[]> {
  const res = await api.get(`/api/characters/${characterId}/stages`);
  return res.data.data || [];
}

export async function createCharacterStage(
  characterId: string,
  data: Partial<CharacterStage>,
): Promise<CharacterStage> {
  const res = await api.post(`/api/characters/${characterId}/stages`, data);
  return res.data.data;
}

export async function updateCharacterStage(
  id: string,
  data: Partial<CharacterStage>,
): Promise<CharacterStage> {
  const res = await api.put(`/api/character-stages/${id}`, data);
  return res.data.data;
}

export async function deleteCharacterStage(id: string): Promise<void> {
  await api.delete(`/api/character-stages/${id}`);
}

// ========== 人物章节快照 ==========

export async function getCharacterSnapshots(
  characterId: string,
): Promise<CharacterSnapshot[]> {
  const res = await api.get(`/api/characters/${characterId}/snapshots`);
  return res.data.data || [];
}

export async function createCharacterSnapshot(
  characterId: string,
  data: Partial<CharacterSnapshot>,
): Promise<CharacterSnapshot> {
  const res = await api.post(`/api/characters/${characterId}/snapshots`, data);
  return res.data.data;
}

export async function deleteCharacterSnapshot(id: string): Promise<void> {
  await api.delete(`/api/character-snapshots/${id}`);
}

// ========== 人物阶段图片 ==========

export async function getCharacterImages(
  characterId: string,
): Promise<CharacterImage[]> {
  const res = await api.get(`/api/characters/${characterId}/images`);
  return res.data.data || [];
}

export async function createCharacterImage(
  characterId: string,
  data: Partial<CharacterImage>,
): Promise<CharacterImage> {
  const res = await api.post(`/api/characters/${characterId}/images`, data);
  return res.data.data;
}

export async function updateCharacterImage(
  id: string,
  data: Partial<CharacterImage>,
): Promise<CharacterImage> {
  const res = await api.put(`/api/character-images/${id}`, data);
  return res.data.data;
}

export async function deleteCharacterImage(id: string): Promise<void> {
  await api.delete(`/api/character-images/${id}`);
}

// 切换书籍时预热该书的后端写书上下文快照
export async function primeBookAgentContext(
  bookId: string,
): Promise<boolean> {
  const res = await api.post(`/api/books/${bookId}/agent-context/load`);
  return Boolean(res.data?.data?.loaded);
}
