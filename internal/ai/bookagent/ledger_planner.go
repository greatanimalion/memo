package bookagent

import (
	"fmt"
	"strings"
)

// plannerState 渲染 Planner 每轮需要的当前进度与下一步建议。
// Planner 是流程中枢：首轮拆解需求，之后每轮核对完成度并选择分支。
func (r *bookAgentRun) plannerState() string {
	var sb strings.Builder
	sb.WriteString("## 当前状态\n\n")
	if r.brief == nil {
		sb.WriteString("- 任务书：未拆解（本轮先拆解用户需求并输出任务书 JSON）\n")
	} else {
		sb.WriteString("- 任务书：已拆解")
		fmt.Fprintf(&sb, "（%s）", r.workTypeLabel())
		if len(r.pipeline) > 0 {
			fmt.Fprintf(&sb, "，编排：%s", strings.Join(r.pipeline, " → "))
		}
		sb.WriteString("\n")
	}
	if total := r.totalChapters(); total > 0 {
		fmt.Fprintf(&sb, "- 章节进度：已完成 %d/%d 章\n", r.completedChapters, total)
	} else {
		fmt.Fprintf(&sb, "- 章节进度：已完成 %d 章\n", r.completedChapters)
	}
	if r.hasMoreChapters() {
		fmt.Fprintf(&sb, "- 当前章节：第%d章《%s》（章纲已就绪）\n", r.chapterNumber(), r.currentChapter().Title)
	} else {
		sb.WriteString("- 当前章节：没有可用的章纲\n")
	}
	if r.currentDraft() == "" {
		sb.WriteString("- 本章正文：未产出\n")
	} else {
		sb.WriteString("- 本章正文：已产出\n")
	}
	if r.lastVerdict != "" {
		fmt.Fprintf(&sb, "- 最近 Guard 结论：%s\n", r.lastVerdict)
	}

	sb.WriteString("\n## 下一步建议\n")
	sb.WriteString(r.plannerHint())
	return sb.String()
}

// plannerHint 按当前状态给出唯一正确的下一步，避免模型在节点间乱跳。
func (r *bookAgentRun) plannerHint() string {
	switch {
	case r.brief == nil:
		return "尚未拆解用户需求：先输出任务书 JSON，再 route 到第一个执行节点。"
	case r.planFinished():
		return "任务书要求的章节已全部完成：route({ \"target\": \"end\" })。"
	case len(r.pipeline) > 0 && !r.pipelineHas("writer"):
		return "本轮只做架构规划：architect 完成后 route({ \"target\": \"end\" })。"
	case !r.hasMoreChapters():
		if r.skipArchitect() {
			return "本章无需章纲规划：route({ \"target\": \"writer\" }) 开始写作。"
		}
		return "当前章没有可用章纲：route({ \"target\": \"architect\" })，只规划这一章。"
	case r.currentDraft() == "":
		return "本章章纲已就绪、正文未产出：route({ \"target\": \"writer\" })。"
	default:
		return "本章正文已产出但尚未校验：交给 Guard 校验。"
	}
}
