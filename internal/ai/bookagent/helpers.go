package bookagent

//子包版通用工具：token/裁剪/截断、UTF-16 长度、无 HTML 转义 JSON、随机数，以及不支持原生 function calling 时的纯文本工具调用解析。
import (
	"bytes"
	crand "crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf16"

	"memo/internal/ai/llm"
)

const (
	// charsPerToken 与 phero 的粗略估算一致：约 4 个字符 = 1 token。
	charsPerToken = 4
	// messageOverheadTokens 是每条消息的固定开销。
	messageOverheadTokens = 4
	// maxAgentInputTokens 是 Agent 单次请求的粗略 token 预算。超出时优先
	// 丢弃最旧的对话，只保留系统提示与最近消息。
	maxAgentInputTokens = 24_000
	// maxToolResultChars 限制回填给模型的单个工具结果大小。
	maxToolResultChars = 8_000
)

// estimateMessageTokens 粗略估算一条消息的 token 数。
func estimateMessageTokens(m llm.Message) int {
	chars := len(m.Content)
	for _, tc := range m.ToolCalls {
		chars += len(tc.Function.Name) + len(tc.Function.Arguments)
	}
	return chars/charsPerToken + messageOverheadTokens
}

// estimateMessagesTokens 粗略估算整组消息的 token 数。
func estimateMessagesTokens(messages []llm.Message) int {
	total := 0
	for _, m := range messages {
		total += estimateMessageTokens(m)
	}
	return total
}

// trimMessages 在超出 token 预算时丢弃最旧的历史消息。它始终保留首条
// system 消息，并且不会让截断后的序列以 role=tool 开头（否则会破坏
// OpenAI 协议中 tool 消息必须紧跟 tool_calls 的要求）。
func trimMessages(messages []llm.Message, maxTokens int) []llm.Message {
	if maxTokens <= 0 || len(messages) == 0 || estimateMessagesTokens(messages) <= maxTokens {
		return messages
	}

	system := messages[0]
	rest := messages[1:]

	used := estimateMessageTokens(system)
	start := len(rest)
	for i := len(rest) - 1; i >= 0; i-- {
		tokens := estimateMessageTokens(rest[i])
		if used+tokens > maxTokens && start < len(rest) {
			break
		}
		used += tokens
		start = i
	}
	for start < len(rest) && rest[start].Role == "tool" {
		start++
	}

	out := make([]llm.Message, 0, 1+len(rest)-start)
	out = append(out, system)
	out = append(out, rest[start:]...)
	return out
}

// clipText 把过长文本压缩为“开头 + 结尾”，保留足够上下文又不无限膨胀。
func clipText(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	half := limit / 2
	cut := len(runes) - 2*half
	return string(runes[:half]) + fmt.Sprintf("\n[... %d 字符已截断 ...]\n", cut) + string(runes[len(runes)-half:])
}

// tailText 返回文本末尾最多 limit 个字符。
func tailText(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	return s[len(s)-limit:]
}

// isBlank 报告字符串是否只有空白。
func isBlank(s string) bool {
	return strings.TrimSpace(s) == ""
}

// ──────────────────── JS 兼容字符串辅助函数 ────────────────────

// jsLen 对应 JavaScript 的 String#length（UTF-16 码元）。
func jsLen(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// marshalNoHTML 序列化 JSON 时不对 <、> 和 & 转义（此前的
// 服务端逐字存储对话消息）。
func marshalNoHTML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func randInt(n int) int {
	if n <= 0 {
		return 0
	}
	v, err := crand.Int(crand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// ──────────────────── 纯文本回退解析（对应 dsml.ts） ────────────────────

var (
	bookAgentJSONCallRe   = regexp.MustCompile(`(?i)([A-Za-z0-9_]+)\s*\(\s*(\{[^}]+\})\s*\)`)
	bookAgentSimpleCallRe = regexp.MustCompile(`(?i)(?:\x{8C03}\x{7528}|call|invoke)\s+[\x60"']?([A-Za-z0-9_]+)[\x60"']?\s*(?:\x{5DE5}\x{5177}|tool)?`)
	bookAgentBookIDRe     = regexp.MustCompile(`(?i)\x{4E66}\x{7C4D}ID[\x{FF1A}:]\s*[\x60"']?([a-f0-9-]+)`)
	bookAgentTargetRe     = regexp.MustCompile(`(?i)(?:\x{76EE}\x{6807}|target)[\x{FF1A}:]\s*[\x60"']?([A-Za-z0-9_]+)`)
)

// parseTextToolCalls 处理以纯文本形式输出工具调用的模型。
func parseTextToolCalls(content string) []bookToolCall {
	calls := []bookToolCall{}

	for _, match := range bookAgentJSONCallRe.FindAllStringSubmatch(content, -1) {
		name := match[1]
		args := map[string]any{}
		if err := json.Unmarshal([]byte(match[2]), &args); err != nil {
			continue
		}
		calls = append(calls, bookToolCall{Name: name, Args: args, ID: dsmlCallID("text")})
	}

	if len(calls) == 0 {
		for _, match := range bookAgentSimpleCallRe.FindAllStringSubmatch(content, -1) {
			name := strings.ToLower(match[1])
			args := inferToolArgs(name, content)
			if args != nil {
				calls = append(calls, bookToolCall{Name: name, Args: args, ID: dsmlCallID("text")})
			}
		}
	}

	return calls
}

// inferToolArgs 对应 inferToolArgs()：nil 表示“无法推断，跳过”。
func inferToolArgs(toolName, content string) map[string]any {
	switch toolName {
	case "get_book_info":
		if m := bookAgentBookIDRe.FindStringSubmatch(content); m != nil {
			return map[string]any{"bookId": m[1]}
		}
		return map[string]any{}
	case "route":
		if m := bookAgentTargetRe.FindStringSubmatch(content); m != nil {
			return map[string]any{"target": m[1]}
		}
		return nil
	case "get_chapter":
		return map[string]any{}
	default:
		return nil
	}
}
