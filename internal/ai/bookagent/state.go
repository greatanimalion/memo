package bookagent

import (
	"encoding/json"
	"log"
	"sync"

	"memo/internal/ai/agent"
	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
	"memo/internal/ai/llm"
	"memo/internal/ai/tools"
)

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
	constraints domain.WritingConstraints
	// brief 是 Planner 拆解后的结构化任务书，优先级高于正则解析的约束。
	brief *domain.BookBrief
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
	outlineChapters   []domain.OutlineChapter
	chapterOffset     int    // 本次运行开始前书籍已有的最大章节序号
	completedChapters int    // 本次运行中已完成的章节数
	chapterID         string // 当前章节的数据库 id；新章创建后赋值，章完成后清空
	reworkPending     bool   // 当前章节是否已返工过
	writerRetries     int    // 当前章节 writer 未产出正文时的重试次数
	lastVerdict       string // 最近一次 Guard 的结论标记

	// 结构化台账与按需激活
	characterProfiles map[string]domain.ArchitectCharacter // Architect 给出的角色基础档案
	castQueue         []domain.CastMember                  // 本章出场角色（供 Writer 注入档案）
	castPrepared      bool                                 // 本章是否已完成角色准备
	chapterBitPlayers []string                             // 本章功能槽位生成的临时配角 id
	chapterFinalized  bool                                 // 本章是否已定稿写回台账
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
	board *store.BookAgentState
	// userBackground 是用户在前端填写的世界观背景，整轮不变，初始化时读取一次。
	userBackground *store.BookBackground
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

// loadBoard 获取（或初始化）该书籍的共享黑板。
func (r *bookAgentRun) loadBoard() *store.BookAgentState {
	board, err := store.GetBookAgentState(r.bookID)
	if err != nil {
		log.Printf("BookAgent 读取共享状态失败: %v", err)
	}
	if board == nil {
		board = &store.BookAgentState{
			BookID:   r.bookID,
			Plan:     "",
			Progress: json.RawMessage("[]"),
			Issues:   json.RawMessage("[]"),
		}
	}
	return board
}
