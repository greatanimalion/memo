package bookagent

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/llm"
)

// chat 执行一次模型调用：节点把完整上下文与自己的工具清单传进来，
// 这里只负责流式输出、兼容性回退与工具调用归一化，不组装任何节点上下文。
func (r *bookAgentRun) chat(ctx context.Context, agent string, msgs []llm.Message, toolNames []string) (*llm.Message, error) {
	r.currentAgent = agent
	// 执行前检查记忆占用，接近窗口上限时先压缩旧条目。
	r.compactMemoryForWindow()

	toolList := r.toolDeclarations(agent, toolNames)
	r.sse.Write("agent", jsonPayload(agentEvent{Name: agent}))

	r.outputTruncated = false
	emitDelta := func(fragment string) {
		if fragment == "" || ctx.Err() != nil {
			return
		}
		r.sse.Write("message", fragment)
	}
	emitReasoning := func(fragment string) {
		if fragment == "" || ctx.Err() != nil {
			return
		}
		r.sse.Write("reasoning", fragment)
	}

	msg, err := r.streamNode(ctx, msgs, toolList, emitDelta, emitReasoning)
	if err != nil && len(toolList) > 0 && llm.IsToolsUnsupported(err) {
		// 兼容不支持 function calling 的模型：去掉 tools 重试一次，并记住
		// 该模式，避免后续每个节点都先失败一次。
		r.noNativeTools = true
		msg, err = r.streamNode(ctx, msgs, nil, emitDelta, emitReasoning)
	}
	if err != nil && llm.IsContextLengthExceeded(err) {
		// 上下文超限：强制压缩本节点输入后重试。
		msgs = node.TrimMessages(msgs, node.MaxInputTokens/3)
		msg, err = r.streamNode(ctx, msgs, toolList, emitDelta, emitReasoning)
	}
	if err != nil {
		return nil, err
	}
	r.outputTruncated = msg.FinishReason == llm.FinishLength

	fullContent := msg.Content
	calls := []bookToolCall{}
	if !r.outputTruncated {
		calls = r.collectToolCalls(msg, fullContent)
	}

	out := &llm.Message{Role: "assistant", Content: fullContent, FinishReason: msg.FinishReason}
	for _, c := range calls {
		r.sse.Write("tool_call", jsonPayload(bookAgentToolCallEvent{Agent: agent, Name: c.Name, Type: r.toolType(c.Name)}))
		argsJSON, _ := json.Marshal(c.Args)
		out.ToolCalls = append(out.ToolCalls, llm.ToolCall{
			ID:   c.ID,
			Type: "function",
			Function: llm.ToolCallFunction{
				Name:      c.Name,
				Arguments: string(argsJSON),
			},
		})
	}

	if fullContent != "" {
		r.conversation = append(r.conversation, convMessage{
			Agent:     agent,
			Role:      "assistant",
			Content:   fullContent,
			Timestamp: time.Now().UnixMilli(),
		})
		r.saveMessages()
	}
	r.stepCount++
	return out, nil
}

// streamNode 执行一次流式调用：文本增量实时输出，终止块返回完整消息。
func (r *bookAgentRun) streamNode(ctx context.Context, msgs []llm.Message, toolList []llm.Tool, onDelta func(string), onReasoning func(string)) (*llm.Message, error) {
	var result *llm.Message
	for chunk, err := range r.client.ExecuteStream(ctx, msgs, llm.WithTools(toolList...)) {
		if err != nil {
			return nil, err
		}
		if chunk.ReasoningDelta != "" && onReasoning != nil {
			onReasoning(chunk.ReasoningDelta)
		}
		if chunk.TextDelta != "" {
			onDelta(chunk.TextDelta)
		}
		if chunk.Done {
			result = chunk.Message
		}
	}
	if result == nil {
		return nil, fmt.Errorf("llm stream ended without a final message")
	}
	return result, nil
}

// collectToolCalls 合并模型返回的标准工具调用与最后手段的纯文本启发式解析。
func (r *bookAgentRun) collectToolCalls(msg *llm.Message, fullContent string) []bookToolCall {
	calls := make([]bookToolCall, 0, len(msg.ToolCalls)+1)
	for _, tc := range msg.ToolCalls {
		args := map[string]any{}
		if tc.Function.Arguments != "" {
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
		}
		calls = append(calls, bookToolCall{Name: tc.Function.Name, Args: args, ID: tc.ID})
	}
	if len(calls) == 0 {
		calls = append(calls, parseTextToolCalls(fullContent)...)
	}
	return dedupeBookToolCalls(calls)
}

// dedupeBookToolCalls 去掉同一轮里名称与参数完全相同的重复调用。
func dedupeBookToolCalls(calls []bookToolCall) []bookToolCall {
	if len(calls) <= 1 {
		return calls
	}
	seen := make(map[string]bool, len(calls))
	routeSeen := false
	wroteChapter := false
	for _, call := range calls {
		if call.Name == "save_chapter" || call.Name == "update_chapter" {
			wroteChapter = true
			break
		}
	}
	out := calls[:0]
	for _, call := range calls {
		if call.Name == "route" {
			if routeSeen {
				continue
			}
			routeSeen = true
		}
		if wroteChapter && call.Name == "get_chapter" {
			if id, _ := call.Args["chapterId"].(string); id == "" {
				continue
			}
		}
		raw, _ := json.Marshal(call.Args)
		key := call.Name + "|" + string(raw)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, call)
	}
	return out
}

// hasValidBookToolCalls 报告模型是否请求了工具。
func hasValidBookToolCalls(msg *llm.Message) bool {
	return msg != nil && len(msg.ToolCalls) > 0
}

// ──────────────────── DSML 标记常量 ────────────────────

// dsmlBar 是 DeepSeek DSML 标记使用的全角竖线。
const dsmlBar = "\uFF5C"

var bookAgentDSMLTag = dsmlBar + dsmlBar + "DSML" + dsmlBar + dsmlBar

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
