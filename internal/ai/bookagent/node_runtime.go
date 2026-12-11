package bookagent

import (
	"context"

	"memo/internal/ai/llm"
)

type nodeRuntime struct {
	run *bookAgentRun
}

func (rt nodeRuntime) RunAgent(ctx context.Context, name string) (*llm.Message, error) {
	rt.run.currentAgent = name
	return rt.run.runAgent(ctx, name)
}

func (rt nodeRuntime) MarkPlannerTried() { rt.run.plannerTried = true }

func (rt nodeRuntime) ApplyBookBrief(content string) { rt.run.applyBookBrief(content) }

func (rt nodeRuntime) BriefContext() string { return rt.run.briefContext() }

func (rt nodeRuntime) RecordSharedContext(text string) { rt.run.recordSharedContext(text) }

func (rt nodeRuntime) ApplyArchitectPlan(content string) { rt.run.applyArchitectPlan(content) }

func (rt nodeRuntime) OutlineCount() int { return len(rt.run.outlineChapters) }

func (rt nodeRuntime) ChapterNumber() int { return rt.run.chapterNumber() }

func (rt nodeRuntime) CurrentChapterTitle() string { return rt.run.currentChapter().Title }

func (rt nodeRuntime) RefreshCommonContext() { rt.run.refreshCommonContext() }

func (rt nodeRuntime) HasToolCall(msg *llm.Message, names ...string) bool {
	return rt.run.hasToolCall(msg, names...)
}

func (rt nodeRuntime) OutputTruncated() bool { return rt.run.outputTruncated }

func (rt nodeRuntime) NoteTruncatedOutput(name string) { rt.run.noteTruncatedOutput(name) }

func (rt nodeRuntime) AutoSaveWriter(content string) { rt.run.autoSaveWriter(content) }

func (rt nodeRuntime) CurrentDraft() string { return rt.run.currentDraft() }

func (rt nodeRuntime) MarkWriterMiss() {
	rt.run.writerMisses++
	rt.run.writerNudge = true
}

func (rt nodeRuntime) MarkWriterSuccess() {
	rt.run.writerMisses = 0
	rt.run.writerNudge = false
}

func (rt nodeRuntime) GuardVerdict(content string) string { return rt.run.guardVerdict(content) }

func (rt nodeRuntime) SetLastVerdict(verdict string) { rt.run.lastVerdict = verdict }

func (rt nodeRuntime) RecordIssues(content string) { rt.run.recordIssues(content) }
