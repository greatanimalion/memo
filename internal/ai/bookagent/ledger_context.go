package bookagent

import (
	"fmt"
	"sort"
	"strings"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
)

// 角色 Agent 移除后，Writer 依据这份档案维持人物一致性。
func (r *bookAgentRun) writerCastContext() string {
	ids := make([]string, 0, len(r.castQueue)+len(r.chapterBitPlayers))
	seen := map[string]bool{}
	for _, member := range r.castQueue {
		if member.CharacterID != "" && !seen[member.CharacterID] {
			seen[member.CharacterID] = true
			ids = append(ids, member.CharacterID)
		}
	}
	// 功能槽位生成的临时配角也要提供档案，避免 Writer 自行编造人设。
	for _, id := range r.chapterBitPlayers {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, id := range ids {
		c, err := store.GetStoryCharacterByID(id)
		if err != nil || c == nil {
			continue
		}
		fmt.Fprintf(&sb, "### %s（%s）\n", c.Name, characterImportanceText(c.Importance))
		if profile := storyCharacterProfileText(c); profile != "" {
			sb.WriteString(profile + "\n")
		}
		if status := strings.TrimSpace(c.Status); status != "" {
			sb.WriteString("当前状态：" + status + "\n")
		}
		if stage := latestCharacterStageText(c.ID); stage != "" {
			sb.WriteString("最新阶段：" + stage + "\n")
		}
		sb.WriteString("\n")
	}
	return strings.TrimSpace(sb.String())
}

// ledgerSummary 把本章相关的台账状态渲染为紧凑上下文。
func (r *bookAgentRun) ledgerSummary() string {
	chapter := r.chapterNumber()
	ch := r.currentChapter()
	var sb strings.Builder

	if clock, err := store.GetStoryClock(r.bookID); err == nil && clock != nil {
		fmt.Fprintf(&sb, "- 叙事指针：第%d章 %s\n", clock.CurrentChapter, clock.NarrativeTime)
	}

	names := domain.TrimList(ch.Characters)
	for _, id := range r.chapterBitPlayers {
		if c, _ := store.GetStoryCharacterByID(id); c != nil {
			names = append(names, c.Name)
		}
	}
	if len(names) > 0 {
		sb.WriteString("### 本章角色当前状态\n")
		seen := map[string]bool{}
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			c, err := store.GetStoryCharacterByName(r.bookID, name)
			if err != nil || c == nil {
				continue
			}
			sb.WriteString(r.describeCharacter(c, chapter))
		}
	}

	if ch.Location != "" {
		sb.WriteString("### 本章地点状态\n")
		sb.WriteString(r.describeLocations(ch.Location))
	}

	if fs, err := store.ListOpenForeshadows(r.bookID); err == nil && len(fs) > 0 {
		sb.WriteString("### 未回收伏笔\n")
		for _, f := range fs {
			fmt.Fprintf(&sb, "- [第%d章埋设] %s（计划第%d章前回收）\n",
				f.PlantedChapter, f.Description, f.PlannedResolveChapter)
		}
	}
	return strings.TrimSpace(sb.String())
}

// storyCharacterProfileText 汇总用户在人物表填写的分散档案字段。
func storyCharacterProfileText(c *store.StoryCharacter) string {
	if c == nil {
		return ""
	}
	entries := []struct{ label, value string }{
		{"定位", c.Role},
		{"性别", c.Gender},
		{"年龄", c.Age},
		{"外貌", c.Appearance},
		{"性格", c.Personality},
		{"背景", c.Background},
		{"目标", c.Goal},
	}
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		if v := strings.TrimSpace(e.value); v != "" {
			parts = append(parts, e.label+"："+clipText(v, 120))
		}
	}
	return strings.Join(parts, "；")
}

// latestCharacterStageText 取最新一个阶段的档案摘要（阶段由人物信息变更自动生成）。
func latestCharacterStageText(characterID string) string {
	stages, err := store.ListCharacterStages(characterID)
	if err != nil || len(stages) == 0 {
		return ""
	}
	s := stages[len(stages)-1]
	entries := []struct{ label, value string }{
		{"定位", s.Role},
		{"年龄", s.Age},
		{"外貌", s.Appearance},
		{"性格", s.Personality},
		{"背景", s.Background},
		{"简介", s.Profile},
	}
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		if v := strings.TrimSpace(e.value); v != "" {
			parts = append(parts, e.label+"："+clipText(v, 120))
		}
	}
	return strings.Join(parts, "；")
}

func (r *bookAgentRun) describeCharacter(c *store.StoryCharacter, chapter int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "- %s（%s，%s）\n", c.Name, c.Importance, c.Status)
	if strings.TrimSpace(c.Profile) != "" {
		fmt.Fprintf(&sb, "  - 基础档案：%s\n", clipText(strings.TrimSpace(c.Profile), 400))
	}
	proj, err := store.ProjectCharacterState(c.ID, chapter)
	if err != nil || proj == nil {
		return sb.String()
	}
	if len(proj.Fields) > 0 {
		keys := make([]string, 0, len(proj.Fields))
		for k := range proj.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+proj.Fields[k])
		}
		fmt.Fprintf(&sb, "  - 当前状态：%s\n", strings.Join(parts, "；"))
	}
	if len(proj.Events) > 0 {
		start := len(proj.Events) - 2
		if start < 0 {
			start = 0
		}
		for _, e := range proj.Events[start:] {
			fmt.Fprintf(&sb, "  - 变化：[第%d章] %s：%s → %s（%s）\n",
				e.Chapter, e.Field, e.OldValue, e.NewValue, e.Reason)
		}
	}
	return sb.String()
}

func (r *bookAgentRun) describeLocations(raw string) string {
	var sb strings.Builder
	for _, name := range domain.SplitLocations(raw) {
		loc, err := store.GetStoryLocationByName(r.bookID, name)
		if err != nil || loc == nil {
			fmt.Fprintf(&sb, "- %s：台账暂无记录\n", name)
			continue
		}
		proj, err := store.ProjectLocationState(loc.ID, r.chapterNumber())
		if err != nil || proj == nil {
			fmt.Fprintf(&sb, "- %s：暂无状态记录\n", name)
			continue
		}
		state := proj.State
		if strings.TrimSpace(state) == "" {
			state = "暂无状态记录"
		}
		fmt.Fprintf(&sb, "- %s：%s\n", name, clipText(state, 300))
	}
	return sb.String()
}

// guardWarnings 把确定性检查结果交给 Guard，避免完全依赖模型判断。
func (r *bookAgentRun) guardWarnings() string {
	chapter := r.chapterNumber()
	var warnings []string
	open, err := store.ListOpenForeshadows(r.bookID)
	if err == nil {
		for _, f := range open {
			if f.PlannedResolveChapter <= 0 {
				continue
			}
			overdue := chapter - f.PlannedResolveChapter
			if overdue <= 0 {
				continue
			}
			text := fmt.Sprintf("伏笔「%s」自第%d章埋设，计划第%d章前回收，当前已超期 %d 章",
				f.Description, f.PlantedChapter, f.PlannedResolveChapter, overdue)
			warnings = append(warnings, text)
			if overdue >= bookAgentForeshadowGrace {
				r.recordIssueText(text)
			}
		}
	}
	if len(warnings) == 0 {
		return "暂无预警。"
	}
	return strings.Join(warnings, "\n")
}

// ──────────────────── 定稿写回 ────────────────────

// finalizeCurrentChapter 只在 Guard 通过后调用：把定稿版本写回台账。
