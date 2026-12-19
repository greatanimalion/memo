package bookagent

import (
	"context"
	"log"

	"memo/internal/ai/agent"
	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/bookagent/node/architect"
	"memo/internal/ai/bookagent/node/guard"
	"memo/internal/ai/bookagent/node/planner"
	"memo/internal/ai/bookagent/node/writer"
	"memo/internal/ai/bookagent/prompts"
	"memo/internal/ai/bookagent/store"
	"memo/internal/ai/config"
	"memo/internal/ai/llm"
	"memo/internal/ai/memory"
)

// BookAgentRequest 是 POST /api/book-agent 接受的 JSON 请求体。
type BookAgentRequest struct {
	Prompt    string `json:"prompt"`
	BookID    string `json:"bookId"`
	Model     string `json:"model"`
	BaseURL   string `json:"baseUrl"`
	APIKey    string `json:"apiKey"`
	RequestID string `json:"requestId"`
	// Prompts 是前端编辑过的各 Agent 系统提示词覆盖（key 为节点名：
	// planner/architect/writer/guard），留空的 key 使用内置提示词。
	Prompts map[string]string `json:"prompts,omitempty"`
}

// 由显式 route 工具驱动的多 Agent 写作工作流，并向客户端流式推送 SSE 事件。
func RunBookAgent(parent context.Context, req BookAgentRequest, sse agent.Emitter) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	if req.RequestID != "" {
		memory.RegisterAbort(req.RequestID, cancel)
		defer memory.UnregisterAbort(req.RequestID)
	}

	run := &bookAgentRun{
		client:          llm.NewClient(config.ResolveRequest(req.Model, req.BaseURL), req.APIKey, "", 0.7),
		sse:             sse,
		prompt:          req.Prompt,
		bookID:          req.BookID,
		promptOverrides: req.Prompts,
	}
	run.run(ctx)
}

// PromptNames 返回所有写书节点名（按固定流程顺序），供前端提示词编辑使用。
func PromptNames() []string {
	return []string{planner.Name, architect.Name, writer.Name, guard.Name}
}

// Prompt 返回指定节点的内置提示词；未知节点返回空字符串。
func Prompt(name string) string {
	switch name {
	case planner.Name:
		return planner.Agent.Prompt()
	case architect.Name:
		return architect.Agent.Prompt()
	case writer.Name:
		return writer.Agent.Prompt()
	case guard.Name:
		return guard.Agent.Prompt()
	}
	return ""
}

// initAgents 注册四个完全独立的节点，并建立各自的工具权限表。
func (r *bookAgentRun) initAgents() {
	r.agentSet = map[string]node.Agent{
		planner.Name:   planner.Agent,
		architect.Name: architect.Agent,
		writer.Name:    writer.Agent,
		guard.Name:     guard.Agent,
	}
	r.agentTools = make(map[string]map[string]bool, len(r.agentSet))
	for name, a := range r.agentSet {
		allowed := make(map[string]bool, len(a.Tools()))
		for _, tool := range a.Tools() {
			allowed[tool] = true
		}
		r.agentTools[name] = allowed
	}
}

func (r *bookAgentRun) run(ctx context.Context) {
	// 任务正常结束、出错或被取消时，都把上下文快照写入临时文件（文件名即 bookId）。
	defer func() {
		if err := saveBookContextSnapshot(r.bookID, r.sharedContext, r.agentActions); err != nil {
			log.Printf("BookAgent 保存上下文快照失败: %v", err)
		}
	}()
	r.board = r.loadBoard()
	r.loadUserBackground()
	r.toolsReg = newBookToolRegistry(r)
	r.characterProfiles = map[string]domain.ArchitectCharacter{}
	r.agentActions = map[string][]string{}
	// 恢复该书上次任务留下的公共上下文。
	r.restoreBookContextSnapshot()
	// 作品资料只加载一次，之后在书籍/人物/章节变化时刷新。
	r.refreshCommonContext()
	r.initConversation()
	r.historySummary = r.buildHistoryContext()
	if maxOrder, err := store.GetMaxChapterOrder(r.bookID); err == nil {
		r.chapterOffset = int(maxOrder)
	} else if metas, listErr := store.GetChapterMetaByBookID(r.bookID); listErr == nil {
		// 兜底：序号查询失败时用章节数近似，避免续写又从第 1 章开始覆盖旧章。
		r.chapterOffset = len(metas)
	}
	r.initAgents()

	env := nodeEnv{r}
	// 流程由 Planner 中枢驱动：首轮拆解需求，之后每轮核对进度并选择分支；
	// architect → planner、writer → guard、guard → planner 都是调度层强制的固定边。
	next := planner.Name
	var prev *node.Reply
	status := "done"
	exhausted := true

	for iterations := 0; iterations < prompts.MaxNodeExecutions; iterations++ {
		if ctx.Err() != nil {
			status = "cancelled"
			r.sse.Write("cancel", prompts.CancelText)
			exhausted = false
			break
		}
		// 循环顶部统一检查模型调用上限，节点内的工具回放也无法绕过。
		if r.stepCount >= prompts.MaxStepCount {
			status = "error"
			r.sse.Write("error", "写作流程超过最大模型调用次数，已停止")
			exhausted = false
			break
		}

		// cast 是调度层的确定性节点：按章纲激活本章角色并为功能槽位生成
		// 轻量配角档案。它不调用模型。
		if next == "cast" {
			r.prepareChapterCast(ctx)
			r.refreshCommonContext()
			next = writer.Name
			continue
		}
		// Planner 的编排计划里没有章纲规划步骤时跳过 architect。
		if next == architect.Name && r.skipArchitect() {
			r.sse.Write("message", "\n[调度] 本轮编排无章纲规划步骤，跳过 architect\n")
			next = writer.Name
		}

		if !r.enterNode(next) {
			status = "error"
			r.sse.Write("error", "节点 "+next+" 在本章执行次数超过上限，已停止")
			exhausted = false
			break
		}
		agentNode, ok := r.agentSet[next]
		if !ok {
			status = "error"
			r.sse.Write("error", "未知节点 "+next)
			exhausted = false
			break
		}
		r.currentAgent = next
		r.currentPhase = next

		res, err := agentNode.Run(ctx, node.Input{
			Task:     r.prompt,
			Prompt:   r.promptOverrides[next],
			Previous: prev,
		}, env)
		if err != nil {
			exhausted = false
			if ctx.Err() != nil {
				status = "cancelled"
				r.sse.Write("cancel", prompts.CancelText)
			} else {
				status = "error"
				log.Printf("BookAgent 执行错误: %v", err)
				r.sse.Write("error", err.Error())
			}
			break
		}

		r.currentPhase = next
		content := ""
		if res.Message != nil {
			content = res.Message.Content
		}
		// 记录结构化 handoff（上下文隔离：只透传本节点给下一节点的消息）。
		r.captureHandoff(next, content)
		prev = &node.Reply{From: next, Content: content, Route: res.Route}

		// 本轮已向用户提问：到此收尾，等用户选定后再发起新一轮任务。
		if r.awaitingInput {
			exhausted = false
			break
		}
		// 无进展检测：避免节点之间互相空转。
		if !r.trackStall() {
			status = "error"
			r.sse.Write("error", "写作流程长时间没有进展，已停止")
			exhausted = false
			break
		}

		switch next {
		case architect.Name:
			// 固定边：Architect 规划完章纲一定回到 Planner 核对进度。
			next = planner.Name
		case writer.Name:
			if r.currentDraft() == "" && r.writerMisses >= prompts.MaxWriterMisses {
				r.abortRun("Writer 连续多轮未产出本章正文，已停止；已完成章节已保存，请重试")
				status = "error"
				exhausted = false
				next = prompts.End
				break
			}
			// 固定边：Writer 完成后一定进入 Guard 校验。
			next = guard.Name
		case guard.Name:
			// Guard 用确定性规则判定通过/不通过：通过回 Planner，不通过退回 Writer，
			// 连续 3 次不通过后交给 Planner 处理。
			next = r.afterGuard(res.Route)
		case planner.Name:
			// 只有 Planner 的 route 决定分支（architect/writer/end）。
			next = r.routeFromPlanner(res.Route)
		default:
			next = planner.Name
		}
		if next == prompts.End {
			exhausted = false
			break
		}
	}

	if exhausted && status == "done" {
		status = "error"
		r.sse.Write("error", "写作流程超过最大执行次数，已停止")
	}
	// 调度层已主动输出终止原因时不再补发 done，保持错误语义一致。
	if r.aborted && status == "done" {
		status = "error"
	}
	if status == "done" {
		r.sse.Write("done", doneEventText)
	}
	r.finish(status)
}
