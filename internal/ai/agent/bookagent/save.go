package bookagent

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"memo/internal/db"
)

// initConversation 为本次用户输入创建新记录。用户输入存于 Title，
// Agent 回答累积在 Messages，Status 记录结果（done/error/cancelled）。
func (r *bookAgentRun) initConversation() {
	r.recordID = db.NewID()
	r.conversation = nil
	_, _ = db.CreateBookAgent(&db.BookAgent{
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
	if _, err := db.UpdateBookAgent(r.recordID, map[string]any{"messages": string(raw)}); err != nil {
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
		if bookAgentChapterHeadingRe.MatchString(line) {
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

// autoSaveWriter 保存 writer 产出：新章创建，返工/续写则更新当前章节。
func (r *bookAgentRun) autoSaveWriter(content string) {
	if !isRealChapterContent(content) {
		return
	}
	ch := r.currentChapter()
	title := strings.TrimSpace(ch.Title)
	if title == "" {
		title = fmt.Sprintf("第%d章", r.chapterNumber())
	}
	pureContent := stripChapterHeading(content)
	if jsLen(pureContent) <= 50 {
		return
	}

	if r.chapterID != "" {
		// 返工或续写：更新同一条章节。AI 正文写入 aiRes。
		updated, err := db.UpdateChapter(r.chapterID, map[string]any{
			"title": title, "aiRes": pureContent, "wordCount": int64(jsLen(pureContent)),
			"isAi": int64(1),
		})
		if err != nil {
			log.Printf("[auto-save] 章节更新失败: %v", err)
			return
		}
		r.setLastDraft(pureContent)
		r.recordSharedContext(fmt.Sprintf("第%d章《%s》已写完（%d 字）", r.chapterNumber(), title, jsLen(pureContent)))
		r.refreshCommonContext()
		// 章节已写库，立即通知前端刷新章节列表
		r.emitChapterSaved(updated, false)
		return
	}

	created, err := db.CreateChapter(&db.Chapter{
		ID:     db.NewID(),
		BookID: r.bookID,
		Title:  title,
		// AI 生成的正文只写 aiRes，content 留给人工写作。
		AIRes:     pureContent,
		IsAI:      1,
		WordCount: int64(jsLen(pureContent)),
		Order:     int64(r.chapterNumber()),
		Metadata:  json.RawMessage("{}"),
	})
	if err != nil {
		log.Printf("[auto-save] 章节创建失败: %v", err)
		return
	}
	r.chapterID = created.ID
	r.setLastDraft(pureContent)
	r.recordSharedContext(fmt.Sprintf("第%d章《%s》已写完（%d 字）", r.chapterNumber(), title, jsLen(pureContent)))
	r.refreshCommonContext()
	// 新章节已创建，立即通知前端刷新章节列表
	r.emitChapterSaved(created, true)
}

// emitChapterSaved 在章节写库成功后推送 chapter_saved 事件，
// 前端据此立即刷新章节列表，无需等整轮流程结束。
func (r *bookAgentRun) emitChapterSaved(chapter *db.Chapter, created bool) {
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
	if _, err := db.UpdateBookAgent(r.recordID, map[string]any{"status": status}); err != nil {
		log.Printf("BookAgent 更新记录失败: %v", err)
	}
}
