package bookagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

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

// toolGetChapter 读取指定章节正文；省略 chapterId 时返回当前书籍最后一章。
// 这让 writer / consistency 能访问真实正文，而不是只看元数据。
func (r *bookAgentRun) toolGetChapter(args getChapterArgs) (string, error) {
	chapterID := args.ChapterID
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
	return formatChapterForAgent(chapter), nil
}

func formatChapterForAgent(chapter *store.Chapter) string {
	if chapter == nil {
		return "未找到章节"
	}
	return fmt.Sprintf("# %s\n\n%s", chapter.Title, clipText(chapter.EffectiveContent(), prompts.MaxToolResultChars))
}
