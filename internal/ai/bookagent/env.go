package bookagent

import (
	"context"
	"strings"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/llm"
)

// nodeEnv 把写书运行态适配成节点契约 node.Env：节点只通过它读取共享事实、
// 调用模型、读写自己的私有历史并执行自己声明的工具。
type nodeEnv struct {
	run *bookAgentRun
}

func (e nodeEnv) Chat(ctx context.Context, agent string, msgs []llm.Message, tools []string) (*llm.Message, error) {
	return e.run.chat(ctx, agent, msgs, tools)
}

func (e nodeEnv) LoadHistory(ctx context.Context, agent string) ([]llm.Message, error) {
	return e.run.loadAgentHistory(ctx, agent)
}

func (e nodeEnv) AppendHistory(ctx context.Context, agent string, msgs ...llm.Message) error {
	return e.run.appendAgentHistory(ctx, agent, msgs...)
}

func (e nodeEnv) ExecuteTool(ctx context.Context, agent, name string, args map[string]any) (string, error) {
	return e.run.executeTool(ctx, agent, name, args)
}

func (e nodeEnv) TakeRoute() string { return e.run.takePendingRoute() }

func (e nodeEnv) AwaitingInput() bool { return e.run.awaitingInput }

// ──────────────────── 共享运行态 ────────────────────

func (e nodeEnv) BookID() string { return e.run.bookID }

func (e nodeEnv) UserPrompt() string { return e.run.prompt }

func (e nodeEnv) UserBackground() string { return e.run.userBackgroundContext() }

func (e nodeEnv) Constraints() string { return e.run.constraints.Text() }

func (e nodeEnv) SharedTask() string { return e.run.sharedTaskContext() }

func (e nodeEnv) BriefSection() string { return e.run.briefContext() }

func (e nodeEnv) HistorySummary() string { return e.run.historySummary }

func (e nodeEnv) BoardSummary() string { return e.run.boardSummary() }

func (e nodeEnv) CommonContext() string { return e.run.commonContext }

func (e nodeEnv) BookInfo() string { return e.run.buildBookInfo() }

func (e nodeEnv) ExistingCharacters() string {
	return e.run.characterProfilesText("", 30, true)
}

func (e nodeEnv) SharedContext() []string { return e.run.sharedContext }

func (e nodeEnv) SystemPrompt(agent, override string) string {
	if custom := strings.TrimSpace(override); custom != "" {
		return custom
	}
	if a, ok := e.run.agentSet[agent]; ok {
		return a.Prompt()
	}
	return ""
}

func (e nodeEnv) ApplyBookBrief(content string) { e.run.applyBookBrief(content) }

func (e nodeEnv) RecordSharedContext(text string) { e.run.recordSharedContext(text) }

func (e nodeEnv) ApplyArchitectPlan(content string) bool { return e.run.applyArchitectPlan(content) }

func (e nodeEnv) MarkPlanMissing() { e.run.markPlanMissing() }

func (e nodeEnv) OutlineCount() int { return len(e.run.outlineChapters) }

func (e nodeEnv) ChapterNumber() int { return e.run.chapterNumber() }

func (e nodeEnv) CurrentChapterTitle() string { return e.run.currentChapter().Title }

func (e nodeEnv) RefreshCommonContext() { e.run.refreshCommonContext() }

func (e nodeEnv) HasToolCall(msg *llm.Message, names ...string) bool {
	return node.HasToolCall(msg, names...)
}

func (e nodeEnv) OutputTruncated() bool { return e.run.outputTruncated }

func (e nodeEnv) NoteTruncatedOutput(name string) { e.run.noteTruncatedOutput(name) }

func (e nodeEnv) AutoSaveWriter(content string) { e.run.autoSaveWriter(content) }

func (e nodeEnv) CurrentDraft() string { return e.run.currentDraft() }

func (e nodeEnv) MarkWriterMiss() {
	e.run.writerMisses++
	e.run.writerNudge = true
}

func (e nodeEnv) MarkWriterSuccess() {
	e.run.writerMisses = 0
	e.run.writerNudge = false
}

func (e nodeEnv) WriterNudge() bool { return e.run.writerNudge }

func (e nodeEnv) GuardVerdict(content string) string { return e.run.guardVerdict(content) }

func (e nodeEnv) SetLastVerdict(verdict string) { e.run.lastVerdict = verdict }

func (e nodeEnv) RecordIssues(content string) { e.run.recordIssues(content) }

func (e nodeEnv) PlannerData() node.PlannerData { return e.run.plannerData() }

func (e nodeEnv) WriterData() node.WriterData { return e.run.writerData() }

func (e nodeEnv) GuardData() node.GuardData { return e.run.guardData() }

func (e nodeEnv) UserOutline(full bool) string { return e.run.userOutlineContext(full) }

func (e nodeEnv) WrittenChapters() int { return e.run.chapterOffset + e.run.completedChapters }

func (e nodeEnv) NextChapterOrder() int { return e.run.nextChapterOrder() }

func (e nodeEnv) PipelineHas(name string) bool { return e.run.pipelineHas(name) }
