package event

import (
	"bytes"
	"encoding/json"
	"strings"
)

const (
	CancelText = "请求已取消"
	DoneText   = "[DONE]"
)

// Emitter 是处理器使用的 SSE 输出接口（由 *response.SSE 实现）。
type Emitter interface {
	Write(event, data string)
}

// ToolCall 是工具调用开始事件的载荷。
type ToolCall struct {
	Agent string `json:"agent,omitempty"`
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
}

// ToolResult 是工具执行结果事件的载荷。
type ToolResult struct {
	Agent string `json:"agent,omitempty"`
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
	// Title 是结构化标题（如书名），供前端直接展示；有值时不再重复下发 Result。
	Title  string `json:"title,omitempty"`
	Result string `json:"result,omitempty"`
}

// UserMessage 是 user_message 事件的载荷。
type UserMessage struct {
	Agent     string `json:"agent"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Timestamp int64  `json:"timestamp"`
	RecordID  string `json:"recordId"`
}

// ChapterSaved 表示一次章节写库成功，前端据此立即刷新章节列表。
type ChapterSaved struct {
	Agent     string `json:"agent,omitempty"`
	ChapterID string `json:"chapterId"`
	Title     string `json:"title"`
	Order     int64  `json:"order"`
	Created   bool   `json:"created"`
}

// AskOption 是「向用户提问」的一个候选项：Label 为按钮主文案，
// Description 为补充说明（如时间、字数），Value 是用户选择后回填给 AI 的文本。
type AskOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Value       string `json:"value"`
}

// AskUser 表示 Agent 遇到不确定的信息，需要用户从候选项中自行选择。
type AskUser struct {
	Agent    string      `json:"agent,omitempty"`
	Question string      `json:"question"`
	Options  []AskOption `json:"options"`
}

// Agent 表示当前正在执行的 Agent 节点。
type Agent struct {
	Name string `json:"name"`
}

// JSONPayload 完全按照 JSON.stringify 的方式渲染载荷：不做 HTML 转义、
// 无末尾换行、保持结构体字段顺序。
func JSONPayload(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(buf.String(), "\n")
}
