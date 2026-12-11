package bookagent

import (
	"context"
	"fmt"
	"log"
	"time"

	"memo/internal/ai/agent"
	"memo/internal/ai/bookagent/domain"
	agentnode "memo/internal/ai/bookagent/node"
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

// 由显式 route 工具驱动的多 Agent， 写作工作流，并向客户端流式推送 SSE 事件。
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

func (r *bookAgentRun) run(ctx context.Context) {
	// 任务正常结束、出错或被取消时，都把上下文快照写入临时文件（文件名即 bookId）。
	defer func() {
		if err := saveBookContextSnapshot(r.bookID, r.sharedContext, r.agentActions); err != nil {
			log.Printf("BookAgent 保存上下文快照失败: %v", err)
		}
	}()
	r.constraints = domain.ParseWritingConstraints(r.prompt)
	r.board = r.loadBoard()
	r.loadUserBackground()
	r.toolsReg = newBookToolRegistry(r)
	r.characterProfiles = map[string]domain.ArchitectCharacter{}
	r.agentActions = map[string][]string{}
	// 恢复该书上次任务留下的公共上下文与各 Agent 记忆。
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
	// 流程由 Planner 中枢驱动：首轮拆解需求，之后每轮核对进度并选择分支；
	// architect → planner、writer → guard、guard → planner 都是调度层强制的固定边。
	r.currentPhase = "planner"
	r.currentAgent = "planner"
	r.stepCount = 0

	node := "planner"
	status := "done"
	exhausted := true

	for iterations := 0; iterations < prompts.MaxNodeExecutions; iterations++ {
		if ctx.Err() != nil {
			status = "cancelled"
			r.sse.Write("cancel", prompts.CancelText)
			exhausted = false
			break
		}
		// 循环顶部统一检查模型调用上限，工具回放分支也无法绕过。
		if r.stepCount >= prompts.MaxStepCount {
			status = "error"
			r.sse.Write("error", "写作流程超过最大模型调用次数，已停止")
			exhausted = false
			break
		}

		if node == "tools" {
			results := r.executeTools()
			// 本轮是否包含实质写操作（更新角色/保存章节）：写操作视为有进展，
			// 不应计入“只查资料不写正文”的连续轮次。
			wroteContent := false
			for _, res := range results {
				switch res.Name {
				case "update_character", "save_chapter", "update_chapter":
					wroteContent = true
				}
				// 前端展示使用工具声明的预览；有结构化标题（如书名）时直接下发
				// title 字段，不再重复塞进 result。模型仍拿到完整工具结果。
				preview := res.Content
				title := ""
				if reg := r.toolsReg; reg != nil {
					preview = reg.Preview(res.Name, res.Content)
					title = reg.PreviewTitle(res.Name, res.Content)
				}
				resultText := preview
				if title != "" {
					resultText = ""
				}
				// 记录到发起工具的 Agent 的动作记忆里，上下文重建后仍可回忆。
				r.recordAgentAction(res.Name, preview)
				r.sse.Write("tool", jsonPayload(toolResultEvent{
					Agent:  r.currentAgent,
					Name:   res.Name,
					Type:   r.toolType(res.Name),
					Title:  title,
					Result: resultText,
				}))
				r.conversation = append(r.conversation, convMessage{
					Agent: r.currentAgent,
					Role:  "tool",
					// 历史记录保存前端预览，避免把工具返回的完整 JSON 持久化后
					// 再次展示到界面；模型上下文仍使用 res.Content。
					Content:   fmt.Sprintf("[%s] %s", res.Name, preview),
					Type:      r.toolType(res.Name),
					Timestamp: time.Now().UnixMilli(),
				})
				r.pendingToolResults = append(r.pendingToolResults, llm.Message{
					Role:       "tool",
					Content:    res.Content,
					ToolCallID: res.ID,
					Name:       res.Name,
				})
			}
			r.saveMessages()
			// 本轮已向用户提问（候选项已推送前端）：到此收尾，
			// 等用户选定后再发起新一轮任务，避免模型自行猜测。
			if r.awaitingInput {
				exhausted = false
				break
			}
			// 工具轮也计入无进展检测：避免模型反复调用工具却不推进章节。
			if !r.trackStall() {
				status = "error"
				r.sse.Write("error", "写作流程长时间没有进展，已停止")
				exhausted = false
				break
			}
			// Writer 连续多轮只查询资料（get_book_info/get_chapter/get_characters）却
			// 不产出正文时，提前结束并给出明确原因。包含写操作的轮次会重置计数，
			// 避免多角色 update_character 这类正常准备被误判为空转。
			if wroteContent {
				r.toolRounds = 0
			} else {
				r.toolRounds++
			}
			if r.currentAgent == "writer" && r.currentDraft() == "" && !r.hasPendingRoute() &&
				r.toolRounds >= prompts.MaxWriterToolRounds {
				r.abortRun(fmt.Sprintf("Writer 连续 %d 轮只查询资料、未产出正文（第%d章），已停止；已完成章节已保存，请重试",
					r.toolRounds, r.chapterNumber()))
				status = "error"
				exhausted = false
				break
			}
			// 若本轮工具调用里包含 route，直接按路由跳转，不再用工具回执
			// 重跑当前 Agent（回执会覆盖正文、大纲与结论，导致丢章/误判）。
			if r.hasPendingRoute() {
				r.pendingToolMsg = nil
				r.pendingToolResults = nil
				next := r.routePhase()
				r.toolRounds = 0
				if next == prompts.End {
					exhausted = false
					break
				}
				node = next
				continue
			}
			// Writer 已把本章正文写入数据库却没有主动 route：不再让它反复
			// get_book_info/get_chapter 读回同一章或重复重写，直接进入 guard。
			// 否则节点上下文每轮重建会“忘记”已写过，导致读→写→读的死循环。
			if r.currentAgent == "writer" && r.currentDraft() != "" {
				r.pendingToolMsg = nil
				r.pendingToolResults = nil
				r.toolRounds = 0
				node = "guard"
				continue
			}
			// 否则回到发起工具的 agent（ReAct），让它消费工具结果后继续。
			node = r.currentAgent
			continue
		}

		// cast 是调度层的确定性节点：按章纲激活本章角色 Agent，
		// 并为功能槽位生成轻量配角档案。它不调用模型。
		if node == "cast" {
			r.prepareChapterCast(ctx)
			r.refreshCommonContext()
			node = "writer"
			continue
		}

		// Planner 的编排计划里没有章纲规划步骤时跳过 architect
		// （修改 / 润色已有章节、直接写短文或剧本）。
		if node == "architect" && r.skipArchitect() {
			r.sse.Write("message", "\n[调度] 本轮编排无章纲规划步骤，跳过 architect\n")
			node = "writer"
		}

		r.currentAgent = node
		// 单章内同一节点执行次数上限，防止节点自我循环。
		if !r.enterNode(node) {
			status = "error"
			r.sse.Write("error", fmt.Sprintf("节点 %s 在本章执行次数超过上限，已停止", node))
			exhausted = false
			break
		}
		spec, ok := agentnode.Get(node)
		if !ok {
			status = "error"
			r.sse.Write("error", fmt.Sprintf("未知节点 %s", node))
			exhausted = false
			break
		}
		msg, err := spec.Run(ctx, nodeRuntime{r})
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

		r.stepCount++
		r.currentPhase = node
		// 记录结构化 handoff（上下文隔离：默认只透传摘要，正文留在本节点）。
		r.captureHandoff(node, msg.Content)
		// 把本节点输出摘要记入该 Agent 自己的记忆，供下一轮回忆。
		r.recordAgentAction("输出", clipText(msg.Content, 200))

		if hasValidBookToolCalls(msg) {
			r.pendingToolMsg = msg
			node = "tools"
			continue
		}
		// 无工具轮：按进度指纹检测空转，连续无进展则中止。
		if !r.trackStall() {
			status = "error"
			r.sse.Write("error", "写作流程长时间没有进展，已停止")
			exhausted = false
			break
		}
		next := r.routePhase()
		r.toolRounds = 0
		if next == prompts.End {
			exhausted = false
			break
		}
		node = next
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
