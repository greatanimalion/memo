package bookagent

//上下文组装：解析章节数/每章字数、用户任务书、章纲、用户背景、书籍资料、历史对话、上一章、角色文本；维护章节游标与当前草稿。
import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
)

// sharedTaskContext 汇总本轮任务的公共记忆：用户原话 + Planner 任务书。
// 所有 Agent 在首条 system 里都能看到这份内容，实现跨节点的任务共享。
func (r *bookAgentRun) sharedTaskContext() string {
	var sb strings.Builder
	if req := strings.TrimSpace(r.prompt); req != "" {
		fmt.Fprintf(&sb, "### 用户需求（原话）\n%s\n", req)
	}
	if brief := r.briefContext(); brief != "" {
		fmt.Fprintf(&sb, "\n### 任务书（Planner 生成）\n%s\n", brief)
	}
	return strings.TrimSpace(sb.String())
}

// applyBookBrief 解析 Planner 输出并更新篇幅约束。
func (r *bookAgentRun) applyBookBrief(content string) {
	brief, ok := domain.ParseBookBrief(content)
	if !ok {
		// 篇幅要求只以任务书为准：解析失败时保留原有约束，不做正则猜测。
		log.Printf("BookAgent 任务书解析失败，沿用已有篇幅约束")
		return
	}
	r.brief = brief
	r.workType = strings.TrimSpace(brief.WorkType)
	r.pipeline = r.normalizePipeline(brief.Pipeline)
	if len(r.pipeline) > 0 && r.sse != nil {
		r.sse.Write("message", fmt.Sprintf("\n[编排] 任务类型：%s，节点顺序：%s\n",
			r.workTypeLabel(), strings.Join(r.pipeline, " → ")))
	}
	// 修改类任务：只需要定位目标章节，不套用「全书 N 章」这类篇幅约束，
	// 否则用户输入里的「第3章」会被误解析成章节总数。
	if strings.EqualFold(strings.TrimSpace(brief.Intent), "edit") {
		r.constraints = domain.WritingConstraints{}
		r.applyEditTarget(brief)
		return
	}
	// Planner 的拆解结果优先于从用户输入直接解析的约束。
	if brief.Chapters > 0 {
		r.constraints.Chapters = brief.Chapters
	}
	if brief.WordsPerChapter > 0 {
		r.constraints.WordsPerChapter = brief.WordsPerChapter
	}
}

// applyEditTarget 把「修改某一章」定位成当前章节：写后即命中该章，
// 后续 update_chapter / save_chapter 都基于这个 id，不会新建重复章节。
func (r *bookAgentRun) applyEditTarget(brief *domain.BookBrief) {
	id := strings.TrimSpace(brief.TargetChapterID)
	if id == "" {
		id = r.targetChapterID
	}
	if id == "" {
		r.recordIssueText("修改任务未定位到目标章节：请让 Planner 先调用 find_chapters 按标题确定 chapterId")
		return
	}
	chapter, err := store.GetChapter(id)
	if err != nil {
		log.Printf("BookAgent 读取目标章节失败: %v", err)
		return
	}
	if chapter == nil {
		r.recordIssueText(fmt.Sprintf("未找到要修改的章节（id: %s）", id))
		return
	}
	r.targetChapterID = chapter.ID
	// 当前章节游标直接指向目标章节，chapterNumber 随之为该章序号。
	r.chapterID = chapter.ID
	r.outlineChapters = []domain.OutlineChapter{{
		Order:   chapter.Order,
		Title:   chapter.Title,
		Summary: strings.TrimSpace(brief.EditInstruction),
	}}
	r.completedChapters = 0
	r.recordSharedContext(fmt.Sprintf("修改任务：目标章节「%s」（id: %s，第 %d 章）",
		chapter.Title, chapter.ID, chapter.Order))
}

// isEditTask 报告本轮是否为「修改已有章节」任务（不需要重新规划章纲）。
func (r *bookAgentRun) isEditTask() bool {
	return r.brief != nil && strings.EqualFold(strings.TrimSpace(r.brief.Intent), "edit")
}

// normalizePipeline 清洗 Planner 给出的编排计划：只保留合法节点，
// 去重并保持 architect → writer → guard 的顺序；为空时按任务类型给默认值。
func (r *bookAgentRun) normalizePipeline(raw []string) []string {
	allowed := []string{"architect", "writer", "guard"}
	wanted := map[string]bool{}
	for _, name := range raw {
		wanted[strings.ToLower(strings.TrimSpace(name))] = true
	}
	out := make([]string, 0, len(allowed))
	for _, name := range allowed {
		if wanted[name] {
			out = append(out, name)
		}
	}
	if len(out) > 0 {
		return out
	}
	// 缺省编排：修改类只需写→校验；其余先规划章纲再写、校验。
	if r.isEditTask() {
		return []string{"writer", "guard"}
	}
	return []string{"architect", "writer", "guard"}
}

// pipelineHas 报告编排计划里是否包含某个节点。
func (r *bookAgentRun) pipelineHas(node string) bool {
	for _, name := range r.pipeline {
		if name == node {
			return true
		}
	}
	return false
}

// skipArchitect 报告是否应跳过章纲规划节点（编排里没有 architect，
// 例如修改/润色已有章节、直接写短文或剧本）。
func (r *bookAgentRun) skipArchitect() bool {
	if len(r.pipeline) == 0 {
		return r.isEditTask()
	}
	return !r.pipelineHas("architect")
}

// workTypeLabel 返回任务类型的中文名，用于给前端展示编排信息。
func (r *bookAgentRun) workTypeLabel() string {
	switch strings.ToLower(strings.TrimSpace(r.workType)) {
	case "novel":
		return "长篇小说"
	case "short":
		return "短篇小说"
	case "article":
		return "文章"
	case "script":
		return "剧本"
	case "polish":
		return "润色"
	case "edit":
		return "修改章节"
	case "outline":
		return "架构大纲"
	default:
		return "写作"
	}
}

// briefContext 渲染完整任务书，供 Architect 规划章节使用。
func (r *bookAgentRun) briefContext() string {
	b := r.brief
	if b == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("## 写作任务书（需求拆解结果，必须遵循）\n")
	if b.Intent != "" {
		fmt.Fprintf(&sb, "- 任务类型：%s\n", b.Intent)
	}
	if b.WorkType != "" {
		fmt.Fprintf(&sb, "- 作品类型：%s\n", b.WorkType)
	}
	if len(b.Pipeline) > 0 {
		fmt.Fprintf(&sb, "- 编排计划：%s（严格按此顺序执行，不要自行增减节点）\n",
			strings.Join(b.Pipeline, " → "))
	}
	if b.Intent == "edit" {
		if b.TargetChapterTitle != "" || b.TargetChapterID != "" {
			fmt.Fprintf(&sb, "- 目标章节：%s（chapterId: %s）\n", b.TargetChapterTitle, b.TargetChapterID)
		}
		if b.EditInstruction != "" {
			fmt.Fprintf(&sb, "- 修改要求：%s\n", b.EditInstruction)
		}
	}
	if b.Genre != "" {
		fmt.Fprintf(&sb, "- 题材：%s\n", b.Genre)
	}
	if b.Chapters > 0 {
		fmt.Fprintf(&sb, "- 章节数：%d 章\n", b.Chapters)
	}
	if b.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 每章字数：约 %d 字\n", b.WordsPerChapter)
	}
	if b.Style != "" {
		fmt.Fprintf(&sb, "- 文风要求（用户指定）：%s\n", b.Style)
	}
	if len(b.Constraints) > 0 {
		fmt.Fprintf(&sb, "- 硬性约束：%s\n", strings.Join(b.Constraints, "；"))
	}
	return strings.TrimSpace(sb.String())
}

// briefWriterContext 只保留写作阶段需要的字段，控制上下文体积。
// 结构、视角、核心冲突、主题等创作设定由 Architect 写入公共记忆，
// 这里不再重复。
func (r *bookAgentRun) briefWriterContext() string {
	b := r.brief
	if b == nil {
		return ""
	}
	var sb strings.Builder
	if b.Style != "" {
		fmt.Fprintf(&sb, "- 文风要求（用户指定）：%s\n", b.Style)
	}
	if b.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 每章字数：约 %d 字\n", b.WordsPerChapter)
	}
	if len(b.Constraints) > 0 {
		fmt.Fprintf(&sb, "- 硬性约束：%s\n", strings.Join(b.Constraints, "；"))
	}
	if len(b.Tasks) > 0 {
		fmt.Fprintf(&sb, "- 写作任务：%s\n", strings.Join(b.Tasks, "；"))
	}
	return strings.TrimSpace(sb.String())
}

// chapterNumber 返回当前章节在整本书中的序号（含运行前已有章节）。
// 章纲带绝对序号时优先使用它，保证章节号与章纲一一对齐。
func (r *bookAgentRun) chapterNumber() int {
	if idx := r.completedChapters; idx >= 0 && idx < len(r.outlineChapters) && r.outlineChapters[idx].Order > 0 {
		return int(r.outlineChapters[idx].Order)
	}
	return r.chapterOffset + r.completedChapters + 1
}

// currentChapter 返回当前待写/正在写的章节，越界时返回兜底章节。
func (r *bookAgentRun) currentChapter() domain.OutlineChapter {
	idx := r.completedChapters
	if idx >= 0 && idx < len(r.outlineChapters) {
		return r.outlineChapters[idx]
	}
	order := r.chapterOffset + idx + 1
	return domain.OutlineChapter{Order: int64(order), Title: fmt.Sprintf("第%d章", order)}
}

// hasMoreChapters 报告是否还有未完成章节。
func (r *bookAgentRun) hasMoreChapters() bool {
	return r.completedChapters < len(r.outlineChapters)
}

// setLastDraft 记录最近一次成功落库的正文及其章节归属。
func (r *bookAgentRun) setLastDraft(content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	r.lastDraft = content
	r.lastDraftCursor = r.completedChapters
}

// currentDraft 返回当前章节已落库的正文；属于其它章节时返回空。
func (r *bookAgentRun) currentDraft() string {
	if r.lastDraftCursor != r.completedChapters {
		return ""
	}
	return r.lastDraft
}

// markChapterComplete 标记当前章节完成，并推进章节游标。
func (r *bookAgentRun) markChapterComplete() {
	ch := r.currentChapter()
	title := ch.Title
	if title == "" {
		title = fmt.Sprintf("第%d章", r.chapterNumber())
	}
	r.appendProgress(fmt.Sprintf("第%d章 《%s》 完成", r.chapterNumber(), title))
	r.completedChapters++
	// 下一章由 autoSaveWriter / save_chapter 触发 CreateChapter。
	r.resetChapterState()
}

// boardSummary 将黑板渲染为紧凑的 system 上下文。
func (r *bookAgentRun) boardSummary() string {
	if r.board == nil {
		return ""
	}
	var sb strings.Builder
	if r.board.Plan != "" {
		plan := r.board.Plan
		if len([]rune(plan)) > 1200 {
			plan = string([]rune(plan)[:1200]) + "..."
		}
		fmt.Fprintf(&sb, "### 已定大纲\n%s\n", plan)
	}
	var progress []string
	if err := json.Unmarshal(r.board.Progress, &progress); err == nil && len(progress) > 0 {
		fmt.Fprintf(&sb, "### 写作进度\n%s\n", strings.Join(progress, "、"))
	}
	var issues []string
	if err := json.Unmarshal(r.board.Issues, &issues); err == nil && len(issues) > 0 {
		fmt.Fprintf(&sb, "### 待处理一致性问题\n%s\n", strings.Join(issues, "\n"))
	}
	return strings.TrimSpace(sb.String())
}

// issuesText 返回黑板里待处理的一致性问题的文本形式。
func (r *bookAgentRun) issuesText() string {
	if r.board == nil {
		return ""
	}
	var issues []string
	if err := json.Unmarshal(r.board.Issues, &issues); err != nil {
		return ""
	}
	return strings.Join(issues, "\n")
}

// buildHistoryContext 将该书籍更早的记录（此前的用户输入 + Agent 回答）
// 扁平化为单个紧凑的摘要字符串。
