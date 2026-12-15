package bookagent

// 工具基础设施：工具声明按节点自己声明的清单下发，执行时校验该节点权限、
// panic 恢复、把结果回填到发起工具的节点（SSE + 对话记录），并处理 route。
import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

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

// toolDeclarations 按节点声明的工具名生成原生工具声明。
func (r *bookAgentRun) toolDeclarations(agent string, names []string) []llm.Tool {
	if r.noNativeTools {
		return nil
	}
	reg := newBookToolRegistry(nil)
	out := make([]llm.Tool, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] || !r.toolAllowed(agent, name) {
			continue
		}
		seen[name] = true
		if tool, ok := reg.Get(name); ok {
			out = append(out, llm.FuncTool(tool.Name(), tool.Description(), tool.InputSchema()))
		}
	}
	return out
}

// toolAllowed 报告指定节点是否声明了该工具（权限由节点自己声明）。
func (r *bookAgentRun) toolAllowed(agent, name string) bool {
	if r.agentTools == nil {
		return false
	}
	return r.agentTools[agent][name]
}

// executeTool 执行一次工具调用，并把结果回填到发起工具的节点。
func (r *bookAgentRun) executeTool(ctx context.Context, agent, name string, args map[string]any) (string, error) {
	// 代码层白名单：未授权调用返回拒绝结果给模型（而非静默丢弃）。
	if !r.toolAllowed(agent, name) {
		log.Printf("BookAgent 工具 %s 未授权给 %s，已拒绝", name, agent)
		return fmt.Sprintf("工具 %s 未授权给 %s，请改用允许的工具或直接调用 route。", name, agent), nil
	}
	if name == "get_book_info" {
		if bid, _ := args["bookId"].(string); bid == "" && r.bookID != "" {
			args["bookId"] = r.bookID
		}
	}

	result, err := r.invokeToolSafely(ctx, name, args)
	if err != nil {
		result = "工具执行错误: " + err.Error()
	}
	result = clipText(result, prompts.MaxToolResultChars)

	reg := r.toolsReg
	preview := result
	title := ""
	if reg != nil {
		preview = reg.Preview(name, result)
		title = reg.PreviewTitle(name, result)
	}
	resultText := preview
	if title != "" {
		resultText = ""
	}
	r.recordAgentAction(name, preview)
	r.sse.Write("tool", jsonPayload(toolResultEvent{
		Agent:  agent,
		Name:   name,
		Type:   r.toolType(name),
		Title:  title,
		Result: resultText,
	}))
	r.conversation = append(r.conversation, convMessage{
		Agent: agent,
		Role:  "tool",
		// 对话记录保存前端预览，模型上下文仍使用完整结果。
		Content:   fmt.Sprintf("[%s] %s", name, preview),
		Type:      r.toolType(name),
		Timestamp: time.Now().UnixMilli(),
	})
	r.saveMessages()
	return result, nil
}

// invokeToolSafely 执行工具并把 panic 转为错误，防止单个工具导致整个写书
// 流程崩溃。
func (r *bookAgentRun) invokeToolSafely(ctx context.Context, name string, args map[string]any) (result string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			result, err = "", fmt.Errorf("工具 %s panic: %v", name, rec)
		}
	}()
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(r)
	}
	return reg.Execute(ctx, name, args)
}

func (r *bookAgentRun) toolRoute(args routeArgs) (string, error) {
	target := strings.TrimSpace(args.Target)
	switch target {
	case "planner", "architect", "writer", "guard", "end":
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
