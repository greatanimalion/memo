package prompts

const (
	bookAgentCancelText = "任务已取消"
	bookAgentEnd        = "__end__"
	// 一次运行可能包含多个 Agent 节点与工具轮次：按每章约 5 次模型调用、
	// 10 次循环迭代估算，30 章需要约 300 次调用，因此上限留足余量。
	bookAgentMaxStepCount      = 400
	bookAgentMaxNodeExecutions = 800
	// 防死循环兜底：单章内同一节点最多执行次数，以及连续无进展轮次上限。
	bookAgentMaxNodeCallsPerChapter = 8
	bookAgentMaxStalledCalls        = 12
	// Writer 连续未产出正文的最大轮次：超过后直接结束本轮运行，
	// 避免 writer ↔ guard 互相兜底跳转直到节点调用上限。
	bookAgentMaxWriterMisses = 2
	// Writer 单章内连续只查询资料、不回正文的最大轮次。含写操作的轮次会重置计数。
	bookAgentMaxWriterToolRounds = 5
	// bookAgentMaxToolResultChars 限制单个工具结果进入上下文的长度。
	bookAgentMaxToolResultChars = 12_000
	// bookAgentMaxAgentActions 限制单个 Agent 记住的工具动作条数。
	bookAgentMaxAgentActions = 8
	// bookAgentMaxSharedContext 限制公共上下文的条数。
	bookAgentMaxSharedContext = 12
)

// bookAgentRouteTransitions 限定显式 route 的合法跳转，防止模型在节点之间
// 互相跳转形成死循环；end 永远允许。
var bookAgentRouteTransitions = map[string]map[string]bool{
	"orchestrator": {"planner": true, "architect": true, "writer": true, "guard": true},
	"planner":      {"architect": true, "orchestrator": true},
	"architect":    {"orchestrator": true, "writer": true},
	"writer":       {"guard": true},
	"guard":        {"orchestrator": true, "writer": true},
}

func bookAgentRouteAllowed(from, to string) bool {
	if to == "end" {
		return true
	}
	return bookAgentRouteTransitions[from][to]
}

const (
	CancelText             = bookAgentCancelText
	End                    = bookAgentEnd
	MaxStepCount           = bookAgentMaxStepCount
	MaxNodeExecutions      = bookAgentMaxNodeExecutions
	MaxNodeCallsPerChapter = bookAgentMaxNodeCallsPerChapter
	MaxStalledCalls        = bookAgentMaxStalledCalls
	MaxWriterMisses        = bookAgentMaxWriterMisses
	MaxWriterToolRounds    = bookAgentMaxWriterToolRounds
	MaxToolResultChars     = bookAgentMaxToolResultChars
	MaxAgentActions        = bookAgentMaxAgentActions
	MaxSharedContext       = bookAgentMaxSharedContext
)

// RouteAllowed 报告显式 route 是否允许从 from 跳到 to。
func RouteAllowed(from, to string) bool {
	return bookAgentRouteAllowed(from, to)
}
