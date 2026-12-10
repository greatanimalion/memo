package llm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 正文内嵌工具调用的统一解析。
//
// 绝大多数 OpenAI 兼容端点通过 delta.tool_calls 返回调用，但部分模型或接入
// 网关会把调用写进正文：DeepSeek 的 DSML 标记、<tool_call> 包裹的 JSON、
// 或整段就是调用 JSON。这里在 llm 层统一识别并把标记从正文中移除，避免各
// Agent（聊天、写书）各自实现一套、也避免标记污染前端展示与后续上下文。

const (
	contentDSMLBar = "\uFF5C"
	contentDSMLTag = contentDSMLBar + contentDSMLBar + "DSML" + contentDSMLBar + contentDSMLBar
)

var (
	contentDSMLInvokeRe = regexp.MustCompile(`(?s)<` + contentDSMLTag + `invoke\s+name="([^"]+)">(.*?)</` + contentDSMLTag + `invoke>`)
	contentDSMLParamRe  = regexp.MustCompile(`<` + contentDSMLTag + `parameter\s+name="([^"]+)"(\s+string="true")?>(.*?)</` + contentDSMLTag + `parameter>`)
	contentToolCallRe   = regexp.MustCompile(`(?s)<tool_call>\s*(.*?)\s*</tool_call>`)
	contentFenceRe      = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)```")
)

// ParseContentToolCalls 从正文中提取工具调用，并返回移除标记后的正文。
// 未识别到任何调用时返回 nil 与原正文。
func ParseContentToolCalls(content string) ([]ToolCall, string) {
	if strings.TrimSpace(content) == "" {
		return nil, content
	}

	calls := make([]ToolCall, 0, 1)
	cleaned := content

	// 1. DeepSeek DSML：<｜｜DSML｜｜invoke name="x">...parameter...</...invoke>
	for _, match := range contentDSMLInvokeRe.FindAllStringSubmatch(cleaned, -1) {
		calls = append(calls, newContentToolCall(match[1], parseContentDSMLParams(match[2])))
	}
	cleaned = contentDSMLInvokeRe.ReplaceAllString(cleaned, "")

	// 2. <tool_call>{...}</tool_call>
	for _, match := range contentToolCallRe.FindAllStringSubmatch(cleaned, -1) {
		calls = append(calls, decodeContentToolCalls(match[1])...)
	}
	cleaned = contentToolCallRe.ReplaceAllString(cleaned, "")

	// 3. 整段正文或代码块本身就是调用 JSON。
	if len(calls) == 0 {
		trimmed := strings.TrimSpace(cleaned)
		if decoded := decodeContentToolCalls(trimmed); len(decoded) > 0 {
			calls = append(calls, decoded...)
			cleaned = ""
		} else if loc := contentFenceRe.FindStringSubmatchIndex(trimmed); loc != nil {
			body := trimmed[loc[2]:loc[3]]
			if decoded := decodeContentToolCalls(body); len(decoded) > 0 {
				calls = append(calls, decoded...)
				cleaned = strings.TrimSpace(trimmed[:loc[0]] + trimmed[loc[1]:])
			}
		}
	}

	if len(calls) == 0 {
		return nil, content
	}
	for i := range calls {
		if calls[i].ID == "" {
			calls[i].ID = fmt.Sprintf("content_%d", i+1)
		}
		if calls[i].Type == "" {
			calls[i].Type = "function"
		}
	}
	return calls, strings.TrimSpace(cleaned)
}

// contentToolCallJSON 兼容单次调用与 {"tool_calls":[...]} 两种形态。
type contentToolCallJSON struct {
	Name       string          `json:"name"`
	Arguments  json.RawMessage `json:"arguments"`
	Parameters json.RawMessage `json:"parameters"`
	Function   *struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
	ToolCalls []contentToolCallJSON `json:"tool_calls"`
}

// decodeContentToolCalls 解析一段 JSON 文本，返回其中的调用（可能为空）。
func decodeContentToolCalls(raw string) []ToolCall {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	if raw == "" || raw[0] != '{' {
		return nil
	}

	var payload contentToolCallJSON
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil
	}
	if len(payload.ToolCalls) > 0 {
		out := make([]ToolCall, 0, len(payload.ToolCalls))
		for _, item := range payload.ToolCalls {
			if call, ok := item.toToolCall(); ok {
				out = append(out, call)
			}
		}
		return out
	}
	if call, ok := payload.toToolCall(); ok {
		return []ToolCall{call}
	}
	return nil
}

// toToolCall 把 JSON 形态的调用转换为统一的 ToolCall。
func (c contentToolCallJSON) toToolCall() (ToolCall, bool) {
	name := strings.TrimSpace(c.Name)
	args := c.Arguments
	if c.Function != nil {
		if c.Function.Name != "" {
			name = strings.TrimSpace(c.Function.Name)
		}
		if len(c.Function.Arguments) > 0 {
			args = c.Function.Arguments
		}
	}
	if name == "" {
		return ToolCall{}, false
	}
	if len(args) == 0 {
		args = c.Parameters
	}
	return ToolCall{
		Type:     "function",
		Function: ToolCallFunction{Name: name, Arguments: normalizeArgumentsJSON(args)},
	}, true
}

// normalizeArgumentsJSON 把 arguments 统一成 JSON 字符串：
// 已经是字符串的原样返回，是对象/数组的重新序列化，缺失时返回 "{}"。
func normalizeArgumentsJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		if strings.TrimSpace(asString) == "" {
			return "{}"
		}
		return asString
	}
	var asMap map[string]any
	if err := json.Unmarshal(raw, &asMap); err == nil {
		encoded, err := json.Marshal(asMap)
		if err == nil {
			return string(encoded)
		}
	}
	return "{}"
}

// parseContentDSMLParams 解析 DSML parameter 块；未标记 string="true" 的参数
// 按数字/布尔推断类型，其余保持字符串。
func parseContentDSMLParams(body string) map[string]any {
	args := map[string]any{}
	for _, match := range contentDSMLParamRe.FindAllStringSubmatch(body, -1) {
		name := match[1]
		if name == "" {
			continue
		}
		if match[2] != "" {
			args[name] = match[3]
			continue
		}
		args[name] = inferContentScalar(match[3])
	}
	return args
}

// inferContentScalar 把 DSML 参数文本还原为数字/布尔/字符串。
func inferContentScalar(value string) any {
	if n, err := strconv.Atoi(value); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(value, 64); err == nil {
		return f
	}
	if value == "true" {
		return true
	}
	if value == "false" {
		return false
	}
	return value
}

// newContentToolCall 用参数 map 构造 ToolCall。
func newContentToolCall(name string, args map[string]any) ToolCall {
	encoded, err := json.Marshal(args)
	if err != nil {
		encoded = []byte("{}")
	}
	return ToolCall{
		Type:     "function",
		Function: ToolCallFunction{Name: strings.TrimSpace(name), Arguments: string(encoded)},
	}
}
