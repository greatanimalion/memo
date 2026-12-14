import React, { useEffect, useRef } from "react";
import { BlockNoteView } from "@blocknote/mantine";
import "@blocknote/mantine/style.css";
import "@blocknote/core/fonts/inter.css";
import {
  BlockNoteSchema,
  defaultBlockSpecs,
  type Block,
  type PartialBlock,
} from "@blocknote/core";
import { useCreateBlockNote } from "@blocknote/react";

// 只保留段落块：去掉标题、列表、表格、图片、音视频、代码块等富文本能力
const schema = BlockNoteSchema.create({
  blockSpecs: { paragraph: defaultBlockSpecs.paragraph },
});

type AnyBlock = Block<any, any, any>;
type AnyPartialBlock = PartialBlock<any, any, any>;

/** 纯文本偏移 -> ProseMirror 位置：用于把“第几个字符”映射成编辑器里的选区 */
type TextIndex = { flat: string; positions: number[] };

/** 收集 query 在 flat 中的所有匹配区间（不重叠） */
const collectMatches = (flat: string, query: string) => {
  const ranges: { start: number; end: number }[] = [];
  if (!query) return ranges;
  let from = flat.indexOf(query);
  while (from !== -1) {
    ranges.push({ start: from, end: from + query.length });
    from = flat.indexOf(query, from + Math.max(query.length, 1));
  }
  return ranges;
};

/** 建立“纯文本偏移 -> ProseMirror 位置”映射（块之间用 \n 分隔，与 blocksToPlainText 一致） */
const buildTextIndex = (editor: any): TextIndex => {
  const doc = editor.prosemirrorState.doc;
  const tops: { node: any; pos: number }[] = [];
  doc.forEach((node: any, offset: number) => {
    tops.push({ node, pos: offset });
  });
  let flat = "";
  const positions: number[] = [];
  tops.forEach((child, i) => {
    if (i > 0) flat += "\n";
    child.node.descendants((n: any, pos: number) => {
      if (n.isText) {
        const text: string = n.text ?? "";
        for (let k = 0; k < text.length; k++) {
          // 块内字符的文档位置 = 块起始位置 + 1 + 块内偏移
          positions.push(child.pos + 1 + pos + k);
        }
        flat += text;
        return false;
      }
      return true;
    });
  });
  return { flat, positions };
};

/** 取块自身的纯文本（不含子块） */
const blockText = (block: AnyBlock): string => {
  const content: any = block.content;
  if (typeof content === "string") return content;
  if (!Array.isArray(content)) return "";
  return content
    .map((item: any) => {
      if (typeof item === "string") return item;
      if (item?.type === "text") return item.text ?? "";
      if (item?.type === "link") {
        return (item.content ?? [])
          .map((inner: any) =>
            typeof inner === "string" ? inner : (inner?.text ?? ""),
          )
          .join("");
      }
      return "";
    })
    .join("");
};

/** blocks -> 纯文本行（嵌套缩进用 4 个空格表示） */
const blocksToLines = (blocks: AnyBlock[], depth = 0): string[] =>
  blocks.flatMap((block) => [
    "    ".repeat(depth) + blockText(block),
    ...blocksToLines((block.children ?? []) as AnyBlock[], depth + 1),
  ]);

/** blocks -> 整章纯文本（一行一个段落，与后端存储格式一致；末尾空行不入库） */
export const blocksToPlainText = (blocks: AnyBlock[]): string =>
  blocksToLines(blocks).join("\n").replace(/\n+$/, "");

/** 整章纯文本 -> blocks（保留段落结构，忽略末尾多余换行） */
export const plainTextToBlocks = (text: string): AnyPartialBlock[] =>
  text
    .replace(/\n+$/, "")
    .split("\n")
    .map((line) => ({ type: "paragraph", content: line }));

export type PlainBlockNoteHandle = {
  /** 一键排版：逐段去首尾空白，非空段统一缩进四个空格，返回排版后的正文 */
  autoFormat: () => string;
  /** 读取当前正文（纯文本） */
  getText: () => string;
  /** 用纯文本整体替换正文（用于查找替换） */
  setText: (text: string) => void;
  /** 统计 query 在正文中的匹配数 */
  countMatches: (query: string) => number;
  /** 跳转到第 index 个匹配（0 起），选中并滚动到可视区域 */
  jumpToMatch: (query: string, index: number) => boolean;
  /** 跳转到指定字符位置（后端返回的 1 起 rune 下标）附近的那处匹配 */
  jumpToOffset: (query: string, position: number) => boolean;
};

/** 把一段匹配区间映射成编辑器选区并滚动到可视区域 */
const selectRange = (
  editor: any,
  positions: number[],
  start: number,
  end: number,
) => {
  let from = -1;
  let to = -1;
  // 区间首尾可能落在段落分隔符 \n 上（没有对应位置），向内取第一个有效字符
  for (let i = start; i < end; i++) {
    if (positions[i] !== undefined) {
      from = positions[i];
      break;
    }
  }
  for (let i = end - 1; i >= start; i--) {
    if (positions[i] !== undefined) {
      to = positions[i] + 1;
      break;
    }
  }
  if (from < 0 || to <= from) return false;
  // 必须先聚焦，ProseMirror 只在编辑器聚焦时才把选区写进 DOM（否则看不到高亮）
  editor._tiptapEditor
    .chain()
    .focus(null)
    .setTextSelection({ from, to })
    .scrollIntoView()
    .run();
  return true;
};

/** rune 下标 -> UTF-16 偏移（后端 Position 按 rune 计，前端字符串按 UTF-16 计） */
const runeToCodeUnit = (text: string, runeIndex: number) => {
  if (runeIndex <= 0) return 0;
  let units = 0;
  let runes = 0;
  for (const ch of text) {
    if (runes >= runeIndex) break;
    units += ch.length;
    runes += 1;
  }
  return units;
};

interface PlainBlockNoteEditorProps {
  /** 纯文本正文，段落以 \n 分隔 */
  content: string;
  /** 用户编辑后的正文（组件内不做防抖） */
  onChange: (text: string) => void;
  /** 用户实际输入时触发，用于码字统计 */
  onTyping?: () => void;
  /** 外部强制重新灌入正文（切换章节 / 版本恢复） */
  reloadKey?: number;
  /** 全文检索定位请求：正文灌入后跳转到匹配处 */
  jumpRequest?: { id: number; keyword: string; position: number } | null;
  editable?: boolean;
  theme?: "light" | "dark";
  style?: React.CSSProperties;
  handleRef?: React.MutableRefObject<PlainBlockNoteHandle | null>;
}

const normalize = (text: string) => text.replace(/\n+$/, "");

const PlainBlockNoteEditor: React.FC<PlainBlockNoteEditorProps> = ({
  content,
  onChange,
  onTyping,
  reloadKey,
  jumpRequest,
  editable = true,
  theme = "light",
  style,
  handleRef,
}) => {
  const editor = useCreateBlockNote({
    schema,
    initialContent: plainTextToBlocks(content) as any,
    // 章节编辑器不需要占位提示（默认为 “Enter text or type '/' for commands”）
    placeholders: { default: "", emptyDocument: "", paragraph: "" },
  });
  // 程序性替换 blocks（切章节/一键排版）时不计入打字
  const suppressRef = useRef(false);
  // 已消费的全文检索定位请求 id，避免重复跳转
  const lastJumpIdRef = useRef(0);

  // 外部正文变化时重新灌入；文本一致则不动，避免打断光标
  useEffect(() => {
    if (normalize(blocksToPlainText(editor.document)) === normalize(content))
      return;
    suppressRef.current = true;
    editor.replaceBlocks(editor.document, plainTextToBlocks(content) as any);
    window.setTimeout(() => {
      suppressRef.current = false;
    }, 100);
  }, [content, reloadKey, editor]);

  // 编辑器句柄：一键排版 / 读取正文 / 整体替换正文
  useEffect(() => {
    if (!handleRef) return;
    handleRef.current = {
      autoFormat: () => {
        const lines = blocksToPlainText(editor.document)
          .split("\n")
          .map((line) => {
            const text = line
              .replace(/^[\s\u3000]+/, "")
              .replace(/[\s\u3000]+$/, "");
            return text ? `    ${text}` : "";
          });
        suppressRef.current = true;
        editor.replaceBlocks(
          editor.document,
          lines.map((line) => ({ type: "paragraph", content: line })) as any,
        );
        window.setTimeout(() => {
          suppressRef.current = false;
        }, 100);
        return lines.join("\n");
      },
      getText: () => blocksToPlainText(editor.document),
      setText: (text: string) => {
        suppressRef.current = true;
        editor.replaceBlocks(
          editor.document,
          plainTextToBlocks(text) as any,
        );
        window.setTimeout(() => {
          suppressRef.current = false;
        }, 100);
      },
      countMatches: (query: string) =>
        collectMatches(buildTextIndex(editor).flat, query).length,
      jumpToMatch: (query: string, index: number) => {
        const { flat, positions } = buildTextIndex(editor);
        const ranges = collectMatches(flat, query);
        if (!ranges.length) return false;
        const target = ranges[((index % ranges.length) + ranges.length) % ranges.length];
        return selectRange(editor, positions, target.start, target.end);
      },
      jumpToOffset: (query: string, position: number) => {
        const { flat, positions } = buildTextIndex(editor);
        const ranges = collectMatches(flat, query);
        if (!ranges.length) return false;
        // 后端给的是 rune 下标（1 起），转成 UTF-16 偏移后取“不晚于该位置”的最后一处匹配
        const target = runeToCodeUnit(flat, Math.max(position - 1, 0));
        let best = 0;
        for (let i = 0; i < ranges.length; i++) {
          if (ranges[i].start <= target) best = i;
          else break;
        }
        return selectRange(editor, positions, ranges[best].start, ranges[best].end);
      },
    };
    return () => {
      handleRef.current = null;
    };
  }, [editor, handleRef]);

  // 全文检索定位：目标章节正文灌入后跳转到匹配处（同一请求只执行一次）
  useEffect(() => {
    if (!jumpRequest || jumpRequest.id === lastJumpIdRef.current) return;
    lastJumpIdRef.current = jumpRequest.id;
    const timer = window.setTimeout(() => {
      handleRef?.current?.jumpToOffset(jumpRequest.keyword, jumpRequest.position);
    }, 0);
    return () => window.clearTimeout(timer);
  }, [jumpRequest, content, reloadKey, handleRef]);

  return (
    <div className="plain-bn w-full min-h-full" style={style}>
      <BlockNoteView
        editor={editor}
        theme={theme}
        editable={editable}
        formattingToolbar={false}
        linkToolbar={false}
        slashMenu={false}
        sideMenu={false}
        filePanel={false}
        tableHandles={false}
        emojiPicker={false}
        onChange={() => {
          if (suppressRef.current) return;
          onTyping?.();
          onChange(blocksToPlainText(editor.document));
        }}
      />
    </div>
  );
};

export default PlainBlockNoteEditor;
