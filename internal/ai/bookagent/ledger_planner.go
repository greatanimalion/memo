package bookagent

import "memo/internal/ai/bookagent/node"

// plannerData 收集 Planner 渲染「当前状态 + 下一步建议」所需的只读数据。
func (r *bookAgentRun) plannerData() node.PlannerData {
	return node.PlannerData{
		BriefReady:        r.brief != nil,
		WorkType:          r.workTypeLabel(),
		Pipeline:          r.pipeline,
		Completed:         r.completedChapters,
		Total:             r.totalChapters(),
		HasOutline:        r.hasMoreChapters(),
		ChapterNumber:     r.chapterNumber(),
		ChapterTitle:      r.currentChapter().Title,
		HasDraft:          r.currentDraft() != "",
		LastVerdict:       r.lastVerdict,
		PlanMissing:       r.planMissing,
		PlanIssue:         r.planIssue,
		SkipArchitect:     r.skipArchitect(),
		PipelineHasWriter: r.pipelineHas("writer"),
		Finished:          r.planFinished(),
	}
}
