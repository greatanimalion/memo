package agent

import (
	"encoding/json"
	"fmt"
	"time"

	"memo/internal/ai/llm"
)

// ──────────────────── SSE 载荷结构 ────────────────────

type agentEvent struct {
	Name string `json:"name"`
}

type bookAgentToolCallEvent struct {
	Agent string `json:"agent"`
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
}

// ──────────────────── DSML 标记常量 ────────────────────

// dsmlBar 是 DeepSeek DSML 标记使用的全角竖线。DSML 的解析已上移到
// llm.ParseContentToolCalls，这里只保留常量供测试与提示词拼接使用。
const dsmlBar = "\uFF5C"

var bookAgentDSMLTag = dsmlBar + dsmlBar + "DSML" + dsmlBar + dsmlBar

// parseMessageToolCalls 重新读取 runAgent 产生的 assistant 消息上
// 存储的工具调用。
func parseMessageToolCalls(msg llm.Message) []bookToolCall {
	calls := make([]bookToolCall, 0, len(msg.ToolCalls))
	for _, tc := range msg.ToolCalls {
		args := map[string]any{}
		if tc.Function.Arguments != "" {
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
		}
		calls = append(calls, bookToolCall{Name: tc.Function.Name, Args: args, ID: tc.ID})
	}
	return calls
}

func dsmlCallID(prefix string) string {
	return fmt.Sprintf("%s_%d_%s", prefix, time.Now().UnixMilli(), randomSuffix())
}

func randomSuffix() string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 6)
	for i := range b {
		b[i] = letters[randInt(len(letters))]
	}
	return string(b)
}
