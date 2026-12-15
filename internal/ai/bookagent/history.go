package bookagent

import (
	"context"
	"encoding/json"
	"strings"

	"memo/internal/ai/bookagent/store"
	"memo/internal/ai/llm"
)

// 节点私有历史：每个 Agent 的对话（含工具调用与结果）单独写入数据库，
// 组装上下文时只读取本节点的记录，实现节点之间的上下文隔离。

// agentHistoryLoadLimit 限制单次加载的历史条数。
const agentHistoryLoadLimit = 60

// loadAgentHistory 读取指定节点最近的私有消息，转换为 LLM 消息。
// 只回放 user / assistant 的文本内容，工具消息留在本次运行的实时上下文里，
// 避免历史里出现“有 tool 无 tool_calls”的非法序列。
func (r *bookAgentRun) loadAgentHistory(_ context.Context, agent string) ([]llm.Message, error) {
	records, err := store.ListBookAgentMessages(r.bookID, agent, agentHistoryLoadLimit)
	if err != nil {
		return nil, err
	}
	out := make([]llm.Message, 0, len(records))
	for _, rec := range records {
		if rec.Role != "user" && rec.Role != "assistant" {
			continue
		}
		content := strings.TrimSpace(rec.Content)
		if content == "" {
			continue
		}
		out = append(out, llm.Message{Role: rec.Role, Content: clipText(content, 2000)})
	}
	return out, nil
}

// appendAgentHistory 把本节点新增的消息写入数据库；只写 node 自己那条链。
func (r *bookAgentRun) appendAgentHistory(_ context.Context, agent string, msgs ...llm.Message) error {
	for _, msg := range msgs {
		rec := &store.BookAgentMessage{
			BookID:     r.bookID,
			Agent:      agent,
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
			Name:       msg.Name,
		}
		if len(msg.ToolCalls) > 0 {
			if raw, err := json.Marshal(msg.ToolCalls); err == nil {
				rec.ToolCalls = raw
			}
		}
		if err := store.AppendBookAgentMessage(rec); err != nil {
			return err
		}
	}
	return nil
}
