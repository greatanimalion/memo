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

func (e nodeEnv) SharedState() node.SharedState {
	r := e.run
	state := node.SharedState{
		GuardVerdict:      r.lastVerdict,
		GuardExhausted:    r.guardExhausted,
		CompletedChapters: r.chapterOffset + r.completedChapters,
		Progress:          append([]string(nil), r.sharedContext...),
	}
	// CurrentChapter 是 Writer 刚产出、尚未通过校验的正文内容：
	// Guard 通过并写库后由 CommitChapter 清空。
	if strings.TrimSpace(r.pendingDraft) != "" {
		state.CurrentChapter = r.pendingDraft
	}
	if r.reworkPending {
		state.GuardFeedback = r.guardFeedback
	}
	return state
}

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

func (e nodeEnv) SetPendingDraft(content string) { e.run.pendingDraft = content }

func (e nodeEnv) PendingDraft() string { return e.run.pendingDraft }

// CommitChapter 由 Guard 在判定通过后调用：把待校验正文写入章节库。
func (e nodeEnv) CommitChapter(content string) bool {
	if !e.run.autoSaveWriter(content) {
		return false
	}
	e.run.pendingDraft = ""
	return true
}

func (e nodeEnv) OutputTruncated() bool { return e.run.outputTruncated }

func (e nodeEnv) NoteTruncatedOutput(name string) { e.run.noteTruncatedOutput(name) }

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

func (e nodeEnv) SetGuardFeedback(text string) { e.run.guardFeedback = text }

func (e nodeEnv) SetLastVerdict(verdict string) { e.run.lastVerdict = verdict }

func (e nodeEnv) PlannerData() node.PlannerData { return e.run.plannerData() }

func (e nodeEnv) WriterData() node.WriterData { return e.run.writerData() }

func (e nodeEnv) GuardData() node.GuardData { return e.run.guardData() }

func (e nodeEnv) UserOutline(full bool) string { return e.run.userOutlineContext(full) }

func (e nodeEnv) WrittenChapters() int { return e.run.chapterOffset + e.run.completedChapters }

func (e nodeEnv) NextChapterOrder() int { return e.run.nextChapterOrder() }

func (e nodeEnv) PipelineHas(name string) bool { return e.run.pipelineHas(name) }
