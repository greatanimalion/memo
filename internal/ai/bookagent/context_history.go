package bookagent

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"memo/internal/ai/bookagent/store"
)

func (r *bookAgentRun) buildHistoryContext() string {
	records, err := store.GetBookAgentsByBookID(r.bookID) // 按 createdAt 倒序
	if err != nil {
		return ""
	}
	history := make([]convMessage, 0)
	for i := len(records) - 1; i >= 0; i-- {
		rec := records[i]
		if rec.ID == r.recordID {
			continue
		}
		if rec.Title != "" {
			history = append(history, convMessage{Agent: "user", Role: "user", Content: rec.Title})
		}
		var msgs []convMessage
		if err := json.Unmarshal(rec.Messages, &msgs); err == nil {
			history = append(history, msgs...)
		}
	}
	if len(history) > bookAgentHistoryMaxMessages {
		history = history[len(history)-bookAgentHistoryMaxMessages:]
	}
	var sb strings.Builder
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		label := "用户"
		if m.Role == "assistant" && m.Agent != "" && m.Agent != "user" {
			label = m.Agent
		}
		content := m.Content
		if len([]rune(content)) > bookAgentHistoryMaxChars {
			content = string([]rune(content)[:bookAgentHistoryMaxChars]) + "..."
		}
		fmt.Fprintf(&sb, "[%s] %s\n", label, content)
	}
	return strings.TrimSpace(sb.String())
}

const (
	bookAgentHistoryMaxMessages = 40
	bookAgentHistoryMaxChars    = 3000
)

// previousChapterContext 返回上一章末尾片段，用于让新章节自然承接前文。
// 只读取上一章一行，避免随章节增多而反复载入整本书的正文。
func (r *bookAgentRun) previousChapterContext() string {
	order := r.chapterNumber() - 1
	if order <= 0 {
		return ""
	}
	previous, err := store.GetChapterByOrder(r.bookID, int64(order))
	if err != nil || previous == nil {
		return ""
	}
	text := previous.EffectiveContent()
	if isBlank(text) {
		return ""
	}
	return fmt.Sprintf("## 上一章《%s》结尾（承接用）\n\n%s", previous.Title, tailText(text, 1200))
}

// characterProfilesText 把人物档案渲染成精简文本，供工具与公共上下文复用。
// skipSlotBit 为 true 时跳过 Agent 为功能槽位生成的临时配角。
func (r *bookAgentRun) loadUserBackground() {
	bg, err := store.GetBookBackground(r.bookID)
	if err != nil {
		log.Printf("BookAgent 读取背景设定失败: %v", err)
		return
	}
	r.userBackground = bg
}

// userBackgroundContext 把背景七项渲染为紧凑文本，空项跳过。
