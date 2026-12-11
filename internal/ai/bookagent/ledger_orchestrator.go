package bookagent

import (
	"fmt"
	"strings"
)

func (r *bookAgentRun) orchestratorState() string {
	chapter := r.chapterNumber()
	ch := r.currentChapter()
	draft := r.currentDraft()

	var sb strings.Builder
	fmt.Fprintf(&sb, "## 当前状态\n\n")
	fmt.Fprintf(&sb, "- 章节进度：已完成 %d/%d 章\n", r.completedChapters, len(r.outlineChapters))
	if r.brief != nil {
		sb.WriteString("- 需求拆解：已完成\n")
	} else {
		sb.WriteString("- 需求拆解：未完成\n")
	}
	fmt.Fprintf(&sb, "- 当前章节：第%d章《%s》\n", chapter, ch.Title)
	fmt.Fprintf(&sb, "- 本章出场角色：%d 个\n", len(r.castQueue))
	if draft == "" {
		sb.WriteString("- 本章正文：未产出\n")
	} else {
		sb.WriteString("- 本章正文：已产出\n")
	}
	if r.lastVerdict != "" {
		fmt.Fprintf(&sb, "- 最近 Guard 结论：%s\n", r.lastVerdict)
	}
	sb.WriteString("\n## 下一步建议\n")
	sb.WriteString(r.orchestratorHint())
	return sb.String()
}

func (r *bookAgentRun) orchestratorHint() string {
	switch {
	case r.brief == nil:
		return "尚未拆解用户需求：route({ \"target\": \"planner\" })。"
	case len(r.outlineChapters) == 0:
		return "尚未冻结全书章位：route({ \"target\": \"architect\" })。"
	case !r.hasMoreChapters():
		return "全部章节已完成：route({ \"target\": \"end\" })。"
	case r.currentDraft() == "":
		return "本章正文尚未产出：route({ \"target\": \"writer\" }) 渲染正文。"
	default:
		return "本章正文已产出：route({ \"target\": \"guard\" }) 校验一致性。"
	}
}
