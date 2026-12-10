package bookagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"memo/internal/ai/agent"
	"memo/internal/ai/config"
	"memo/internal/ai/llm"
	"memo/internal/ai/memory"
	"memo/internal/ai/tools"
	"memo/internal/db"
)

const (
	cancelEventText = "请求已取消"
	doneEventText   = "[DONE]"
)

type toolCallEvent struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type toolResultEvent struct {
	// Agent 标识发起本次工具调用的角色（多 Agent 写书流程会带上）
	Agent string `json:"agent,omitempty"`
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
	// Title 是结构化标题（如书名），供前端直接展示；有值时不再重复下发 Result。
	Title  string `json:"title,omitempty"`
	Result string `json:"result,omitempty"`
}

// userMessageEvent 是 user_message 事件的载荷：除回显用户输入外，
// 额外携带本次对话在 bookAgent 表中的记录 id，前端据此把实时对话段
// 与持久化记录关联（删除某段对话时需要定位后端记录）。
type userMessageEvent struct {
	Agent     string `json:"agent"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Timestamp int64  `json:"timestamp"`
	RecordID  string `json:"recordId"`
}

// chapterSavedEvent 表示一次章节写库成功，前端据此立即刷新章节列表。
type chapterSavedEvent struct {
	Agent     string `json:"agent,omitempty"`
	ChapterID string `json:"chapterId"`
	Title     string `json:"title"`
	Order     int64  `json:"order"`
	// Created 为 true 表示新建章节，false 表示更新既有章节
	Created bool `json:"created"`
}

// jsonPayload 完全按照 JSON.stringify 的方式渲染载荷：不做 HTML 转义、
// 无末尾换行、保持结构体字段顺序。
func jsonPayload(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(buf.String(), "\n")
}

// BookAgentRequest 是 POST /api/book-agent 接受的 JSON 请求体。
type BookAgentRequest struct {
	Prompt    string `json:"prompt"`
	BookID    string `json:"bookId"`
	Model     string `json:"model"`
	BaseURL   string `json:"baseUrl"`
	APIKey    string `json:"apiKey"`
	RequestID string `json:"requestId"`
}

// RunBookAgent 对应 BookAgentRunner.run：由显式 route 工具驱动的多 Agent
// 写作工作流，并向客户端流式推送 SSE 事件。
func RunBookAgent(parent context.Context, req BookAgentRequest, sse agent.Emitter) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	if req.RequestID != "" {
		memory.RegisterAbort(req.RequestID, cancel)
		defer memory.UnregisterAbort(req.RequestID)
	}

	run := &bookAgentRun{
		client: llm.NewClient(config.ResolveRequest(req.Model, req.BaseURL), req.APIKey, "", 0.7),
		sse:    sse,
		prompt: req.Prompt,
		bookID: req.BookID,
	}
	run.run(ctx)
}

// ──────────────────── 运行状态 ────────────────────

type convMessage struct {
	Agent   string `json:"agent"`
	Role    string `json:"role"`
	Content string `json:"content"`
	// Type 仅工具记录使用：find / write / control，前端据此选择图标。
	Type      string `json:"type,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

type bookToolCall struct {
	Name string
	Args map[string]any
	ID   string
}

type toolResult struct {
	ID      string
	Name    string
	Content string
}

// agentHandoff 是 Agent 之间传递的结构化载荷（Trae 风格的上下文隔离）：
// 仅摘要呈现给 orchestrator，完整产出交给下游工作 Agent 消费。
type agentHandoff struct {
	From    string `json:"from"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	Output  string `json:"output"`
}

type bookAgentRun struct {
	// client 依赖 llm.StreamingLLM 抽象而非具体实现，便于替换与测试。
	// 原实现为 *llm.Client，保留备查。
	// client *llm.Client
	client llm.StreamingLLM
	sse    agent.Emitter
	prompt string
	bookID string
	// constraints 是从用户需求中解析出的篇幅要求（章节数 / 每章字数）。
	constraints writingConstraints
	// brief 是 Planner 拆解后的结构化任务书，优先级高于正则解析的约束。
	brief *bookBrief
	// plannerTried 表示已执行过需求拆解，避免解析失败时反复进入 planner。
	plannerTried bool
	// agentActions 记录各 Agent 自己执行过的工具结果，上下文重建后仍能回忆。
	// key 为节点名；角色 Agent 按角色名隔离，见 agentKey。
	agentActions map[string][]string
	// activeAgentKey 是当前执行工具的 Agent 隔离键（角色 Agent 含角色名）。
	activeAgentKey string

	recordID     string
	currentPhase string
	currentAgent string
	stepCount    int

	// 章节游标（方案 A：显式章节循环）
	outlineChapters   []outlineChapter
	chapterOffset     int    // 本次运行开始前书籍已有的最大章节序号
	completedChapters int    // 本次运行中已完成的章节数
	chapterID         string // 当前章节的数据库 id；新章创建后赋值，章完成后清空
	reworkPending     bool   // 当前章节是否已返工过
	writerRetries     int    // 当前章节 writer 未产出正文时的重试次数
	lastVerdict       string // 最近一次 Guard 的结论标记

	// 结构化台账与按需激活
	characterProfiles map[string]architectCharacter // Architect 给出的角色基础档案
	castQueue         []castMember                  // 本章出场角色（供 Writer 注入档案）
	castPrepared      bool                          // 本章是否已完成角色准备
	chapterBitPlayers []string                      // 本章功能槽位生成的临时配角 id
	chapterFinalized  bool                          // 本章是否已定稿写回台账
	// sharedContext 是跨 Agent 共享的公共上下文（关键产出摘要）。
	sharedContext []string
	// commonContext 是作品公共资料（书籍、章节、人物档案），所有 Agent 共享。
	commonContext string

	pendingRoute string
	pendingMu    sync.Mutex

	conversation []convMessage

	// Trae 风格扩展 ─────────────────────────────
	// historySummary 是扁平化的跨轮上下文（此前的用户输入 + Agent 回答），
	// 以单条 system 消息注入，而非共享完整对话记录。
	historySummary string
	// handoff 是最近一次 Agent 节点的结构化产出。
	handoff agentHandoff
	// lastDraft 保留最近一次成功写入数据库的章节正文，供返工/编辑/检查使用；
	// lastDraftCursor 记录它属于哪个章节（等于当时的 completedChapters）。
	lastDraft       string
	lastDraftCursor int
	// board 是按书籍持久化的共享黑板。
	board *db.BookAgentState
	// userBackground 是用户在前端填写的世界观背景，整轮不变，初始化时读取一次。
	userBackground *db.BookBackground
	// toolsReg 是本运行实例的工具注册表（工具声明 + 绑定运行态的执行函数）。
	toolsReg *tools.Registry

	// pendingToolMsg 保存待执行工具调用的 assistant 消息；pendingToolResults
	// 回传给同一个 Agent（ReAct 风格）。
	pendingToolMsg     *llm.Message
	pendingToolResults []llm.Message

	// guard 节点的重试计数。
	guardRetries int

	// outputTruncated 表示本轮模型输出因长度上限被截断，此时不应保存
	// 残缺章节，也不应执行参数可能被截断的工具调用。
	outputTruncated bool
	// noNativeTools 在服务端不支持 function calling 后置位，后续节点回退
	// 到仅靠提示词 + DSML/文本解析的兼容模式。
	noNativeTools bool

	// 防死循环：本章内各节点的调用次数、进度指纹与连续无进展计数。
	nodeCalls       map[string]int
	lastProgressKey string
	stalledCalls    int
	// writerMisses 记录本章 Writer 连续未落库正文的轮次；
	// toolRounds 记录当前节点的连续工具回放轮次。
	writerMisses int
	toolRounds   int
	// writerNudge 在 Writer 上一轮未产出正文时置位，下一次调用追加纠正指令。
	writerNudge bool
	// aborted 表示调度层已主动输出错误并终止，避免再补发 done 事件。
	aborted bool
}

func (r *bookAgentRun) run(ctx context.Context) {
	// 任务正常结束、出错或被取消时，都把上下文快照写入临时文件（文件名即 bookId）。
	defer func() {
		if err := saveBookContextSnapshot(r.bookID, r.sharedContext, r.agentActions); err != nil {
			log.Printf("BookAgent 保存上下文快照失败: %v", err)
		}
	}()
	r.constraints = parseWritingConstraints(r.prompt)
	r.board = r.loadBoard()
	r.loadUserBackground()
	r.toolsReg = newBookToolRegistry(r)
	r.characterProfiles = map[string]architectCharacter{}
	r.agentActions = map[string][]string{}
	// 恢复该书上次任务留下的公共上下文与各 Agent 记忆。
	r.restoreBookContextSnapshot()
	// 作品资料只加载一次，之后在书籍/人物/章节变化时刷新。
	r.refreshCommonContext()
	r.initConversation()
	r.historySummary = r.buildHistoryContext()
	if maxOrder, err := db.GetMaxChapterOrder(r.bookID); err == nil && maxOrder > 0 {
		r.chapterOffset = int(maxOrder)
	}
	// 流程从 Planner 开始：先拆解用户需求，再把控制权交给 Orchestrator
	// 统一分发。Orchestrator 仍保留兜底纠偏职责。
	r.currentPhase = "planner"
	r.currentAgent = "planner"
	r.stepCount = 0
	r.handoff = agentHandoff{From: "user", Kind: "task", Summary: r.prompt, Output: r.prompt}

	node := "planner"
	status := "done"
	exhausted := true

	for iterations := 0; iterations < bookAgentMaxNodeExecutions; iterations++ {
		if ctx.Err() != nil {
			status = "cancelled"
			r.sse.Write("cancel", bookAgentCancelText)
			exhausted = false
			break
		}
		// 循环顶部统一检查模型调用上限，工具回放分支也无法绕过。
		if r.stepCount >= bookAgentMaxStepCount {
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
				r.toolRounds >= bookAgentMaxWriterToolRounds {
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
				if next == bookAgentEnd {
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

		r.currentAgent = node
		// 单章内同一节点执行次数上限，防止节点自我循环。
		if !r.enterNode(node) {
			status = "error"
			r.sse.Write("error", fmt.Sprintf("节点 %s 在本章执行次数超过上限，已停止", node))
			exhausted = false
			break
		}
		msg, err := r.runAgent(ctx, node)
		if err != nil {
			exhausted = false
			if ctx.Err() != nil {
				status = "cancelled"
				r.sse.Write("cancel", bookAgentCancelText)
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
		switch node {
		case "planner":
			// 拆解用户需求，更新篇幅约束，供后续节点使用。
			r.plannerTried = true
			r.applyBookBrief(msg.Content)
			if brief := r.briefContext(); brief != "" {
				r.recordSharedContext(brief)
			}
		case "architect":
			// 解析章纲与角色基础档案，初始化章节游标。
			r.applyArchitectPlan(msg.Content)
			r.recordSharedContext(fmt.Sprintf("章纲已规划：共 %d 章，当前第 %d 章《%s》",
				len(r.outlineChapters), r.chapterNumber(), r.currentChapter().Title))
			r.refreshCommonContext()
		case "writer":
			switch {
			case r.hasToolCall(msg, "save_chapter", "update_chapter"):
				// 由工具负责持久化，跳过自动保存以免重复建章。
			case r.outputTruncated:
				r.noteTruncatedOutput("writer")
			default:
				r.autoSaveWriter(msg.Content)
			}
			// 记录本章 Writer 是否产出正文；连续未产出时给下一次调用追加纠正指令。
			if r.currentDraft() == "" {
				r.writerMisses++
				r.writerNudge = true
			} else {
				r.writerMisses = 0
				r.writerNudge = false
			}
		case "guard":
			r.lastVerdict = r.guardVerdict(msg.Content)
			r.recordIssues(msg.Content)
			r.recordSharedContext(fmt.Sprintf("第%d章校验结论：%s", r.chapterNumber(), r.lastVerdict))
		}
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
		if next == bookAgentEnd {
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

// loadBoard 获取（或初始化）该书籍的共享黑板。
func (r *bookAgentRun) loadBoard() *db.BookAgentState {
	board, err := db.GetBookAgentState(r.bookID)
	if err != nil {
		log.Printf("BookAgent 读取共享状态失败: %v", err)
	}
	if board == nil {
		board = &db.BookAgentState{
			BookID:   r.bookID,
			Plan:     "",
			Progress: json.RawMessage("[]"),
			Issues:   json.RawMessage("[]"),
		}
	}
	return board
}

// captureHandoff 记录节点的结构化结果。orchestrator 仅接收 Summary；
// 下游工作节点接收完整的 Output。
func (r *bookAgentRun) captureHandoff(node, content string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return
	}
	kind := node
	if node == "orchestrator" {
		kind = "dispatch"
	}
	summary := content
	if len([]rune(summary)) > 400 {
		summary = string([]rune(summary)[:400]) + "..."
	}
	// 各角色的结构化产物写进黑板，供后续节点/轮次共享。
	if node == "architect" {
		r.board.Plan = content
		r.persistBoard()
	}
	r.handoff = agentHandoff{From: node, Kind: kind, Summary: summary, Output: content}
}

func (r *bookAgentRun) appendProgress(item string) {
	if r.board == nil {
		return
	}
	var items []string
	if err := json.Unmarshal(r.board.Progress, &items); err != nil {
		items = nil
	}
	items = append(items, item)
	raw, _ := json.Marshal(items)
	r.board.Progress = raw
	r.persistBoard()
}

// recordIssueText 把一条问题写入黑板（去重）。
func (r *bookAgentRun) recordIssueText(text string) {
	if r.board == nil || text == "" {
		return
	}
	var issues []string
	if err := json.Unmarshal(r.board.Issues, &issues); err != nil {
		issues = nil
	}
	if slices.Contains(issues, text) {
		return
	}
	issues = append(issues, text)
	raw, _ := json.Marshal(issues)
	r.board.Issues = raw
	r.persistBoard()
}

func (r *bookAgentRun) recordIssues(content string) {
	// 依据结构化结论标记判断是否通过，避免报告模板里的"未通过项"字样误触发。
	if r.guardVerdict(content) != "不通过" {
		return
	}
	summary := content
	if len([]rune(summary)) > 300 {
		summary = string([]rune(summary)[:300]) + "..."
	}
	r.recordIssueText(summary)
}

// noteTruncatedOutput 记录并提示某节点的输出被长度上限截断，避免把残缺
// 章节静默写入数据库。
func (r *bookAgentRun) noteTruncatedOutput(node string) {
	msg := fmt.Sprintf("%s 的输出达到长度上限而被截断，本轮未保存章节。建议缩短单章篇幅后重试。", node)
	r.sse.Write("message", "\n\n["+msg+"]\n")
	r.recordIssueText(msg)
}

// guardVerdict 提取“结论: 通过 / 不通过 / 待检”标记。
func (r *bookAgentRun) guardVerdict(content string) string {
	switch {
	case strings.Contains(content, "结论: 不通过"), strings.Contains(content, "结论：不通过"):
		return "不通过"
	case strings.Contains(content, "结论: 待检"), strings.Contains(content, "结论：待检"):
		return "待检"
	case strings.Contains(content, "结论: 通过"), strings.Contains(content, "结论：通过"):
		return "通过"
	}
	return ""
}

func (r *bookAgentRun) persistBoard() {
	if r.board == nil {
		return
	}
	if _, err := db.UpsertBookAgentState(r.board); err != nil {
		log.Printf("BookAgent 保存共享状态失败: %v", err)
	}
}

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
		if !bookAgentToolAllowed(r.currentAgent, tc.Function.Name) {
			continue
		}
		if slices.Contains(names, tc.Function.Name) {
			return true
		}
	}
	return false
}

// hasPendingRoute 报告是否有待处理的 route 目标（加锁读取）。
func (r *bookAgentRun) hasPendingRoute() bool {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	return r.pendingRoute != ""
}

// progressKey 是流程进度的指纹：章节游标、当前章节 id、大纲长度、
// 角色决策数量与正文内容。
func (r *bookAgentRun) progressKey() string {
	return fmt.Sprintf("%d|%s|%d|%d|%d|%t|%d|%t|%t",
		r.completedChapters, r.chapterID, len(r.outlineChapters),
		r.lastDraftCursor, crc32.ChecksumIEEE([]byte(r.lastDraft)),
		r.castPrepared, len(r.castQueue), r.chapterFinalized, r.brief != nil)
}

// trackStall 在每次节点/工具轮结束后记录进度；连续无进展达到上限返回 false。
func (r *bookAgentRun) trackStall() bool {
	key := r.progressKey()
	if key != r.lastProgressKey {
		r.lastProgressKey = key
		r.stalledCalls = 0
		return true
	}
	r.stalledCalls++
	return r.stalledCalls < bookAgentMaxStalledCalls
}

// enterNode 检查并记录节点在本章内的执行次数；超出预算返回 false。
func (r *bookAgentRun) enterNode(node string) bool {
	if r.nodeCalls == nil {
		r.nodeCalls = map[string]int{}
	}
	if r.nodeCalls[node] >= bookAgentMaxNodeCallsPerChapter {
		return false
	}
	r.nodeCalls[node]++
	return true
}

func (r *bookAgentRun) routePhase() string {
	// Guard 结论处理：通过才定稿写回台账并推进章节；不通过退回 Writer 一次。
	if r.currentPhase == "guard" {
		switch r.lastVerdict {
		case "通过":
			r.finalizeCurrentChapter()
			r.markChapterComplete()
			return "orchestrator"
		case "不通过":
			if !r.reworkPending {
				// 退回 writer 重写当前章，保留章节 id 以便更新同一行。
				r.reworkPending = true
				r.clearPendingRoute()
				return "writer"
			}
			// 返工后仍不通过：保留当前版本并记录问题，避免死循环。
			r.recordIssueText("返工后 Guard 仍判定不通过，已保留当前版本")
			r.finalizeCurrentChapter()
			r.markChapterComplete()
			return "orchestrator"
		default:
			// 没有结论标记：重检一次；仍无结论则按通过处理并记录问题。
			if r.guardRetries < 1 {
				r.guardRetries++
				r.clearPendingRoute()
				return "guard"
			}
			r.recordIssueText("Guard 未输出结论标记，已按通过处理")
			r.finalizeCurrentChapter()
			r.markChapterComplete()
			return "orchestrator"
		}
	}

	r.pendingMu.Lock()
	target := r.pendingRoute
	r.pendingRoute = ""
	r.pendingMu.Unlock()

	// 拒绝非法跳转，交由下方按阶段兜底，避免节点间互相跳转形成死循环。
	if target != "" && !bookAgentRouteAllowed(r.currentPhase, target) {
		log.Printf("BookAgent 非法路由 %s -> %s，已忽略", r.currentPhase, target)
		target = ""
	}
	// Planner 只负责拆解需求：完成后统一交给 Orchestrator 分发，
	// 不直接跳转到 Architect/Writer 等执行节点。
	if r.currentPhase == "planner" {
		return "orchestrator"
	}
	// 只有调度层可以结束流程，防止 Writer/Guard 绕过校验直接收尾。
	if target == "end" && r.currentPhase != "orchestrator" {
		target = ""
	}

	// writer 未成功落库章节却请求离开（或没有 route）：重试一次，避免
	// 空章节进入校验流程造成“幽灵完成”。
	if r.currentPhase == "writer" && r.chapterID == "" && r.writerRetries < 1 &&
		(target == "" || target == "guard") {
		r.writerRetries++
		return "writer"
	}

	// 首轮调度必须先拆解用户需求：orchestrator 的任何跳转都先进入 planner。
	if r.currentPhase == "orchestrator" && !r.plannerTried {
		return "planner"
	}

	if target == "end" {
		return bookAgentEnd
	}
	if len(r.outlineChapters) > 0 && !r.hasMoreChapters() {
		return bookAgentEnd
	}

	switch target {
	case "architect":
		return "architect"
	case "writer":
		if len(r.outlineChapters) == 0 {
			return "architect"
		}
		if !r.castPrepared {
			return "cast"
		}
		return "writer"
	case "guard":
		if r.currentDraft() == "" {
			// Writer 已连续多轮没有产出正文：不再退回 Writer 形成死循环，
			// 直接终止本轮运行并给出可理解的原因。
			if r.writerMisses >= bookAgentMaxWriterMisses {
				r.abortRun(fmt.Sprintf("Writer 连续 %d 轮未产出本章正文（第%d章），已停止；已完成章节已保存，请重试",
					r.writerMisses, r.chapterNumber()))
				return bookAgentEnd
			}
			return "writer"
		}
		return "guard"
	}

	// 模型没有调用 route：按阶段兜底。
	switch r.currentPhase {
	case "orchestrator":
		if len(r.outlineChapters) == 0 {
			return "architect"
		}
		if !r.castPrepared {
			return "cast"
		}
		if r.currentDraft() != "" {
			return "guard"
		}
		return "writer"
	case "architect":
		if len(r.outlineChapters) == 0 {
			return "orchestrator"
		}
		return "cast"
	case "writer":
		return "guard"
	default:
		return "orchestrator"
	}
}

func (r *bookAgentRun) clearPendingRoute() {
	r.pendingMu.Lock()
	r.pendingRoute = ""
	r.pendingMu.Unlock()
}

// abortRun 记录问题并向前端输出明确的终止原因；置位 aborted 后不再补发 done。
func (r *bookAgentRun) abortRun(reason string) {
	r.recordIssueText(reason)
	r.aborted = true
	if r.sse != nil {
		r.sse.Write("error", reason)
	}
}

// recordAgentAction 记录本 Agent 刚执行完的工具结果，供上下文重建后回忆。
// 例如 Writer 保存过某章后，下一轮仍能看到“save_chapter：第1章已保存”。
func (r *bookAgentRun) recordAgentAction(name, preview string) {
	if name == "route" || r.activeAgentKey == "" {
		return
	}
	if r.agentActions == nil {
		r.agentActions = map[string][]string{}
	}
	text := clipText(strings.TrimSpace(preview), 160)
	if text == "" {
		return
	}
	line := fmt.Sprintf("- %s：%s", name, text)
	actions := r.agentActions[r.activeAgentKey]
	for _, old := range actions {
		if old == line {
			return
		}
	}
	actions = append(actions, line)
	if len(actions) > bookAgentMaxAgentActions {
		actions = actions[len(actions)-bookAgentMaxAgentActions:]
	}
	r.agentActions[r.activeAgentKey] = actions
}

// recordSharedContext 记录关键产出摘要，供所有 Agent 共享（公共上下文）。
func (r *bookAgentRun) recordSharedContext(text string) {
	text = clipText(strings.TrimSpace(text), 240)
	if text == "" {
		return
	}
	for _, old := range r.sharedContext {
		if old == text {
			return
		}
	}
	r.sharedContext = append(r.sharedContext, text)
	if len(r.sharedContext) > bookAgentMaxSharedContext {
		r.sharedContext = r.sharedContext[len(r.sharedContext)-bookAgentMaxSharedContext:]
	}
}

// compactMemoryForWindow 在 Agent 执行前检查记忆占用：
// 超过配置的上下文窗口（token，按字符数近似）时，把较旧的条目
// 合并为摘要并删除这些旧条目。
func (r *bookAgentRun) compactMemoryForWindow() {
	window := config.BookAgentContextWindow()
	if window <= 0 {
		return
	}
	used := memoryLinesTokens(r.agentActions[r.activeAgentKey]) + memoryLinesTokens(r.sharedContext)
	if used <= window {
		return
	}
	// 先压缩当前 Agent 自己的记忆，保留最近 12 条。
	if compacted, ok := compactMemoryLines(r.agentActions[r.activeAgentKey], 12); ok {
		r.agentActions[r.activeAgentKey] = compacted
		log.Printf("BookAgent 压缩 %s 私有记忆：约 %d tokens（上限 %d）", r.activeAgentKey, used, window)
	}
	used = memoryLinesTokens(r.agentActions[r.activeAgentKey]) + memoryLinesTokens(r.sharedContext)
	// 仍超限时压缩公共记忆，保留最近 24 条。
	if used > window {
		if compacted, ok := compactMemoryLines(r.sharedContext, 24); ok {
			r.sharedContext = compacted
			log.Printf("BookAgent 压缩公共记忆：约 %d tokens（上限 %d）", used, window)
		}
	}
}

// memoryLinesTokens 粗略估算记忆占用的 token 数：
// 中文按 1 字 ≈ 1 token，英文按 4 字符 ≈ 1 token，这里用字符数作为上界估计。
func memoryLinesTokens(lines []string) int {
	total := 0
	for _, line := range lines {
		total += len([]rune(line))
	}
	return total
}

// compactMemoryLines 把除最近 keep 条之外的旧条目合并成一条摘要。
func compactMemoryLines(lines []string, keep int) ([]string, bool) {
	if keep < 0 {
		keep = 0
	}
	if len(lines) <= keep+1 {
		return lines, false
	}
	cut := len(lines) - keep
	head := lines[:cut]
	tail := lines[cut:]
	var sb strings.Builder
	fmt.Fprintf(&sb, "- 早期记忆已压缩（%d 条）：", len(head))
	for i, line := range head {
		if i > 0 {
			sb.WriteString("；")
		}
		sb.WriteString(clipText(strings.TrimPrefix(strings.TrimSpace(line), "- "), 40))
	}
	out := make([]string, 0, keep+1)
	out = append(out, clipText(sb.String(), 240))
	out = append(out, tail...)
	return out, true
}

// ──────────────────── SSE 载荷结构 ────────────────────

type agentEvent struct {
	Name string `json:"name"`
}

type bookAgentToolCallEvent struct {
	Agent string `json:"agent"`
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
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
