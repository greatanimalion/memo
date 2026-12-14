import React, { useCallback, useRef, useState } from "react";
import { useWriterStore } from "@renderer/store/useWriterStore";
import { Button, Input, Popover, message } from "antd";
import {
  ExpandOutlined,
  CompressOutlined,
  SaveOutlined,
  CloudOutlined,
  CloudDownloadOutlined,
  FormatPainterOutlined,
  SearchOutlined,
  UpOutlined,
  DownOutlined,
} from "@ant-design/icons";
import useAppStore from "@renderer/store/app";
import { debounce, validateSafeName } from "@renderer/utils";
import { FontFamily } from "@renderer/types/common";
import { markTyping } from "@renderer/store/useUsageStore";
import PlainBlockNoteEditor, {
  type PlainBlockNoteHandle,
} from "@renderer/components/PlainBlockNoteEditor";

const fontFamilyMap: Record<FontFamily, string> = {
  sans: "sans-serif",
  serif: "serif",
  mono: '"Courier New", monospace',
  kaiti: '"KaiTi", "STKaiti", serif',
  songti: '"SimSun", "STSong", serif',
};

const EditorArea: React.FC = () => {
  const [lineCount, setLineCount] = useState(1);
  const [column, setColumn] = useState(1);
  const [editingTitle, setEditingTitle] = useState(false);
  const [titleValue, setTitleValue] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const [findText, setFindText] = useState("");
  const [replaceText, setReplaceText] = useState("");
  const [matchIndex, setMatchIndex] = useState(-1);
  const titleInputRef = useRef<HTMLInputElement>(null);
  const plainEditorRef = useRef<PlainBlockNoteHandle | null>(null);
  const editorSettings = useWriterStore((s) => s.editorSettings);
  const editorBg = useWriterStore((s) => s.editorBg);
  const autoSave = useWriterStore((s) => s.autoSave);
  const setAutoSave = useWriterStore((s) => s.setAutoSave);
  const updateChapterContent = useWriterStore((s) => s.updateChapterContent);
  const updateChapterTitle = useWriterStore((s) => s.updateChapterTitle);
  const currentChapter = useWriterStore((s) => s.currentChapter);
  const contentReloadKey = useWriterStore((s) => s.contentReloadKey);
  const searchJump = useWriterStore((s) => s.searchJump);
  const appStore = useAppStore();

  const LINE_HEIGHT_PX = Math.round(editorSettings.fontSize * editorSettings.lineHeight);
  const LINE_COLOR = "#343434"; // 或从主题读取

  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="100%" height="${LINE_HEIGHT_PX}">
  <line x1="0" y1="${LINE_HEIGHT_PX - 0.5}" x2="100%" y2="${LINE_HEIGHT_PX - 0.5}"
        stroke="${LINE_COLOR}" stroke-width="1" shape-rendering="crispEdges"/>
</svg>`;
  const editorStyle: React.CSSProperties = {
    fontFamily: fontFamilyMap[editorSettings.fontFamily],
    fontSize: `${editorSettings.fontSize}px`,
    lineHeight: `${LINE_HEIGHT_PX}px`,
    fontWeight: editorSettings.fontWeight,
    backgroundImage: `url("data:image/svg+xml,${encodeURIComponent(svg)}")`,
    backgroundSize: `100% ${LINE_HEIGHT_PX}px`,
    backgroundRepeat: "repeat-y",
    // 保留段首空格/制表符，否则自动排版的缩进会被 HTML 折叠掉
    whiteSpace: "pre-wrap",
    tabSize: 4,
  };

  const isDarkBg =
    editorBg?.type === "color" && ["#1e1e2e"].includes(editorBg.value);

  const handleStartEditTitle = () => {
    if (!currentChapter) return;
    setTitleValue(currentChapter.title);
    setEditingTitle(true);
    setTimeout(() => titleInputRef.current?.focus(), 0);
  };

  const handleSaveTitle = () => {
    const trimmed = titleValue.trim();
    const titleError = validateSafeName(trimmed, "章节名");
    if (titleError) {
      message.error(titleError);
      return;
    }
    if (currentChapter && trimmed !== currentChapter.title) {
      updateChapterTitle(currentChapter.id, trimmed);
    }
    setEditingTitle(false);
  };

  const updateCounters = (text: string) => {
    const lines = text.split("\n");
    setLineCount(lines.length || 1);
    setColumn(lines[lines.length - 1]?.length + 1 || 1);
  };

  // 编辑正文：防抖落库 + 更新底部行列信息
  const handleTextChange = useCallback(
    debounce((text: string) => {
      if (currentChapter?.id) {
        updateChapterContent(currentChapter.id, text);
      }
      updateCounters(text);
    }, 500),
    [currentChapter?.id, updateChapterContent],
  );

  // 一键排版：立即落库，不等防抖（切换章节会重新从后端拉取正文）
  const handleAutoFormat = () => {
    const text = plainEditorRef.current?.autoFormat();
    if (!text || !currentChapter?.id) return;
    updateChapterContent(currentChapter.id, text);
    updateCounters(text);
    if (!useWriterStore.getState().autoSave) {
      void useWriterStore.getState().saveCurrentChapter();
    }
  };

  // 当前正文：优先取编辑器内的最新内容，避免防抖落库的延迟
  const readCurrentText = () =>
    plainEditorRef.current?.getText() ?? currentChapter?.content ?? "";

  const matchCount = (() => {
    if (!searchOpen || !findText) return 0;
    return plainEditorRef.current?.countMatches(findText) ?? 0;
  })();

  // 跳到第 index 个匹配（循环），并选中/滚动到可视区域
  const jumpToMatch = (index: number) => {
    if (!findText || !matchCount) return;
    const next = ((index % matchCount) + matchCount) % matchCount;
    setMatchIndex(next);
    plainEditorRef.current?.jumpToMatch(findText, next);
  };

  // 全文替换：替换后立即落库，手动保存模式下顺带保存
  const handleReplaceAll = () => {
    if (!findText) return;
    const text = readCurrentText();
    const count = text.split(findText).length - 1;
    if (!count) {
      message.info("没有找到匹配的内容");
      return;
    }
    const next = text.split(findText).join(replaceText);
    plainEditorRef.current?.setText(next);
    setMatchIndex(-1);
    if (currentChapter?.id) {
      updateChapterContent(currentChapter.id, next);
      updateCounters(next);
      if (!useWriterStore.getState().autoSave) {
        void useWriterStore.getState().saveCurrentChapter();
      }
    }
    message.success(`已替换 ${count} 处`);
  };

  return (
    <div className="flex-1 flex flex-col min-w-0">
      {/* 顶部信息栏 */}
      <div
        className={`flex items-center justify-between px-5 py-2.5 border-b transition-colors duration-200 ${appStore.isBookScreen
          ? isDarkBg
            ? "bg-theme-primary/80 border-theme backdrop-blur-sm"
            : "bg-theme-primary/60 border-theme-light backdrop-blur-sm"
          : "bg-theme-primary/80 border-theme-light backdrop-blur-sm"
          }`}
      >
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1.5">
            <span className="text-[13px] text-theme-secondary">标题:</span>
            {editingTitle ? (
              <input
                ref={titleInputRef}
                value={titleValue}
                onChange={(e) => setTitleValue(e.target.value)}
                onBlur={handleSaveTitle}
                className="text-[13px] bg-transparent border-b border-accent outline-none px-0.5 text-theme-primary min-w-0"
              />
            ) : (
              <span
                onDoubleClick={handleStartEditTitle}
                className="text-[13px] text-theme-primary cursor-pointer hover:text-accent transition-colors"
              >
                《{currentChapter?.title}》
              </span>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-3 text-[12px] mr-2 text-theme-muted">
            <Button
              size="small"
              type="text"
              icon={<FormatPainterOutlined className="text-sm" />}
              onClick={handleAutoFormat}
              title="一键排版：清除每段首尾空格，并在段首缩进四格"
            >
              一键排版
            </Button>
            <Popover
              trigger="click"
              placement="bottomRight"
              open={searchOpen}
              onOpenChange={setSearchOpen}
              content={
                <div className="w-64 flex flex-col gap-2">
                  <Input
                    size="small"
                    allowClear
                    placeholder="查找内容"
                    value={findText}
                    onChange={(e) => {
                      setFindText(e.target.value);
                      // 输入时只统计，不自动跳转（跳转会聚焦编辑器、抢走输入框焦点）
                      setMatchIndex(-1);
                    }}
                    onPressEnter={() => jumpToMatch(matchIndex + 1)}
                  />
                  <Input
                    size="small"
                    allowClear
                    placeholder="替换为（留空即删除）"
                    value={replaceText}
                    onChange={(e) => setReplaceText(e.target.value)}
                    onPressEnter={handleReplaceAll}
                  />
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[11px] text-theme-muted">
                      {findText
                        ? matchIndex < 0
                          ? `共 ${matchCount} 处`
                          : `第 ${matchIndex + 1} / ${matchCount} 处`
                        : "输入要查找的内容"}
                    </span>
                    <div className="flex items-center gap-1">
                      <Button
                        size="small"
                        type="text"
                        icon={<UpOutlined className="text-xs" />}
                        disabled={!matchCount}
                        onClick={() => jumpToMatch(matchIndex - 1)}
                        title="上一个"
                      />
                      <Button
                        size="small"
                        type="text"
                        icon={<DownOutlined className="text-xs" />}
                        disabled={!matchCount}
                        onClick={() => jumpToMatch(matchIndex + 1)}
                        title="下一个"
                      />
                    </div>
                  </div>
                  <Button
                    size="small"
                    type="primary"
                    block
                    disabled={!findText || matchCount === 0}
                    onClick={handleReplaceAll}
                  >
                    全部替换
                  </Button>
                </div>
              }
            >
              <Button
                size="small"
                type="text"
                icon={<SearchOutlined className="text-sm" />}
              >
                查找替换
              </Button>
            </Popover>
          </div>
          <Button
            size="small"
            type="text"
            icon={
              autoSave ? (
                <CloudOutlined className="text-sm text-accent" />
              ) : (
                <CloudDownloadOutlined className="text-sm" />
              )
            }
            onClick={() => setAutoSave(!autoSave)}
            title={autoSave ? "自动保存中" : "手动保存模式"}
          />
          {!autoSave && (
            <Button
              size="small"
              type="text"
              icon={<SaveOutlined className="text-sm" />}
              onClick={() => useWriterStore.getState().saveCurrentChapter()}
              title="保存当前章节"
            />
          )}
          <Button
            size="small"
            type="text"
            icon={
              appStore.isBookScreen ? (
                <CompressOutlined className="text-sm" />
              ) : (
                <ExpandOutlined className="text-sm"/>
              )
            }
            onClick={
              !appStore.isBookScreen
                ? appStore.intoBookScreen
                : appStore.exitBookScreen
            }
            title={appStore.isBookScreen ? "退出全屏" : "全屏编辑 "}
          />
        </div>
      </div>

      {/* 编辑区主体 */}
      <div className="flex-1 flex overflow-hidden">
        <div className="flex-1 overflow-y-auto relative transition-colors duration-200">
          {editorBg?.type === "image" && (
            <div className="absolute inset-0 bg-theme-primary/70 backdrop-blur-[1px]" />
          )}
          <div
            className={`w-full min-h-full relative z-10 m-auto! px-5 py-6 ${appStore.isBookScreen? "max-w-4xl mx-auto": ""}`}
          >
            <PlainBlockNoteEditor
              content={currentChapter?.content ?? ""}
              onChange={handleTextChange}
              onTyping={markTyping}
              reloadKey={contentReloadKey}
              // 全文检索点到其它章节时，等目标章节加载完再定位
              jumpRequest={
                searchJump && searchJump.chapterId === currentChapter?.id
                  ? searchJump
                  : undefined
              }
              theme={isDarkBg ? "dark" : "light"}
              style={editorStyle}
              handleRef={plainEditorRef}
            />
          </div>
        </div>
      </div>

      {/* 底部状态栏 */}
      <div
        className={`px-5 py-1.5 border-t flex items-center justify-between text-[11px] transition-colors duration-200 ${isDarkBg
          ? "bg-theme-primary/60 border-theme text-theme-muted backdrop-blur-sm"
          : "bg-theme-primary/60 border-theme-light text-theme-muted backdrop-blur-sm"
          }`}>
        <div className="flex items-center gap-3">
          <span className={`px-1.5 py-0.5 rounded ${isDarkBg ? "bg-theme-tertiary text-theme-muted" : "bg-theme-secondary text-theme-muted"}`}>
            LF
          </span>
        </div>
        <div className="flex items-center gap-3">
          <span>
            行 {lineCount}，列 {column}
          </span>
          <span className="text-theme-light">|</span>
          <span>{currentChapter?.wordCount} 字</span>
        </div>
      </div>
    </div>
  );
};

export default EditorArea;
