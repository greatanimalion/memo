package bookagent

import (
	"fmt"
	"strings"
)

func (r *bookAgentRun) buildWriterInput() string {
	ch := r.currentChapter()
	chapter := r.chapterNumber()

	if r.reworkPending && r.currentDraft() != "" {
		return "## 待修订正文\n\n" + r.currentDraft() +
			"\n\n## 需要修正的一致性问题\n\n" + r.issuesText() +
			"\n\n请根据以上问题修订本章正文后调用 route 切换到 guard。"
	}

	var sb strings.Builder
	if brief := r.briefWriterContext(); brief != "" {
		sb.WriteString("## 写作任务书\n\n")
		sb.WriteString(brief)
		sb.WriteString("\n\n")
	}
	// 用户手写的大纲优先于 Architect 自动生成的章节规划。
	if outline := r.userOutlineContext(false); outline != "" {
		sb.WriteString("## 用户既定大纲（必须遵守，优先级高于自动规划）\n\n")
		sb.WriteString(outline)
		sb.WriteString("\n\n")
	}
	if r.board != nil && r.board.Plan != "" {
		plan := r.board.Plan
		if len([]rune(plan)) > 4000 {
			plan = string([]rune(plan)[:4000]) + "..."
		}
		fmt.Fprintf(&sb, "## 全书大纲\n\n%s\n\n", plan)
	}

	fmt.Fprintf(&sb, "## 本章章纲（第%d章）\n\n", chapter)
	fmt.Fprintf(&sb, "- 标题：%s\n", ch.Title)
	if ch.Summary != "" {
		fmt.Fprintf(&sb, "- 核心事件：%s\n", ch.Summary)
	}
	if len(ch.Characters) > 0 {
		fmt.Fprintf(&sb, "- 出场角色：%s\n", strings.Join(ch.Characters, "、"))
	}
	if len(ch.Slots) > 0 {
		fmt.Fprintf(&sb, "- 功能槽位：%s\n", strings.Join(ch.Slots, "；"))
	}
	if ch.Location != "" {
		fmt.Fprintf(&sb, "- 地点：%s\n", ch.Location)
	}
	if ch.NarrativeTime != "" {
		fmt.Fprintf(&sb, "- 叙事时间：%s\n", ch.NarrativeTime)
	}
	if r.constraints.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 目标字数：约 %d 字（必须控制在 ±15%% 内）\n", r.constraints.WordsPerChapter)
	}
	if ch.Foreshadow != "" {
		fmt.Fprintf(&sb, "- 本章伏笔：%s\n", ch.Foreshadow)
	}
	if ch.ResolveForeshadow != "" {
		fmt.Fprintf(&sb, "- 本章回收：%s\n", ch.ResolveForeshadow)
	}

	// 角色 Agent 已移除：直接把本章出场角色档案注入 Writer，
	// 由 Writer 在写作中维护角色状态（必要时调用 update_character）。
	if cast := r.writerCastContext(); cast != "" {
		sb.WriteString("\n## 本章出场角色档案\n\n")
		sb.WriteString(cast)
		sb.WriteString("\n")
	} else {
		sb.WriteString("\n## 本章出场角色档案\n\n本章没有配置出场角色，请严格依据台账状态与章纲渲染。\n")
	}

	if summary := r.ledgerSummary(); summary != "" {
		sb.WriteString("\n## 结构台账\n\n")
		sb.WriteString(summary)
		sb.WriteString("\n")
	}
	if previous := r.previousChapterContext(); previous != "" {
		sb.WriteString("\n")
		sb.WriteString(previous)
		sb.WriteString("\n")
	}
	sb.WriteString("\n只输出本章正文（Markdown），不要输出其它章节，也不要输出调度/说明文字。")
	if r.constraints.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "本章严格控制在约 %d 字（±15%%）以内，不要扩写。", r.constraints.WordsPerChapter)
	}
	sb.WriteString("完成后调用 route 切换到 guard。")
	if r.currentDraft() != "" {
		sb.WriteString("\n\n【状态】本章正文已保存到数据库，切勿再次调用 get_chapter/get_book_info 读取本章或重复写作，请直接调用 route 切换到 guard。")
	}
	return sb.String()
}

func (r *bookAgentRun) buildGuardInput() string {
	draft := r.currentDraft()
	if draft == "" {
		draft = r.handoff.Output
	}
	ch := r.currentChapter()

	var sb strings.Builder
	fmt.Fprintf(&sb, "## 待校验正文（第%d章《%s》）\n\n%s\n\n", r.chapterNumber(), ch.Title, draft)
	sb.WriteString("## 本章章纲\n\n")
	if ch.Summary != "" {
		fmt.Fprintf(&sb, "- 核心事件：%s\n", ch.Summary)
	}
	if len(ch.Characters) > 0 {
		fmt.Fprintf(&sb, "- 出场角色：%s\n", strings.Join(ch.Characters, "、"))
	}
	if ch.Location != "" {
		fmt.Fprintf(&sb, "- 地点：%s\n", ch.Location)
	}
	if summary := r.ledgerSummary(); summary != "" {
		sb.WriteString("\n## 结构台账\n\n")
		sb.WriteString(summary)
		sb.WriteString("\n")
	}
	if r.brief != nil && len(r.brief.Constraints) > 0 {
		// 字数类约束与 Guard 无关，过滤掉，避免它按篇幅判定不通过。
		filtered := make([]string, 0, len(r.brief.Constraints))
		for _, item := range r.brief.Constraints {
			trimmed := strings.TrimSpace(item)
			if trimmed == "" {
				continue
			}
			if strings.Contains(trimmed, "字数") ||
				(strings.Contains(trimmed, "每章") && strings.Contains(trimmed, "字")) ||
				(strings.Contains(trimmed, "每张") && strings.Contains(trimmed, "字")) {
				continue
			}
			filtered = append(filtered, trimmed)
		}
		if len(filtered) > 0 {
			sb.WriteString("\n## 需求硬性约束\n")
			for _, item := range filtered {
				fmt.Fprintf(&sb, "- %s\n", item)
			}
		}
	}
	sb.WriteString("\n## 连续性与伏笔预警\n\n")
	sb.WriteString(r.guardWarnings())
	sb.WriteString("\n")
	sb.WriteString("\n请检查正文与台账是否一致，输出报告和结论标记。完成后调用 route 切换到 orchestrator。")
	return sb.String()
}
