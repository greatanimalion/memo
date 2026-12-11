package agent

import "memo/internal/ai/agent/event"

const (
	cancelEventText = event.CancelText
	doneEventText   = event.DoneText
)

// Emitter 是处理器使用的 SSE 输出接口（由 *response.SSE 实现）。
type Emitter = event.Emitter

type toolCallEvent = event.ToolCall
type toolResultEvent = event.ToolResult

func jsonPayload(v any) string {
	return event.JSONPayload(v)
}
