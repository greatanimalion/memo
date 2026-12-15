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
)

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
