package bookagent

//上下文组装：解析章节数/每章字数、用户任务书、章纲、用户背景、书籍资料、历史对话、上一章、角色文本；维护章节游标与当前草稿。
import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"memo/internal/ai/bookagent/domain"
	agentnode "memo/internal/ai/bookagent/node"
	"memo/internal/ai/llm"
)

// applyBookBrief 解析 Planner 输出并更新篇幅约束。
func (r *bookAgentRun) applyBookBrief(content string) {
	brief, ok := domain.ParseBookBrief(content)
	if !ok {
		log.Printf("BookAgent 任务书解析失败，沿用用户需求中的篇幅约束")
		return
	}
	r.brief = brief
	// Planner 的拆解结果优先于从用户输入直接解析的约束。
	if brief.Chapters > 0 {
		r.constraints.Chapters = brief.Chapters
	}
	if brief.WordsPerChapter > 0 {
		r.constraints.WordsPerChapter = brief.WordsPerChapter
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
	if b.Genre != "" {
		fmt.Fprintf(&sb, "- 题材：%s\n", b.Genre)
	}
	if b.Chapters > 0 {
		fmt.Fprintf(&sb, "- 章节数：%d 章\n", b.Chapters)
	}
	if b.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 每章字数：约 %d 字\n", b.WordsPerChapter)
	}
	if b.Structure != "" {
		fmt.Fprintf(&sb, "- 结构：%s\n", b.Structure)
	}
	if b.Style != "" {
		fmt.Fprintf(&sb, "- 文风：%s\n", b.Style)
	}
	if b.POV != "" {
		fmt.Fprintf(&sb, "- 叙事视角：%s\n", b.POV)
	}
	if b.CoreConflict != "" {
		fmt.Fprintf(&sb, "- 核心冲突：%s\n", b.CoreConflict)
	}
	if len(b.Themes) > 0 {
		fmt.Fprintf(&sb, "- 主题：%s\n", strings.Join(b.Themes, "、"))
	}
	if len(b.Constraints) > 0 {
		fmt.Fprintf(&sb, "- 硬性约束：%s\n", strings.Join(b.Constraints, "；"))
	}
	return strings.TrimSpace(sb.String())
}

// briefWriterContext 只保留写作阶段需要的字段，控制上下文体积。
func (r *bookAgentRun) briefWriterContext() string {
	b := r.brief
	if b == nil {
		return ""
	}
	var sb strings.Builder
	if b.Style != "" {
		fmt.Fprintf(&sb, "- 文风：%s\n", b.Style)
	}
	if b.POV != "" {
		fmt.Fprintf(&sb, "- 叙事视角：%s\n", b.POV)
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
func (r *bookAgentRun) chapterNumber() int {
	return r.chapterOffset + r.completedChapters + 1
}

// currentChapter 返回当前待写/正在写的章节，越界时返回兜底章节。
func (r *bookAgentRun) currentChapter() domain.OutlineChapter {
	idx := r.completedChapters
	if idx >= 0 && idx < len(r.outlineChapters) {
		return r.outlineChapters[idx]
	}
	return domain.OutlineChapter{Title: fmt.Sprintf("第%d章", r.chapterNumber())}
}

// hasMoreChapters 报告是否还有未完成章节。
func (r *bookAgentRun) hasMoreChapters() bool {
	return r.completedChapters < len(r.outlineChapters)
}

// startNextChapter 切换到下一章：清空当前章节 id 与验证状态，使下一章
// 由 autoSaveWriter / save_chapter 触发 CreateChapter。
func (r *bookAgentRun) startNextChapter() {
	r.resetChapterState()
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
	r.startNextChapter()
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

// buildAgentMessages 为单个 Agent 节点构建全新隔离的上下文：
// system 提示词 + 跨轮历史摘要 + 黑板 + 本节点输入。
func (r *bookAgentRun) buildAgentMessages(node string) []llm.Message {
	spec, ok := agentnode.Get(node)
	if !ok {
		spec, _ = agentnode.Get("orchestrator")
	}
	prompt := spec.Prompt
	// 用户填写的背景设定是硬约束，拼进第一条 system：既让所有节点共享，
	// 也避免上下文裁剪时被丢弃（trimMessages 只保证保留首条 system）。
	if background := r.userBackgroundContext(); background != "" {
		prompt += "\n\n## 作品设定（用户提供，必须遵守）\n\n" + background
	}
	// 篇幅要求同样放进首条 system，Architect 与 Writer 都必须遵守。
	// Guard 只校验故事逻辑，不注入篇幅要求，避免它按字数判定不通过。
	if node != "guard" && !r.constraints.Empty() {
		prompt += "\n\n## 用户篇幅要求（必须遵守）\n\n" + r.constraints.Text()
	}
	// 除 Writer 外，各节点调用工具前先给出简短思考，便于前端展示决策过程；
	// Writer 直接输出正文，避免解释性文字混入正文流。
	if node != "writer" {
		prompt += "\n\n## 输出习惯\n在调用任何工具之前，先用一两句话说明你的判断或下一步计划，再发起工具调用。"
	}

	msgs := make([]llm.Message, 0, 6)
	msgs = append(msgs, llm.Message{Role: "system", Content: prompt})

	if r.historySummary != "" {
		msgs = append(msgs, llm.Message{
			Role:    "system",
			Content: "## 历史对话摘要\n" + r.historySummary,
		})
	}
	if summary := r.boardSummary(); summary != "" {
		msgs = append(msgs, llm.Message{
			Role:    "system",
			Content: "## 项目共享状态\n" + summary,
		})
	}
	// 只注入当前 Agent 自己的工具动作，既保留“我做过什么”，又不破坏上下文隔离。
	if actions := r.agentActions[r.activeAgentKey]; len(actions) > 0 {
		msgs = append(msgs, llm.Message{
			Role:    "system",
			Content: "## 你最近的动作记录（本 Agent 已执行过的工具结果）\n" + strings.Join(actions, "\n"),
		})
	}
	// 作品资料（书籍、章节、人物档案）对所有 Agent 可见。
	if r.commonContext != "" {
		msgs = append(msgs, llm.Message{
			Role:    "system",
			Content: "## 作品资料（所有 Agent 共享，无需重复调用 get_book_info / get_characters）\n" + r.commonContext,
		})
	}
	// 公共上下文对所有 Agent 可见，用于共享关键进展（任务书、章纲、校验结论等）。
	if len(r.sharedContext) > 0 {
		msgs = append(msgs, llm.Message{
			Role:    "system",
			Content: "## 公共上下文（所有 Agent 共享的关键进展）\n" + strings.Join(r.sharedContext, "\n"),
		})
	}

	msgs = append(msgs, llm.Message{Role: "user", Content: r.buildNodeInput(node)})
	// 工具结果只回传给发起工具的同一个 agent（隔离，不外泄）。
	// OpenAI 协议要求 role=tool 的消息必须紧跟在带 tool_calls 的 assistant
	// 消息之后，因此这里先回放该 assistant 消息再追加工具结果。
	if r.pendingToolMsg != nil {
		msgs = append(msgs, *r.pendingToolMsg)
	}
	msgs = append(msgs, r.pendingToolResults...)
	// Writer 上一轮没有产出正文时，追加一条明确的纠正指令，避免它继续只调工具。
	if node == "writer" && r.writerNudge {
		msgs = append(msgs, llm.Message{
			Role:    "user",
			Content: "注意：上一轮没有产出可保存的本章正文。请直接输出本章正文（Markdown，至少 800 字），不要只调用 get_book_info 等查询工具；写完后调用 save_chapter 或 update_chapter，再调用 route 转 guard。",
		})
	}
	return trimMessages(msgs, maxAgentInputTokens)
}

// buildNodeInput 渲染节点的任务/上下文。调度层负责组装台账上下文，
// 角色节点只看到自己的分层记忆，Writer 只看到决策包与台账。
func (r *bookAgentRun) buildNodeInput(node string) string {
	header := fmt.Sprintf("## 项目任务\n\n书籍ID: %s\n\n%s\n\n用户需求: %s",
		r.bookID, r.buildBookInfo(), r.prompt)

	switch node {
	case "orchestrator":
		return header + "\n\n" + r.orchestratorState()
	case "planner":
		input := header
		if outline := r.userOutlineContext(true); outline != "" {
			input += "\n\n## 用户既定大纲\n\n" + outline
		}
		return input
	case "architect":
		input := header + "\n\n## 用户需求\n\n" + r.prompt
		if brief := r.briefContext(); brief != "" {
			input += "\n\n" + brief
		}
		if r.constraints.Chapters > 0 {
			input += fmt.Sprintf("\n\n## 硬性要求\n全书必须正好 %d 章，章节数不得多也不得少。\n", r.constraints.Chapters)
		}
		if outline := r.userOutlineContext(true); outline != "" {
			input += "\n\n## 用户既定大纲（必须遵循，不得另起一套）\n\n" + outline
		}
		return input
	case "writer":
		return header + "\n\n" + r.buildWriterInput()
	case "guard":
		input := header + "\n\n" + r.buildGuardInput()
		if outline := r.userOutlineContext(false); outline != "" {
			input += "\n\n## 用户既定大纲（校验依据）\n\n" + outline
		}
		return input
	}
	return header
}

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
