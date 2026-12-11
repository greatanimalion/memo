package bookagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"memo/internal/ai/bookagent/prompts"
	"memo/internal/ai/bookagent/store"
)

type bookInfoChapter struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	WordCount int64  `json:"wordCount"`
	Order     int64  `json:"order"`
}

type bookInfoPayload struct {
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Tags         json.RawMessage   `json:"tags"`
	ChapterCount int               `json:"chapterCount"`
	VolumeCount  int               `json:"volumeCount"`
	Chapters     []bookInfoChapter `json:"chapters"`
}

func (r *bookAgentRun) toolGetBookInfo(args getBookInfoArgs) (string, error) {
	bookID := args.BookID
	book, err := store.GetBook(bookID)
	if err != nil {
		return "", err
	}
	if book == nil {
		return "未找到指定书籍", nil
	}
	chapters, err := store.GetChapterMetaByBookID(bookID)
	if err != nil {
		return "", err
	}
	volumes, err := store.GetVolumesByBookID(bookID)
	if err != nil {
		return "", err
	}

	items := make([]bookInfoChapter, 0, len(chapters))
	for _, c := range chapters {
		items = append(items, bookInfoChapter{ID: c.ID, Title: c.Title, WordCount: c.WordCount, Order: c.Order})
	}
	tags := book.Tags
	if len(tags) == 0 {
		tags = json.RawMessage("[]")
	}
	payload := bookInfoPayload{
		Title:        book.Title,
		Description:  book.Description,
		Tags:         tags,
		ChapterCount: len(chapters),
		VolumeCount:  len(volumes),
		Chapters:     items,
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// toolFindChapters 按标题在数据库里搜索章节，用于把「用户用章节名指代某一章」
// 解析成唯一的 chapterId；唯一命中时记录为目标章节，后续工具直接按 id 操作。
func (r *bookAgentRun) toolFindChapters(args findChaptersArgs) (string, error) {
	title := strings.TrimSpace(args.Title)
	if title == "" {
		return "章节查找失败：缺少 title", nil
	}
	bookID := strings.TrimSpace(args.BookID)
	if bookID == "" {
		bookID = r.bookID
	}
	matches, err := store.FindChaptersByTitle(bookID, title)
	if err != nil {
		return "", err
	}
	switch len(matches) {
	case 0:
		return fmt.Sprintf("未找到标题包含 %q 的章节，请核对章节名", title), nil
	case 1:
		m := matches[0]
		r.targetChapterID = m.ID
		r.recordSharedContext(fmt.Sprintf("目标章节：%s（id: %s，第 %d 章）", m.Title, m.ID, m.Order))
		return fmt.Sprintf("已定位章节：%s（id: %s，第 %d 章，%d 字）。后续修改请使用 chapterId=%s",
			m.Title, m.ID, m.Order, m.WordCount, m.ID), nil
	default:
		// 命中多个候选：走通用提问模块，让用户按更新时间自己选择要改哪一章。
		options := make([]askOption, 0, len(matches))
		var sb strings.Builder
		fmt.Fprintf(&sb, "标题包含 %q 的章节有 %d 个，请按更新时间判断要修改哪一章：", title, len(matches))
		for _, m := range matches {
			fmt.Fprintf(&sb, "\n- [%d] %s（id: %s，%d 字，更新于 %s）",
				m.Order, m.Title, m.ID, m.WordCount, formatChoiceTime(m.UpdatedAt))
			options = append(options, askOption{
				Label:       fmt.Sprintf("第%d章 %s", m.Order, m.Title),
				Description: fmt.Sprintf("%d 字 · 更新于 %s", m.WordCount, formatChoiceTime(m.UpdatedAt)),
				Value:       fmt.Sprintf("请修改章节「%s」（chapterId: %s，第 %d 章）", m.Title, m.ID, m.Order),
			})
		}
		answer, err := r.askUser(sb.String(), options)
		if err != nil {
			return "", err
		}
		return answer, nil
	}
}

// formatChoiceTime 把毫秒时间戳渲染成「01-02 15:04」，供模型与前端按时间判断。
func formatChoiceTime(ms int64) string {
	if ms <= 0 {
		return "未知时间"
	}
	return time.UnixMilli(ms).Format("01-02 15:04")
}

// toolGetChapter 读取指定章节正文；省略 chapterId 时优先读取本次运行正在处理
// 或已定位的目标章节，否则返回当前书籍最后一章。
func (r *bookAgentRun) toolGetChapter(args getChapterArgs) (string, error) {
	chapterID := args.ChapterID
	if chapterID == "" && strings.TrimSpace(args.BookID) == "" {
		if id := r.chapterID; id != "" {
			chapterID = id
		} else {
			chapterID = r.targetChapterID
		}
	}
	if chapterID != "" {
		chapter, err := store.GetChapter(chapterID)
		if err != nil {
			return "", err
		}
		if chapter == nil {
			return "未找到指定章节", nil
		}
		return formatChapterForAgent(chapter), nil
	}

	bookID := args.BookID
	if bookID == "" {
		bookID = r.bookID
	}
	chapter, err := store.GetLastChapterByBookID(bookID)
	if err != nil {
		return "", err
	}
	if chapter == nil {
		return "该书暂无已保存章节", nil
	}
	// 前端「新建章节」或上次任务中断会留下没有正文的空占位章节；
	// 直接返回它会让 Writer 误以为这是需要修改的旧章节，从而反复 update 空章。
	// 这里跳过空章，只返回最近一次真正写过正文的章节。
	if strings.TrimSpace(chapter.EffectiveContent()) == "" {
		prev, err := lastWrittenChapter(bookID)
		if err != nil {
			return "", err
		}
		if prev == nil {
			return "该书暂无已保存的正文（最新章节为空），请直接创作新章节", nil
		}
		chapter = prev
	}
	return formatChapterForAgent(chapter), nil
}

// lastWrittenChapter 返回本书最近一个有正文的章节，用于跳过空占位章节。
func lastWrittenChapter(bookID string) (*store.Chapter, error) {
	metas, err := store.GetChapterMetaByBookID(bookID)
	if err != nil {
		return nil, err
	}
	for i := len(metas) - 1; i >= 0; i-- {
		if metas[i].WordCount <= 0 {
			continue
		}
		chapter, err := store.GetChapter(metas[i].ID)
		if err != nil {
			return nil, err
		}
		if chapter != nil && strings.TrimSpace(chapter.EffectiveContent()) != "" {
			return chapter, nil
		}
	}
	return nil, nil
}

func formatChapterForAgent(chapter *store.Chapter) string {
	if chapter == nil {
		return "未找到章节"
	}
	return fmt.Sprintf("# %s\n\n%s", chapter.Title, clipText(chapter.EffectiveContent(), prompts.MaxToolResultChars))
}
