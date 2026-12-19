package bookagent

import (
	"strings"

	"memo/internal/ai/bookagent/node"
)

// writerData 收集 Writer 组装写作输入所需的只读数据；输入文本由
// node/writer 自己渲染。
func (r *bookAgentRun) writerData() node.WriterData {
	plan := ""
	if r.board != nil {
		plan = r.board.Plan
	}
	return node.WriterData{
		Reworking:       r.reworkPending,
		Draft:           r.pendingOrCurrentDraft(),
		Issues:          r.guardFeedback,
		Brief:           r.briefWriterContext(),
		UserOutline:     r.userOutlineContext(false),
		BookPlan:        plan,
		Chapter:         r.chapterBrief(),
		WordsPerChapter: r.constraints.WordsPerChapter,
		Cast:            r.writerCastContext(),
		Ledger:          r.ledgerSummary(),
		Previous:        r.previousChapterContext(),
	}
}

// guardData 收集 Guard 组装校验输入所需的只读数据；约束过滤与文本渲染
// 由 node/guard 自己完成。
func (r *bookAgentRun) guardData() node.GuardData {
	constraints := []string(nil)
	if r.brief != nil {
		constraints = r.brief.Constraints
	}
	return node.GuardData{
		Draft:       r.pendingOrCurrentDraft(),
		Chapter:     r.chapterBrief(),
		Ledger:      r.ledgerSummary(),
		Warnings:    r.guardWarnings(),
		Constraints: constraints,
	}
}

// pendingOrCurrentDraft 返回待校验正文：优先 Writer 刚产出、尚未落库的正文，
// 没有时回退到数据库中本章已保存的正文。
func (r *bookAgentRun) pendingOrCurrentDraft() string {
	if strings.TrimSpace(r.pendingDraft) != "" {
		return r.pendingDraft
	}
	return r.currentDraft()
}

// chapterBrief 把当前章纲转换成节点可以直接渲染的数据。
func (r *bookAgentRun) chapterBrief() node.ChapterBrief {
	ch := r.currentChapter()
	return node.ChapterBrief{
		Order:             r.chapterNumber(),
		Title:             ch.Title,
		Summary:           ch.Summary,
		Characters:        ch.Characters,
		Slots:             ch.Slots,
		Location:          ch.Location,
		NarrativeTime:     ch.NarrativeTime,
		Foreshadow:        ch.Foreshadow,
		ResolveForeshadow: ch.ResolveForeshadow,
	}
}
