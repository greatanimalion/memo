package node

import (
	"context"

	"memo/internal/ai/llm"
)

// Func 是 LangGraph 风格的节点函数：接收运行时上下文，执行本节点并返回模型消息。
type Func func(ctx context.Context, rt Runtime) (*llm.Message, error)

// Runtime 是节点函数可使用的写书运行态能力，由 bookagent 适配。
type Runtime interface {
	RunAgent(ctx context.Context, name string) (*llm.Message, error)

	MarkPlannerTried()
	ApplyBookBrief(content string)
	BriefContext() string
	RecordSharedContext(text string)

	ApplyArchitectPlan(content string)
	OutlineCount() int
	ChapterNumber() int
	CurrentChapterTitle() string
	RefreshCommonContext()

	HasToolCall(msg *llm.Message, names ...string) bool
	OutputTruncated() bool
	NoteTruncatedOutput(name string)
	AutoSaveWriter(content string)
	CurrentDraft() string
	MarkWriterMiss()
	MarkWriterSuccess()

	GuardVerdict(content string) string
	SetLastVerdict(verdict string)
	RecordIssues(content string)
}

// Spec 描述一个写书 Agent 节点。
type Spec struct {
	Name   string
	Prompt string
	Tools  []string
	Run    Func
}

// Allows 报告当前节点是否允许调用指定工具。
func (s Spec) Allows(tool string) bool {
	for _, name := range s.Tools {
		if name == tool {
			return true
		}
	}
	return false
}

var registry = map[string]Spec{
	Planner.Name:      Planner,
	Orchestrator.Name: Orchestrator,
	Architect.Name:    Architect,
	Writer.Name:       Writer,
	Guard.Name:        Guard,
}

// Get 返回指定节点配置。
func Get(name string) (Spec, bool) {
	spec, ok := registry[name]
	return spec, ok
}

// Prompt 返回指定节点的系统提示词；未知节点返回空字符串。
func Prompt(name string) string {
	return registry[name].Prompt
}

// ToolAllowed 报告指定节点是否允许调用工具。
func ToolAllowed(role, tool string) bool {
	spec, ok := registry[role]
	return ok && spec.Allows(tool)
}

// Names 返回所有已注册节点名。
func Names() []string {
	return []string{Planner.Name, Orchestrator.Name, Architect.Name, Writer.Name, Guard.Name}
}
