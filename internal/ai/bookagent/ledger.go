package bookagent

import (
	"strings"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
)

const (
	// bookAgentMaxCastPerChapter 限制单章主要角色的激活数量。
	bookAgentMaxCastPerChapter = 4
	// bookAgentForeshadowGrace 是伏笔允许提前埋设的章节窗口。
	bookAgentForeshadowGrace = 3
)

// applyArchitectPlan 应用 Architect 的结构化计划，刷新大纲、角色档案与章节游标。
func (r *bookAgentRun) applyArchitectPlan(content string) {
	plan, chapters := domain.ParseArchitectPlan(content)
	if len(chapters) > 0 {
		// 用户明确要求章节数时，按约束截断，避免模型自行扩写。
		if r.constraints.Chapters > 0 && len(chapters) > r.constraints.Chapters {
			chapters = chapters[:r.constraints.Chapters]
		}
		r.outlineChapters = chapters
		r.completedChapters = 0
	} else if len(r.outlineChapters) == 0 {
		r.outlineChapters = []domain.OutlineChapter{{Title: "第1章"}}
		r.completedChapters = 0
	}

	profiles := map[string]domain.ArchitectCharacter{}
	for _, c := range plan.Characters {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if c.Importance == "" {
			c.Importance = store.CharacterImportanceMain
		}
		n := c
		n.Name = name
		profiles[name] = n
	}
	r.characterProfiles = profiles

	r.resetChapterState()
	if r.board != nil {
		r.board.Plan = content
		r.persistBoard()
	}
}
