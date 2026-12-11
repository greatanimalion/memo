package bookagent

//按角色生成工具声明；执行工具时按白名单校验、panic 恢复，独占写工具串行、查询工具并发；实现 get_book_info/get_chapter/save_chapter/update_chapter/get_characters/update_character/route。
import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/bookagent/prompts"
	"memo/internal/ai/llm"
)

// toolType 返回工具类型（find/write/control 等），供 SSE 事件与历史记录使用。
func (r *bookAgentRun) toolType(name string) string {
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(nil)
	}
	return reg.Type(name)
}

// ──────────────────── 原生工具声明 ────────────────────

// bookAgentToolsForRole 返回该角色可用的 OpenAI function 工具声明。
// 工具声明与 schema 统一由 booktools.go 的 newBookToolRegistry 提供，
// 仅保留该角色在 node.Spec.Tools 中声明的工具。
func bookAgentToolsForRole(role string) []llm.Tool {
	all := newBookToolRegistry(nil).Declarations()
	out := make([]llm.Tool, 0, len(all))
	for _, tool := range all {
		if node.ToolAllowed(role, tool.Function.Name) {
			out = append(out, tool)
		}
	}
	return out
}

// ──────────────────── 工具执行 ────────────────────

func (r *bookAgentRun) executeTools() []toolResult {
	if r.pendingToolMsg == nil {
		return nil
	}
	calls := parseMessageToolCalls(*r.pendingToolMsg)
	if len(calls) == 0 {
		r.pendingToolMsg = nil
		return nil
	}

	// 写章节的工具必须串行执行：它们共享 r.chapterID / lastDraft 状态。
	// 串行标记由 tools 注册表上的 Exclusive 声明统一维护。
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(r)
	}
	hasSerial := false
	for _, c := range calls {
		if tool, ok := reg.Get(c.Name); ok && tool.Exclusive() {
			hasSerial = true
			break
		}
	}

	if hasSerial || len(calls) <= 1 {
		results := make([]toolResult, 0, len(calls))
		for _, c := range calls {
			results = append(results, r.executeSingleTool(c))
		}
		return results
	}

	results := make([]toolResult, len(calls))
	var wg sync.WaitGroup
	for i, c := range calls {
		wg.Add(1)
		go func(i int, c bookToolCall) {
			defer wg.Done()
			results[i] = r.executeSingleTool(c)
		}(i, c)
	}
	wg.Wait()
	return results
}

func (r *bookAgentRun) executeSingleTool(tc bookToolCall) toolResult {
	// 代码层白名单：未授权调用返回拒绝结果给模型（而非静默丢弃）。
	if !node.ToolAllowed(r.currentAgent, tc.Name) {
		log.Printf("BookAgent 工具 %s 未授权给 %s，已拒绝", tc.Name, r.currentAgent)
		return toolResult{
			ID:   tc.ID,
			Name: tc.Name,
			Content: fmt.Sprintf("工具 %s 未授权给 %s，请改用允许的工具或直接调用 route。",
				tc.Name, r.currentAgent),
		}
	}
	if tc.Name == "get_book_info" {
		if bid, _ := tc.Args["bookId"].(string); bid == "" && r.bookID != "" {
			if tc.Args == nil {
				tc.Args = map[string]any{}
			}
			tc.Args["bookId"] = r.bookID
		}
	}

	result, err := r.invokeToolSafely(tc.Name, tc.Args)
	if err != nil {
		result = "工具执行错误: " + err.Error()
	}
	return toolResult{ID: tc.ID, Name: tc.Name, Content: clipText(result, prompts.MaxToolResultChars)}
}

// invokeToolSafely 执行工具并把 panic 转为错误，防止单个工具导致整个写书
// 流程崩溃。
func (r *bookAgentRun) invokeToolSafely(name string, args map[string]any) (result string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			result, err = "", fmt.Errorf("工具 %s panic: %v", name, rec)
		}
	}()
	return r.invokeTool(name, args)
}

func (r *bookAgentRun) invokeTool(name string, args map[string]any) (string, error) {
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(r)
	}
	return reg.Execute(context.Background(), name, args)
}

func (r *bookAgentRun) toolRoute(args routeArgs) (string, error) {
	target := strings.TrimSpace(args.Target)
	switch target {
	case "orchestrator", "planner", "architect", "writer", "guard", "end":
	default:
		return "", fmt.Errorf("未知的 route 目标 %q", target)
	}
	r.pendingMu.Lock()
	if r.pendingRoute != "" {
		current := r.pendingRoute
		r.pendingMu.Unlock()
		return fmt.Sprintf("本轮已有路由目标 %s，已忽略本次重复调度；请等待流程跳转。", current), nil
	}
	r.pendingRoute = target
	r.pendingMu.Unlock()
	if target == "end" {
		return "流程已结束，所有工作已完成。", nil
	}
	return fmt.Sprintf("已切换到 %s，请继续执行。", target), nil
}
