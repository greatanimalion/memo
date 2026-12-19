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
	// bookAgentMaxToolResultChars 限制单个工具结果进入上下文的长度。
	bookAgentMaxToolResultChars = 12_000
	// bookAgentMaxAgentActions 限制单个 Agent 记住的工具动作条数。
	bookAgentMaxAgentActions = 8
	// bookAgentMaxSharedContext 限制公共上下文的条数。
	bookAgentMaxSharedContext = 12
	// bookAgentMaxGuardAttempts 是单章允许的 Guard 校验次数：连续不通过达到
	// 该次数后保留当前版本并交给 Planner，避免 writer ↔ guard 死循环。
	bookAgentMaxGuardAttempts = 3
)

const (
	CancelText             = bookAgentCancelText
	End                    = bookAgentEnd
	MaxStepCount           = bookAgentMaxStepCount
	MaxNodeExecutions      = bookAgentMaxNodeExecutions
	MaxNodeCallsPerChapter = bookAgentMaxNodeCallsPerChapter
	MaxStalledCalls        = bookAgentMaxStalledCalls
	MaxWriterMisses        = bookAgentMaxWriterMisses
	MaxToolResultChars     = bookAgentMaxToolResultChars
	MaxAgentActions        = bookAgentMaxAgentActions
	MaxSharedContext       = bookAgentMaxSharedContext
	MaxGuardAttempts       = bookAgentMaxGuardAttempts
)
