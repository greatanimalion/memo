package llm

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestAPIErrorClassification(t *testing.T) {
	ctxErr := &APIError{StatusCode: http.StatusBadRequest, Body: `{"error":{"message":"maximum context length is 8192 tokens"}}`}
	if !IsContextLengthExceeded(ctxErr) {
		t.Fatal("context length error not detected")
	}

	toolErr := &APIError{StatusCode: http.StatusBadRequest, Body: `{"error":{"message":"model does not support tools"}}`}
	if !IsToolsUnsupported(toolErr) {
		t.Fatal("unsupported tools error not detected")
	}

	authErr := &APIError{StatusCode: http.StatusUnauthorized, Body: `{"error":{"message":"invalid api key"}}`}
	if IsToolsUnsupported(authErr) || IsContextLengthExceeded(authErr) {
		t.Fatal("auth errors must not be classified as retryable tool/context errors")
	}

	if got := (&APIError{StatusCode: 400, Body: "bad"}).Error(); got != "llm http 400: bad" {
		t.Fatalf("error string = %q", got)
	}
}

func TestReadStreamFallbackToBufferedJSON(t *testing.T) {
	body := `{"choices":[{"message":{"role":"assistant","content":"你好"},"finish_reason":"stop"}],"error":null}`
	var deltas []string
	msg, err := readStream(context.Background(), strings.NewReader(body), func(s string) { deltas = append(deltas, s) }, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Content != "你好" || msg.FinishReason != FinishStop {
		t.Fatalf("msg = %+v", msg)
	}
	if len(deltas) != 1 || deltas[0] != "你好" {
		t.Fatalf("deltas = %v", deltas)
	}
}

// TestReadStreamToolCallIndexFallback 校验服务端不返回 index 时，多个工具调用
// 不会全部落到下标 0 而互相覆盖。
func TestReadStreamToolCallIndexFallback(t *testing.T) {
	body := strings.Join([]string{
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_a","type":"function","function":{"name":"save_chapter","arguments":"{\"bookId\":\"b1\","}}]}}]}`,
		"",
		`data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"\"title\":\"第一章\"}"}}]}}]}`,
		"",
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_b","type":"function","function":{"name":"route","arguments":"{\"target\":\"writer\"}"}}]}}]}`,
		"",
		"data: [DONE]",
		"",
	}, "\n")

	msg, err := readStream(context.Background(), strings.NewReader(body), nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 2 {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if msg.ToolCalls[0].Function.Name != "save_chapter" || msg.ToolCalls[0].Function.Arguments != `{"bookId":"b1","title":"第一章"}` {
		t.Fatalf("first call = %+v", msg.ToolCalls[0])
	}
	if msg.ToolCalls[1].Function.Name != "route" || msg.ToolCalls[1].Function.Arguments != `{"target":"writer"}` {
		t.Fatalf("second call = %+v", msg.ToolCalls[1])
	}
}

// TestReadStreamContentToolCalls 校验正文内嵌调用在开启时被提取并清除标记。
func TestReadStreamContentToolCalls(t *testing.T) {
	content := "先保存章节\n<" + contentDSMLTag + `invoke name="save_chapter"><` + contentDSMLTag + `parameter name="bookId">b1</` + contentDSMLTag + `parameter><` + contentDSMLTag + `parameter name="order">2</` + contentDSMLTag + `parameter></` + contentDSMLTag + `invoke>`
	payload := `{"choices":[{"message":{"role":"assistant","content":` + strconv.Quote(content) + `},"finish_reason":"stop"}]}`
	msg, err := readStream(context.Background(), strings.NewReader(payload), nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "save_chapter" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if !strings.Contains(msg.ToolCalls[0].Function.Arguments, `"order":2`) {
		t.Fatalf("arguments not typed: %s", msg.ToolCalls[0].Function.Arguments)
	}
	if strings.Contains(msg.Content, "DSML") {
		t.Fatalf("content still contains markers: %q", msg.Content)
	}
	if msg.FinishReason != FinishToolCalls {
		t.Fatalf("finish = %q", msg.FinishReason)
	}
}

func TestProviderMessageError(t *testing.T) {
	err := providerMessageError("prompt is too long for the context window")
	if !IsContextLengthExceeded(err) {
		t.Fatal("message-level context error not detected")
	}
	plain := providerMessageError("boom")
	if IsContextLengthExceeded(plain) || plain.Error() != "boom" {
		t.Fatal("plain error misclassified")
	}
}
