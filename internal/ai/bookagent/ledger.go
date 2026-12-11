package bookagent

import (
	"fmt"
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
// 运行中 Architect 可能被多次调用（每次只规划当前一章），新章纲接在已完成
// 章节之后，章节游标保持不变。
func (r *bookAgentRun) applyArchitectPlan(content string) {
	plan, chapters := domain.ParseArchitectPlan(content)
	if len(chapters) > 0 {
		// 先把章纲序号对齐到全书绝对序号，再做章节数截断。
		chapters = r.alignOutlineOrders(chapters)
		// 用户明确要求章节数时，按约束截断，避免模型自行扩写。
		if r.constraints.Chapters > 0 && len(chapters) > r.constraints.Chapters {
			chapters = chapters[:r.constraints.Chapters]
		}
		r.outlineChapters = r.mergePlannedChapters(chapters)
	} else if !r.hasMoreChapters() {
		// 兜底单章同样从「已有章节数 + 本次已写章节数 + 1」开始，
		// 避免续写时又写成第 1 章。
		order := r.nextChapterOrder()
		r.outlineChapters = r.mergePlannedChapters([]domain.OutlineChapter{
			{Order: int64(order), Title: fmt.Sprintf("第%d章", order)},
		})
	}

	// 角色档案按名字合并：后续轮次的 Architect 可能只给本章新增角色，
	// 不能把之前几轮的角色设定清空。
	if len(plan.Characters) > 0 {
		if r.characterProfiles == nil {
			r.characterProfiles = map[string]domain.ArchitectCharacter{}
		}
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
			r.characterProfiles[name] = n
		}
	}

	r.resetChapterState()
	r.architectPlanOrder = r.chapterNumber()
	if r.board != nil {
		r.board.Plan = content
		r.persistBoard()
	}
	r.recordCreativeSettings(plan)
}

// recordCreativeSettings 把 Architect 决定的创作设定写入本次任务的公共记忆，
// 供 Writer / Guard 在后续章节直接复用（Planner 不再决定这些内容）。
func (r *bookAgentRun) recordCreativeSettings(plan domain.ArchitectPlan) {
	items := make([]string, 0, 5)
	if v := strings.TrimSpace(plan.Structure); v != "" {
		items = append(items, "结构："+v)
	}
	if v := strings.TrimSpace(plan.Style); v != "" {
		items = append(items, "文风："+v)
	}
	if v := strings.TrimSpace(plan.POV); v != "" {
		items = append(items, "叙事视角："+v)
	}
	if v := strings.TrimSpace(plan.CoreConflict); v != "" {
		items = append(items, "核心冲突："+v)
	}
	if themes := domain.TrimList(plan.Themes); len(themes) > 0 {
		items = append(items, "主题："+strings.Join(themes, "、"))
	}
	if len(items) == 0 {
		return
	}
	r.recordSharedContext("创作设定 " + strings.Join(items, "；"))
}

// mergePlannedChapters 把新一轮章纲接在已完成章节之后：运行中 Architect
// 每次只规划当前一章，章节游标不能被重置。
func (r *bookAgentRun) mergePlannedChapters(chapters []domain.OutlineChapter) []domain.OutlineChapter {
	if r.completedChapters <= 0 || r.completedChapters > len(r.outlineChapters) {
		return chapters
	}
	done := make([]domain.OutlineChapter, r.completedChapters)
	copy(done, r.outlineChapters[:r.completedChapters])
	return append(done, chapters...)
}

// nextChapterOrder 返回下一章的绝对序号（已有章节 + 本次已写章节 + 1）。
func (r *bookAgentRun) nextChapterOrder() int {
	return r.chapterOffset + r.completedChapters + 1
}

// alignOutlineOrders 把章纲序号对齐到全书绝对序号：
//   - 序号全部跨过已写区间时，剔除已写完的章节，避免重写旧章；
//   - 其余情况（序号缺失、整体落在已写区间）按「已写章节数 + 位置」重新编号。
//
// 这样 chapterNumber() 始终等于章纲里的 Order，续写不会再出现「规划第 1 章、
// 实际写成第 N 章」的错位。
func (r *bookAgentRun) alignOutlineOrders(chapters []domain.OutlineChapter) []domain.OutlineChapter {
	offset := r.chapterOffset + r.completedChapters
	if offset > 0 {
		allNumbered := true
		kept := make([]domain.OutlineChapter, 0, len(chapters))
		for _, c := range chapters {
			if c.Order <= 0 {
				allNumbered = false
				break
			}
			if int(c.Order) > offset {
				kept = append(kept, c)
			}
		}
		if allNumbered {
			// 章纲已按绝对序号规划，只保留尚未写作的章节。
			if len(kept) > 0 {
				chapters = kept
			} else {
				// 章纲整体落在已写区间：视为续写的新章纲，重新编号。
				for i := range chapters {
					chapters[i].Order = int64(offset + i + 1)
				}
			}
		}
	}
	for i := range chapters {
		if chapters[i].Order <= 0 {
			chapters[i].Order = int64(offset + i + 1)
		}
	}
	return chapters
}
