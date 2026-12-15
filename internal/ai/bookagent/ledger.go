package bookagent

import (
	"fmt"
	"log"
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

// applyArchitectPlan 应用 Architect 的结构化计划：刷新大纲、角色档案与章节游标，
// 并把背景 / 人物 / 大纲确定性地落库。返回 false 表示模型没有给出可用规划，
// 此时不伪造章节，交由 Planner 询问用户。
// 运行中 Architect 可能被多次调用（每次只规划当前一章），新章纲接在已完成
// 章节之后，章节游标保持不变。
func (r *bookAgentRun) applyArchitectPlan(content string) bool {
	plan, chapters := domain.ParseArchitectPlan(content)
	if len(chapters) > 0 {
		// 先把章纲序号对齐到全书绝对序号，再做章节数截断。
		chapters = r.alignOutlineOrders(chapters)
		// 用户明确要求章节数时，按约束截断，避免模型自行扩写。
		if r.constraints.Chapters > 0 && len(chapters) > r.constraints.Chapters {
			chapters = chapters[:r.constraints.Chapters]
		}
	}
	// 成功条件：写作类任务必须给出章纲；只做架构的任务只要有规划内容即可。
	if r.pipelineHas("writer") || len(r.pipeline) == 0 {
		if len(chapters) == 0 {
			r.planIssue = ""
			return false
		}
	} else if !planHasContent(plan) {
		r.planIssue = ""
		return false
	}

	if len(chapters) > 0 {
		r.outlineChapters = r.mergePlannedChapters(chapters)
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
	r.planMissing = false
	if r.board != nil {
		r.board.Plan = content
		r.persistBoard()
	}
	r.recordCreativeSettings(plan)
	r.persistArchitectSettings(plan, chapters)
	// 落库后校验本轮规划：人物缺档案、章纲缺核心事件、序号冲突等问题
	// 会记录为待确认原因，由 Planner 询问用户如何修正。
	r.applyPlanValidation(plan, chapters)
	return true
}

// applyPlanValidation 校验本轮规划的人物与章纲，发现问题时记录待确认原因。
func (r *bookAgentRun) applyPlanValidation(plan domain.ArchitectPlan, chapters []domain.OutlineChapter) {
	issues := r.validateArchitectPlan(plan, chapters)
	if len(issues) == 0 {
		r.planIssue = ""
		return
	}
	r.planIssue = strings.Join(issues, "；")
	r.recordIssueText("规划待确认：" + r.planIssue)
}

// validateArchitectPlan 检查本轮规划是否存在资料缺失或结构错误：
// 章纲序号与下一章不一致、序号重复、缺少核心事件、出场角色缺档案。
func (r *bookAgentRun) validateArchitectPlan(plan domain.ArchitectPlan, chapters []domain.OutlineChapter) []string {
	issues := make([]string, 0)
	plannedNames := map[string]bool{}
	for _, c := range plan.Characters {
		if name := strings.TrimSpace(c.Name); name != "" {
			plannedNames[name] = true
		}
	}
	if len(chapters) > 0 && r.pipelineHas("writer") {
		if expected := r.nextChapterOrder(); expected > 0 && int(chapters[0].Order) != expected {
			issues = append(issues, fmt.Sprintf("章纲从第%d章开始，但下一章应写第%d章", chapters[0].Order, expected))
		}
	}
	seen := map[int64]bool{}
	for _, c := range chapters {
		if c.Order <= 0 {
			issues = append(issues, fmt.Sprintf("章纲《%s》缺少有效序号", c.Title))
		} else if seen[c.Order] {
			issues = append(issues, fmt.Sprintf("章纲序号 %d 重复", c.Order))
		}
		seen[c.Order] = true
		if strings.TrimSpace(c.Summary) == "" {
			issues = append(issues, fmt.Sprintf("第%d章《%s》缺少核心事件", c.Order, c.Title))
		}
		for _, name := range c.Characters {
			name = strings.TrimSpace(name)
			if name == "" || plannedNames[name] {
				continue
			}
			existing, err := store.GetStoryCharacterByName(r.bookID, name)
			if err == nil && existing == nil {
				issues = append(issues, fmt.Sprintf("第%d章出场角色「%s」在数据库中不存在，本次规划也没有给出档案", c.Order, name))
			}
		}
	}
	return issues
}

// planHasContent 报告规划里是否含有可用内容（用于只做架构的任务）。
func planHasContent(plan domain.ArchitectPlan) bool {
	return strings.TrimSpace(plan.Core) != "" ||
		strings.TrimSpace(plan.Synopsis) != "" ||
		strings.TrimSpace(plan.Structure) != "" ||
		len(plan.Chapters) > 0 || len(plan.Volumes) > 0
}

// markPlanMissing 记录 Architect 本轮未产出可用规划：不伪造章节，
// 由 Planner 询问用户是否要生成大纲。
func (r *bookAgentRun) markPlanMissing() {
	if r.planMissing {
		return
	}
	r.planMissing = true
	reason := fmt.Sprintf("Architect 未产出可用的章纲/大纲（第%d章），已停止并等待确认", r.chapterNumber())
	r.recordIssueText(reason)
	if r.sse != nil {
		r.sse.Write("message", "\n[提示] "+reason+"\n")
	}
}

// persistArchitectSettings 把 Architect 的规划结果写进数据库：背景、人物、
// 总纲、卷纲与本次章纲都来自同一份 JSON，不再依赖模型逐项调用保存工具，
// 因此不会出现「工具落库内容」与「排产章纲」不一致的情况。
func (r *bookAgentRun) persistArchitectSettings(plan domain.ArchitectPlan, chapters []domain.OutlineChapter) {
	if r.bookID == "" {
		return
	}
	r.saveArchitectBackground(plan)
	saved := 0
	for _, c := range plan.Characters {
		if r.saveArchitectCharacter(c) {
			saved++
		}
	}
	if saved > 0 {
		r.recordSharedContext(fmt.Sprintf("人物档案已落库：%d 位", saved))
	}
	// 总纲 / 卷纲 / 本次章纲同步到大纲视图，保证排期数据与前端展示一致。
	r.saveOutlineNode("book", "总纲", bookOutlineText(plan), 0)
	for i, v := range plan.Volumes {
		title := strings.TrimSpace(v.Title)
		if title == "" {
			continue
		}
		r.saveOutlineNode("volume", title, strings.TrimSpace(v.Content), int64(i+1))
	}
	for _, c := range chapters {
		r.saveOutlineNode("chapter", c.Title, chapterOutlineText(c), c.Order)
	}
	r.refreshCommonContext()
}

// saveArchitectBackground 只补充背景设定里为空的字段，用户手填的内容优先。
func (r *bookAgentRun) saveArchitectBackground(plan domain.ArchitectPlan) {
	bg, err := store.GetBookBackground(r.bookID)
	if err != nil {
		log.Printf("BookAgent 读取背景设定失败: %v", err)
		return
	}
	if bg == nil {
		bg = &store.BookBackground{BookID: r.bookID}
	}
	fill := func(dst *string, value string) bool {
		value = strings.TrimSpace(value)
		if strings.TrimSpace(*dst) != "" || value == "" {
			return false
		}
		*dst = value
		return true
	}
	genre := ""
	if r.brief != nil {
		genre = r.brief.Genre
	}
	changed := fill(&bg.Genre, genre)
	changed = fill(&bg.Theme, strings.Join(domain.TrimList(plan.Themes), "、")) || changed
	changed = fill(&bg.Setting, plan.Structure) || changed
	changed = fill(&bg.Tone, plan.Style) || changed
	changed = fill(&bg.Synopsis, plan.Synopsis) || changed
	if !changed {
		return
	}
	if _, err := store.SaveBookBackground(bg); err != nil {
		log.Printf("BookAgent 保存背景设定失败: %v", err)
		return
	}
	// 背景已更新：刷新运行态里的用户背景，后续节点立即看到新设定。
	r.loadUserBackground()
}

// saveArchitectCharacter 按姓名幂等写入角色基础档案，已有内容只补空字段。
func (r *bookAgentRun) saveArchitectCharacter(c domain.ArchitectCharacter) bool {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return false
	}
	importance := strings.TrimSpace(c.Importance)
	switch importance {
	case store.CharacterImportanceMain, store.CharacterImportanceBit, "support":
	default:
		importance = store.CharacterImportanceMain
	}
	profile := strings.TrimSpace(c.Profile)
	existing, err := store.GetStoryCharacterByName(r.bookID, name)
	if err != nil {
		log.Printf("BookAgent 读取角色 %s 失败: %v", name, err)
		return false
	}
	if existing == nil {
		ch := &store.StoryCharacter{
			BookID:       r.bookID,
			Name:         name,
			Importance:   importance,
			Profile:      profile,
			FirstChapter: r.chapterNumber(),
		}
		if _, err := store.UpsertStoryCharacter(ch); err != nil {
			log.Printf("BookAgent 保存角色 %s 失败: %v", name, err)
			return false
		}
		return true
	}
	updates := map[string]any{}
	if importance != "" && strings.TrimSpace(existing.Importance) == "" {
		updates["importance"] = importance
	}
	if profile != "" && strings.TrimSpace(existing.Profile) == "" {
		updates["profile"] = profile
	}
	if len(updates) == 0 {
		return false
	}
	if _, err := store.UpdateStoryCharacter(existing.ID, updates); err != nil {
		log.Printf("BookAgent 更新角色 %s 失败: %v", name, err)
		return false
	}
	return true
}

// saveOutlineNode 按 level + 标题幂等写入大纲节点。
func (r *bookAgentRun) saveOutlineNode(level, title, content string, sortOrder int64) {
	title = strings.TrimSpace(title)
	content = strings.TrimSpace(content)
	if title == "" {
		return
	}
	outlines, err := store.ListOutlines(r.bookID)
	if err != nil {
		log.Printf("BookAgent 读取大纲失败: %v", err)
		return
	}
	for i := range outlines {
		o := &outlines[i]
		if o.Level != level || strings.TrimSpace(o.Title) != title {
			continue
		}
		if content == "" || o.Content == content {
			return
		}
		if _, err := store.UpdateOutline(o.ID, map[string]any{"content": content}); err != nil {
			log.Printf("BookAgent 更新大纲 %s 失败: %v", title, err)
		}
		return
	}
	if content == "" && level == "chapter" {
		content = title
	}
	o := &store.Outline{
		BookID:    r.bookID,
		Level:     level,
		Title:     title,
		Content:   content,
		SortOrder: sortOrder,
	}
	if _, err := store.CreateOutline(o); err != nil {
		log.Printf("BookAgent 新建大纲 %s 失败: %v", title, err)
	}
}

// bookOutlineText 把总纲字段渲染成大纲视图可读的正文。
func bookOutlineText(plan domain.ArchitectPlan) string {
	parts := make([]string, 0, 6)
	if v := strings.TrimSpace(plan.Core); v != "" {
		parts = append(parts, "核心："+v)
	}
	if v := strings.TrimSpace(plan.Synopsis); v != "" {
		parts = append(parts, "梗概："+v)
	}
	if v := strings.TrimSpace(plan.Structure); v != "" {
		parts = append(parts, "结构："+v)
	}
	if v := strings.TrimSpace(plan.POV); v != "" {
		parts = append(parts, "叙事视角："+v)
	}
	if v := strings.TrimSpace(plan.CoreConflict); v != "" {
		parts = append(parts, "核心冲突："+v)
	}
	if themes := domain.TrimList(plan.Themes); len(themes) > 0 {
		parts = append(parts, "主题："+strings.Join(themes, "、"))
	}
	return strings.Join(parts, "\n")
}

// chapterOutlineText 把章纲渲染成大纲视图可读的正文。
func chapterOutlineText(c domain.OutlineChapter) string {
	parts := make([]string, 0, 6)
	if v := strings.TrimSpace(c.Summary); v != "" {
		parts = append(parts, "核心事件："+v)
	}
	if len(c.Characters) > 0 {
		parts = append(parts, "出场角色："+strings.Join(c.Characters, "、"))
	}
	if v := strings.TrimSpace(c.Location); v != "" {
		parts = append(parts, "地点："+v)
	}
	if v := strings.TrimSpace(c.NarrativeTime); v != "" {
		parts = append(parts, "叙事时间："+v)
	}
	if v := strings.TrimSpace(c.Foreshadow); v != "" {
		parts = append(parts, "伏笔："+v)
	}
	if v := strings.TrimSpace(c.ResolveForeshadow); v != "" {
		parts = append(parts, "回收："+v)
	}
	return strings.Join(parts, "\n")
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
