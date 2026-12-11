package bookagent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/llm"
)

// runAgent 以隔离上下文执行单个 Agent 节点：节点获得全新的消息列表
// （system 提示词 + 历史摘要 + 黑板 + 本节点输入），而非共享完整对话记录
// （Trae 风格隔离）。
func (r *bookAgentRun) runAgent(ctx context.Context, node string) (*llm.Message, error) {
	r.activeAgentKey = node
	// 执行前检查记忆占用，接近窗口上限时先压缩旧条目。
	r.compactMemoryForWindow()
	msgs := r.buildAgentMessages(node)
	// 工具回放只使用一次，避免污染下一次节点上下文。
	r.pendingToolMsg = nil
	r.pendingToolResults = nil

	r.sse.Write("agent", jsonPayload(agentEvent{Name: node}))

	r.outputTruncated = false
	// 真正把该角色可用的工具声明发送给模型，启用原生 function calling；
	// 若服务端不支持，下面的 collectToolCalls 仍会解析 DSML / 纯文本回退。
	emitDelta := func(fragment string) {
		if fragment == "" || ctx.Err() != nil {
			return
		}
		r.sse.Write("message", fragment)
	}
	// 推理模型的思考增量单独推送，前端展示为思考过程，不混入正文流。
	emitReasoning := func(fragment string) {
		if fragment == "" || ctx.Err() != nil {
			return
		}
		r.sse.Write("reasoning", fragment)
	}

	var toolList []llm.Tool
	if !r.noNativeTools {
		toolList = bookAgentToolsForRole(node)
	}
	msg, err := r.streamNode(ctx, msgs, toolList, emitDelta, emitReasoning)
	if err != nil && len(toolList) > 0 && llm.IsToolsUnsupported(err) {
		// 兼容不支持 function calling 的模型：去掉 tools 重试一次，并记住
		// 该模式，避免后续每个节点都先失败一次。
		r.noNativeTools = true
		msg, err = r.streamNode(ctx, msgs, nil, emitDelta, emitReasoning)
	}
	if err != nil && llm.IsContextLengthExceeded(err) {
		// 上下文超限：强制压缩本节点输入（优先保留尾部任务/工具结果）后重试。
		msgs = trimMessages(msgs, maxAgentInputTokens/3)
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

	// 所有工具调用都进入 out.ToolCalls，由 executeSingleTool 做白名单校验
	// 并返回拒绝结果，这样模型能收到反馈并自行纠正（而不是被静默丢弃）。
	out := &llm.Message{Role: "assistant", Content: fullContent, FinishReason: msg.FinishReason}
	for _, c := range calls {
		r.sse.Write("tool_call", jsonPayload(bookAgentToolCallEvent{Agent: node, Name: c.Name, Type: r.toolType(c.Name)}))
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
			Agent:     node,
			Role:      "assistant",
			Content:   fullContent,
			Timestamp: time.Now().UnixMilli(),
		})
		r.saveMessages()
	}
	return out, nil
}

// streamNode 通过 llm.StreamingLLM 统一接口执行一次节点调用：文本增量交给
// onDelta 实时输出，终止块返回完整消息。原实现直接调用 Client.Stream，
// 这里改为与 phero 一致的 ExecuteStream + CallOption 形式。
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
// DSML / <tool_call> 等正文内嵌调用已由 llm 层统一解析进 msg.ToolCalls。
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
// 部分模型会在一次回复里重复输出同一个工具调用（或文本解析匹配到多处），
// 若不去重，前端会看到同一个工具被“同时调用两次”，后端也会重复执行。
func dedupeBookToolCalls(calls []bookToolCall) []bookToolCall {
	if len(calls) <= 1 {
		return calls
	}
	seen := make(map[string]bool, len(calls))
	routeSeen := false
	// 同一轮里已经写入章节时，读回刚写的内容没有意义，丢弃无参 get_chapter
	//（默认读最后一章，即刚写入的那一章），避免 update_chapter → get_chapter 空转。
	wroteChapter := false
	for _, call := range calls {
		if call.Name == "save_chapter" || call.Name == "update_chapter" {
			wroteChapter = true
			break
		}
	}
	out := calls[:0]
	for _, call := range calls {
		// 一轮只允许一个 route：多个目标会互相覆盖，导致前一次跳转失效。
		if call.Name == "route" {
			if routeSeen {
				continue
			}
			routeSeen = true
		}
		if wroteChapter && call.Name == "get_chapter" {
			if id, _ := call.Args["chapterId"].(string); strings.TrimSpace(id) == "" {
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

// hasValidBookToolCalls 报告模型是否请求了工具。注意：不带参数的工具
// （如 get_book_info、get_chapter）同样是有效调用，不能因参数为空而忽略。
func hasValidBookToolCalls(msg *llm.Message) bool {
	return len(msg.ToolCalls) > 0
}

// hasToolCall 报告 msg 是否包含当前 Agent 有权调用的指定工具。
func (r *bookAgentRun) hasToolCall(msg *llm.Message, names ...string) bool {
	for _, tc := range msg.ToolCalls {
		if !node.ToolAllowed(r.currentAgent, tc.Function.Name) {
			continue
		}
		if slices.Contains(names, tc.Function.Name) {
			return true
		}
	}
	return false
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
