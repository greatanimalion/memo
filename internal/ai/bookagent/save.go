package bookagent

//持久化层：创建本次对话记录、保存消息、自动保存 Writer 正文、去重复章节标题、判断有效正文、发 chapter_saved 事件、更新任务完成状态。
import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
)

// initConversation 为本次用户输入创建新记录。用户输入存于 Title，
// Agent 回答累积在 Messages，Status 记录结果（done/error/cancelled）。
func (r *bookAgentRun) initConversation() {
	r.recordID = store.NewID()
	r.conversation = nil
	_, _ = store.CreateBookAgent(&store.BookAgent{
		ID:       r.recordID,
		BookID:   r.bookID,
		Title:    r.prompt,
		Messages: json.RawMessage("[]"),
		Status:   "running",
	})
	r.sse.Write("user_message", jsonPayload(userMessageEvent{
		Agent:     "user",
		Role:      "user",
		Content:   r.prompt,
		Timestamp: time.Now().UnixMilli(),
		RecordID:  r.recordID,
	}))
}

// saveMessages 将整个对话写回 bookAgent 记录。
func (r *bookAgentRun) saveMessages() {
	if r.recordID == "" {
		return
	}
	raw, err := marshalNoHTML(r.conversation)
	if err != nil {
		raw = []byte("[]")
	}
	if _, err := store.UpdateBookAgent(r.recordID, map[string]any{"messages": string(raw)}); err != nil {
		log.Printf("BookAgent 保存对话失败: %v", err)
	}
}

// stripChapterHeading 去掉正文开头重复的“# 第X章 标题”行。
func stripChapterHeading(content string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if domain.ChapterHeadingRe.MatchString(line) {
			return strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
		}
		break
	}
	return strings.TrimSpace(content)
}

// isRealChapterContent 粗略判断是否为真正的章节正文（而非调度/工具文本）。
// 只拦截明显的调度痕迹，避免正文中正常出现的“已收到”等词误伤。
func isRealChapterContent(content string) bool {
	trimmed := strings.TrimSpace(content)
	if jsLen(trimmed) <= 100 {
		return false
	}
	return !strings.Contains(trimmed, "route(") &&
		!strings.Contains(trimmed, "<｜｜DSML｜｜")
}

// persistChapter 把正文写入当前章节：已有章节（返工/续写）更新同一行，
// 否则新建一章。返回章节记录与是否新建。
func (r *bookAgentRun) persistChapter(bookID, title, content string, order int64) (*store.Chapter, bool, error) {
	if r.chapterID != "" {
		chapter, err := store.UpdateChapter(r.chapterID, map[string]any{
			"title": title, "aiRes": content, "wordCount": int64(jsLen(content)),
			"isAi": int64(1),
		})
		if err != nil || chapter == nil {
			return chapter, false, err
		}
		r.setLastDraft(content)
		r.emitChapterSaved(chapter, false)
		return chapter, false, nil
	}

	created := &store.Chapter{
		ID:     store.NewID(),
		BookID: bookID,
		Title:  title,
		// AI 生成的正文只写 aiRes，content 留给人工写作。
		AIRes:     content,
		IsAI:      1,
		WordCount: int64(jsLen(content)),
		Order:     order,
		Metadata:  json.RawMessage("{}"),
	}
	if _, err := store.CreateChapter(created); err != nil {
		return nil, false, err
	}
	r.chapterID = created.ID
	r.setLastDraft(content)
	r.emitChapterSaved(created, true)
	return created, true, nil
}

// autoSaveWriter 保存 writer 产出：新章创建，返工/续写则更新当前章节。
// 返回是否成功写入数据库。
func (r *bookAgentRun) autoSaveWriter(content string) bool {
	if !isRealChapterContent(content) {
		return false
	}
	ch := r.currentChapter()
	title := strings.TrimSpace(ch.Title)
	if title == "" {
		title = fmt.Sprintf("第%d章", r.chapterNumber())
	}
	pureContent := stripChapterHeading(content)
	if jsLen(pureContent) <= 50 {
		return false
	}

	chapter, _, err := r.persistChapter(r.bookID, title, pureContent, int64(r.chapterNumber()))
	if err != nil {
		log.Printf("[auto-save] 章节保存失败: %v", err)
		return false
	}
	if chapter == nil {
		return false
	}
	r.recordSharedContext(fmt.Sprintf("第%d章《%s》已写完（%d 字）", r.chapterNumber(), title, jsLen(pureContent)))
	r.refreshCommonContext()
	return true
}

// emitChapterSaved 在章节写库成功后推送 chapter_saved 事件，
// 前端据此立即刷新章节列表，无需等整轮流程结束。
func (r *bookAgentRun) emitChapterSaved(chapter *store.Chapter, created bool) {
	// 单测等无 SSE 输出通道的场景直接跳过
	if chapter == nil || r.sse == nil {
		return
	}
	r.sse.Write("chapter_saved", jsonPayload(chapterSavedEvent{
		Agent:     r.currentAgent,
		ChapterID: chapter.ID,
		Title:     chapter.Title,
		Order:     chapter.Order,
		Created:   created,
	}))
}

// ──────────────────── 数据库记录 ────────────────────

func (r *bookAgentRun) finish(status string) {
	r.saveMessages()
	if _, err := store.UpdateBookAgent(r.recordID, map[string]any{"status": status}); err != nil {
		log.Printf("BookAgent 更新记录失败: %v", err)
	}
}
