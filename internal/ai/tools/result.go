package tools

import (
	"encoding/json"
	"errors"
	"fmt"
)

// 工具结果的统一信封。
//
// 所有工具（无论返回纯文本、结构体还是错误）回填给模型时都使用同一形态：
//
//	{"ok":true,"data":...}
//	{"ok":false,"error":{"code":"...","message":"...","hint":"..."}}
//
// 模型只需学一种读取方式；前端预览仍使用工具原始的纯文本结果（Payload），
// 不受信封包裹影响。错误码属于公开契约，新增码可以，改动已有码需要同步
// 调整提示词与调用方。

// 通用错误码。
const (
	// CodeToolNotFound 表示模型调用了不存在的工具。
	CodeToolNotFound = "TOOL_NOT_FOUND"
	// CodeInvalidArguments 表示参数无法解析或不满足工具要求。
	CodeInvalidArguments = "INVALID_ARGUMENTS"
	// CodeToolError 是未提供更精确分类时的兜底错误码。
	CodeToolError = "TOOL_ERROR"
)

// ToolError 是信封中的结构化错误。实现了 error，便于 handler 直接返回。
type ToolError struct {
	// Code 是稳定的错误分类，供模型与调用方判断是否可重试。
	Code string `json:"code"`
	// Message 是给人看的错误说明。
	Message string `json:"message"`
	// Hint 是可选的修正建议，例如“改用 offset 继续读取”。
	Hint string `json:"hint,omitempty"`
}

// Error 实现 error 接口。
func (e *ToolError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// Meta 是信封中的结果元信息，用于分页与截断提示。
type Meta struct {
	// Truncated 表示结果因长度上限被截断。
	Truncated bool `json:"truncated,omitempty"`
	// Total 是截断前的总长度（按字符计）。
	Total int `json:"total,omitempty"`
	// NextCursor 是继续读取时的游标或偏移量，具体格式由工具约定。
	NextCursor string `json:"nextCursor,omitempty"`
}

// Result 是工具返回给模型的统一结果信封。
type Result struct {
	// OK 表示工具是否成功完成。
	OK bool `json:"ok"`
	// Summary 是给前端或模型的一句话摘要，可省略。
	Summary string `json:"summary,omitempty"`
	// Data 是工具的结构化结果；文本工具直接放字符串。
	Data any `json:"data,omitempty"`
	// Error 仅在 OK 为 false 时出现。
	Error *ToolError `json:"error,omitempty"`
	// Meta 是可选的元信息。
	Meta *Meta `json:"meta,omitempty"`
}

// Success 构造一个成功的信封。
func Success(data any) *Result {
	return &Result{OK: true, Data: data}
}

// SuccessText 构造一个只带摘要的成功信封。
func SuccessText(summary string) *Result {
	return &Result{OK: true, Summary: summary}
}

// Failure 构造一个失败的信封。
func Failure(code, message string) *Result {
	if code == "" {
		code = CodeToolError
	}
	return &Result{OK: false, Error: &ToolError{Code: code, Message: message}}
}

// WithSummary 设置摘要并返回自身，便于链式构造。
func (r *Result) WithSummary(summary string) *Result {
	r.Summary = summary
	return r
}

// WithHint 为失败信封补充修正建议。
func (r *Result) WithHint(hint string) *Result {
	if r.Error == nil {
		r.Error = &ToolError{Code: CodeToolError}
	}
	r.Error.Hint = hint
	return r
}

// WithMeta 设置元信息。
func (r *Result) WithMeta(meta *Meta) *Result {
	r.Meta = meta
	return r
}

// Outcome 是一次工具执行的完整产物：信封、原始文本与前端预览。
type Outcome struct {
	// Result 是回填给模型的统一信封。
	Result *Result
	// Payload 是工具结果的纯文本形式，用于预览与长度裁剪。
	Payload string
	// Preview 是下发给前端展示的文本（可能已由工具精简）。
	Preview string
}

// normalizeResult 把 handler 的返回值与错误统一成信封。
//
// 已经返回 *Result 的工具保持其自定义字段；纯文本/结构体包装进 Data；
// 错误则转换为带错误码的失败信封。
func normalizeResult(value any, runErr error) *Result {
	if runErr != nil {
		var toolErr *ToolError
		if errors.As(runErr, &toolErr) {
			return &Result{OK: false, Error: toolErr}
		}
		return Failure(CodeToolError, runErr.Error())
	}
	switch v := value.(type) {
	case nil:
		return &Result{OK: true}
	case *Result:
		if v == nil {
			return &Result{OK: true}
		}
		return v
	case Result:
		return &v
	case *ToolError:
		return &Result{OK: false, Error: v}
	case error:
		return Failure(CodeToolError, v.Error())
	default:
		return Success(v)
	}
}

// payloadText 返回值的纯文本形式：文本原样返回，结构体序列化为 JSON。
func payloadText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(raw)
	}
}

// previewPayload 返回用于预览与裁剪的纯文本，规则同 payloadText，
// 但对 *Result 使用其 Data/Summary，避免预览看到信封本身。
func previewPayload(value any, runErr error) string {
	if runErr != nil {
		return runErr.Error()
	}
	switch v := value.(type) {
	case *Result:
		if v == nil {
			return ""
		}
		if v.Data != nil {
			return payloadText(v.Data)
		}
		return v.Summary
	case Result:
		return previewPayload(&v, nil)
	default:
		return payloadText(value)
	}
}
