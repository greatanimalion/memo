package bookagent

import "memo/internal/ai/agent/event"

const doneEventText = event.DoneText

type agentEvent = event.Agent
type userMessageEvent = event.UserMessage
type chapterSavedEvent = event.ChapterSaved
type askUserEvent = event.AskUser
type askOption = event.AskOption
type toolResultEvent = event.ToolResult
type bookAgentToolCallEvent = event.ToolCall

func jsonPayload(v any) string {
	return event.JSONPayload(v)
}
