package node

// 写书 Agent 节点契约：每个节点（planner/architect/writer/guard）是一个
// 自包含的 Agent，自己声明提示词、工具权限、上下文组装与执行循环；
// 调度层只负责隔离上下文、固定边跳转与循环上限，不组装任何 message。

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"memo/internal/ai/llm"
)

// MaxInputTokens 是单个节点单次请求的粗略 token 预算。节点自己组装上下文，
// 超出预算时统一用 TrimMessages 丢弃最旧的历史。
const MaxInputTokens = 24_000

// ChapterBrief 是当前章纲的原始数据，由节点自己渲染成输入文本。
type ChapterBrief struct {
	Order             int
	Title             string
	Summary           string
	Characters        []string
	Slots             []string
	Location          string
	NarrativeTime     string
	Foreshadow        string
	ResolveForeshadow string
}

// PlannerData 是 Planner 渲染「当前状态 + 下一步建议」所需的只读数据。
type PlannerData struct {
	BriefReady    bool
	WorkType      string
	Pipeline      []string
	Completed     int
	Total         int
	HasOutline    bool
	ChapterNumber int
	ChapterTitle  string
	HasDraft      bool
	LastVerdict   string
	PlanMissing   bool
	// PlanIssue 是 Architect 本轮发现的创作资料缺失/冲突，需要 Planner 询问用户。
	PlanIssue         string
	SkipArchitect     bool
	PipelineHasWriter bool
	Finished          bool
}

// WriterData 是 Writer 组装写作输入所需的只读数据。
type WriterData struct {
	Reworking       bool
	Draft           string
	Issues          string
	Brief           string
	UserOutline     string
	BookPlan        string
	Chapter         ChapterBrief
	WordsPerChapter int
	Cast            string
	Ledger          string
	Previous        string
}

// GuardData 是 Guard 组装校验输入所需的只读数据。
type GuardData struct {
	Draft       string
	Chapter     ChapterBrief
	Ledger      string
	Warnings    string
	Constraints []string
}

// SharedState 是跨 Agent 共享的结构化事实。各节点按字段是否为零值决定
// 是否把对应信息注入自己的上下文，避免无关字段占用窗口。
type SharedState struct {
	// CurrentChapter 是 Writer 刚产出、等待 Guard 校验的正文内容（不含章节名）。
	// Guard 判定通过并写库后清空。
	CurrentChapter string
	// GuardFeedback 是最近一次不通过的理由与修改建议；仅在返工时存在。
	GuardFeedback string
	// GuardVerdict 是最近一次校验结论：通过 / 不通过；空表示尚未校验。
	GuardVerdict string
	// GuardExhausted 表示本章已连续达到校验次数上限，交由 Planner 分析处理。
	GuardExhausted bool
	// CompletedChapters 是本书已完成的章节数。
	CompletedChapters int
	// Progress 是叙述性关键进展摘要。
	Progress []string
}

// Empty 报告结构化共享状态是否完全没有可注入的信息。
func (s SharedState) Empty() bool {
	return s.CurrentChapter == "" && s.GuardFeedback == "" &&
		s.GuardVerdict == "" && !s.GuardExhausted &&
		s.CompletedChapters == 0 && len(s.Progress) == 0
}

// PendingRework 报告是否存在待返工正文：有修改意见就一定有 Writer 产出过正文。
func (s SharedState) PendingRework() bool {
	return s.CurrentChapter != "" && s.GuardFeedback != ""
}

// Reply 是节点返回给调度层与下一个节点的消息。下一个节点通过
// Input.Previous 拿到上一节点的 Content，实现显式 handoff 而不是共享上下文。
type Reply struct {
	From    string `json:"from"`
	Content string `json:"content"`
	Route   string `json:"route,omitempty"`
}

// Input 是一次节点调用的输入。
type Input struct {
	// Task 是用户需求原话。
	Task string
	// Prompt 是前端对当前节点提示词的覆盖；为空时使用内置提示词。
	Prompt string
	// Previous 是上一个节点的返回消息；首轮为 nil。
	Previous *Reply
}

// Result 是节点执行结果：当前节点产出的消息与下一个路由。
// 只有 Planner 的 Route 会被调度层直接采用，其余节点走固定边。
type Result struct {
	Message *llm.Message
	Route   string
}

// Agent 是一个自包含的写书节点。
type Agent interface {
	Name() string
	// Prompt 返回内置系统提示词。
	Prompt() string
	// Tools 返回本节点允许调用的工具名（权限由节点自己声明）。
	Tools() []string
	Run(ctx context.Context, in Input, env Env) (Result, error)
}

// Runtime 是节点可读取的共享运行态：书籍资料、结构化台账、章节游标与
// 各节点的结果钩子。它不包含任何 message 组装，避免把上下文合并到一起。
type Runtime interface {
	// ── 公共记忆与作品资料 ──
	BookID() string
	UserPrompt() string
	UserBackground() string
	Constraints() string
	SharedTask() string
	BriefSection() string
	HistorySummary() string
	BoardSummary() string
	CommonContext() string
	// BookInfo 返回数据库中的书籍信息与章节列表。
	BookInfo() string
	// ExistingCharacters 返回数据库中已有的人物档案，供 Architect 规划前核对。
	ExistingCharacters() string
	// SharedState 返回结构化的跨 Agent 共享事实，节点按需挑选字段注入。
	SharedState() SharedState
	SystemPrompt(agent, override string) string

	ApplyBookBrief(content string)
	RecordSharedContext(text string)

	ApplyArchitectPlan(content string) bool
	MarkPlanMissing()
	OutlineCount() int
	ChapterNumber() int
	CurrentChapterTitle() string
	RefreshCommonContext()

	// ── Writer 结果钩子 ──
	// SetPendingDraft 保存 Writer 产出的待校验正文；Writer 不直接写章节库。
	SetPendingDraft(content string)
	// PendingDraft 返回待校验正文。
	PendingDraft() string
	// CommitChapter 把通过校验的正文写入章节库，由 Guard 调用。
	CommitChapter(content string) bool
	OutputTruncated() bool
	NoteTruncatedOutput(name string)
	CurrentDraft() string
	MarkWriterMiss()
	MarkWriterSuccess()
	// WriterNudge 报告上一轮 Writer 是否未产出正文，供节点追加纠正指令。
	WriterNudge() bool

	// ── Guard 结果钩子 ──
	// SetGuardFeedback 保存本章校验不通过的理由与修改建议，供 Writer 返工时读取。
	SetGuardFeedback(text string)
	SetLastVerdict(verdict string)

	// ── 节点专属输入数据 ──
	PlannerData() PlannerData
	WriterData() WriterData
	GuardData() GuardData
	UserOutline(full bool) string
	WrittenChapters() int
	NextChapterOrder() int
	PipelineHas(name string) bool
}

// Env 是节点运行时使用的基础设施：模型调用、节点私有历史、工具执行与
// 共享运行态。每个节点只读写自己的历史，工具结果也只回填到自己的上下文。
type Env interface {
	Runtime
	// Chat 执行一次模型调用；toolNames 是本节点声明的工具。
	Chat(ctx context.Context, agent string, msgs []llm.Message, toolNames []string) (*llm.Message, error)
	// LoadHistory 读取本节点的私有消息历史。
	LoadHistory(ctx context.Context, agent string) ([]llm.Message, error)
	// AppendHistory 追加本节点的私有消息历史。
	AppendHistory(ctx context.Context, agent string, msgs ...llm.Message) error
	// ExecuteTool 执行本节点声明过的工具。
	ExecuteTool(ctx context.Context, agent, name string, args map[string]any) (string, error)
	// TakeRoute 读取并清空本节点本轮给出的路由目标。
	TakeRoute() string
	// AwaitingInput 报告本轮是否已向用户提问并暂停。
	AwaitingInput() bool
}

// ToolArgs 把模型的工具调用参数解析成 map。
func ToolArgs(tc llm.ToolCall) map[string]any {
	args := map[string]any{}
	if strings.TrimSpace(tc.Function.Arguments) == "" {
		return args
	}
	_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
	return args
}

// PreviousSection 把上一节点的返回渲染成上下文片段；没有时不注入。
func PreviousSection(prev *Reply) string {
	if prev == nil {
		return ""
	}
	content := strings.TrimSpace(prev.Content)
	if content == "" {
		return ""
	}
	return fmt.Sprintf("## 上一节点（%s）的返回\n\n%s", prev.From, backtickSafe(content))
}

// backtickSafe 去掉内容里的反引号，避免模型把上一节点输出误读成代码块。
func backtickSafe(s string) string {
	return strings.ReplaceAll(s, "```", "")
}

// Clip 按字符数截断文本，超出时追加省略号。
func Clip(text string, limit int) string {
	if limit <= 0 {
		return text
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit])) + "..."
}

// ──────────────────── 上下文预算 ────────────────────

const (
	charsPerToken         = 4
	messageOverheadTokens = 4
)

// EstimateMessageTokens 粗略估算一条消息的 token 数。
func EstimateMessageTokens(m llm.Message) int {
	chars := len(m.Content)
	for _, tc := range m.ToolCalls {
		chars += len(tc.Function.Name) + len(tc.Function.Arguments)
	}
	return chars/charsPerToken + messageOverheadTokens
}

// EstimateMessagesTokens 粗略估算整组消息的 token 数。
func EstimateMessagesTokens(messages []llm.Message) int {
	total := 0
	for _, m := range messages {
		total += EstimateMessageTokens(m)
	}
	return total
}

// TrimMessages 在超出 token 预算时丢弃最旧的历史消息。它始终保留首条
// system 消息，并且不会让截断后的序列以 role=tool 开头。
func TrimMessages(messages []llm.Message, maxTokens int) []llm.Message {
	if maxTokens <= 0 || len(messages) == 0 || EstimateMessagesTokens(messages) <= maxTokens {
		return messages
	}
	system := messages[0]
	rest := messages[1:]
	used := EstimateMessageTokens(system)
	start := len(rest)
	for i := len(rest) - 1; i >= 0; i-- {
		tokens := EstimateMessageTokens(rest[i])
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

// ──────────────────── 工具调用辅助 ────────────────────

// HasToolCall 报告消息里是否包含指定工具（仅限 names 中的工具）。
func HasToolCall(msg *llm.Message, names ...string) bool {
	if msg == nil {
		return false
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	for _, tc := range msg.ToolCalls {
		if wanted[tc.Function.Name] {
			return true
		}
	}
	return false
}

// SortStrings 返回排序后的副本，供节点生成稳定顺序的上下文。
func SortStrings(items []string) []string {
	out := append([]string(nil), items...)
	sort.Strings(out)
	return out
}
