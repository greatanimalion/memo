package bookagent

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"memo/internal/ai/llm"
	"memo/internal/db"
)

// outlineChapter 是从 Architect 章纲解析出的单个章节。
type outlineChapter struct {
	Title             string
	Summary           string
	Characters        []string
	Slots             []string
	Location          string
	NarrativeTime     string
	Foreshadow        string
	ResolveForeshadow string
}

// writingConstraints 是用户需求中显式给出的篇幅要求。
type writingConstraints struct {
	Chapters        int
	WordsPerChapter int
}

var (
	// 匹配「10章」「共 10 章」等章节数描述。
	chapterCountPattern = regexp.MustCompile(`(\d+)\s*章`)
	// 匹配「每章 1000 字」「每张1000字」等单章字数描述。
	chapterWordsPattern = regexp.MustCompile(`每[章张篇]\s*(\d+)\s*字`)
)

// parseWritingConstraints 从用户需求里提取章节数与每章字数，
// 让 Architect/Writer 不再使用固定默认值。
func parseWritingConstraints(prompt string) writingConstraints {
	var c writingConstraints
	for _, m := range chapterCountPattern.FindAllStringSubmatch(prompt, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 200 && n > c.Chapters {
			c.Chapters = n
		}
	}
	if m := chapterWordsPattern.FindStringSubmatch(prompt); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 20000 {
			c.WordsPerChapter = n
		}
	}
	return c
}

func (c writingConstraints) empty() bool {
	return c.Chapters == 0 && c.WordsPerChapter == 0
}

// text 渲染为提示词片段。
func (c writingConstraints) text() string {
	var sb strings.Builder
	if c.Chapters > 0 {
		fmt.Fprintf(&sb, "- 全书共 %d 章\n", c.Chapters)
	}
	if c.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 每章约 %d 字（允许 ±15%%）\n", c.WordsPerChapter)
	}
	return strings.TrimSpace(sb.String())
}

// bookBrief 是 Planner 拆解用户需求后的结构化任务书。
type bookBrief struct {
	Genre           string   `json:"genre"`
	Chapters        int      `json:"chapters"`
	WordsPerChapter int      `json:"wordsPerChapter"`
	Structure       string   `json:"structure"`
	Style           string   `json:"style"`
	POV             string   `json:"pov"`
	CoreConflict    string   `json:"coreConflict"`
	Themes          []string `json:"themes"`
	Constraints     []string `json:"constraints"`
	Tasks           []string `json:"tasks"`
}

func parseBookBrief(content string) (*bookBrief, bool) {
	raw := extractJSONObject(content)
	if raw == "" {
		return nil, false
	}
	var brief bookBrief
	if err := json.Unmarshal([]byte(raw), &brief); err != nil {
		return nil, false
	}
	return &brief, true
}

// applyBookBrief 解析 Planner 输出并更新篇幅约束。
func (r *bookAgentRun) applyBookBrief(content string) {
	brief, ok := parseBookBrief(content)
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

// ──────────────────── 章节循环（方案 A）────────────────────

// loadOutline 解析 Markdown 章节目录（Architect 结构化解析失败时的回退路径），
// 并初始化章节游标。
func (r *bookAgentRun) loadOutline(outline string) {
	parsed := parseOutlineChapters(outline)
	switch {
	case len(parsed) > 0:
		r.outlineChapters = parsed
		r.completedChapters = 0
	case len(r.outlineChapters) == 0:
		// 解析失败且没有既有大纲时退化为单章，保证流程不中断。
		r.outlineChapters = []outlineChapter{{Title: "第1章"}}
		r.completedChapters = 0
	}
	// 若已有大纲且本次解析为空，保留原大纲与进度，避免重跑规划清零。
	r.resetChapterState()
}

// chapterNumber 返回当前章节在整本书中的序号（含运行前已有章节）。
func (r *bookAgentRun) chapterNumber() int {
	return r.chapterOffset + r.completedChapters + 1
}

// currentChapter 返回当前待写/正在写的章节，越界时返回兜底章节。
func (r *bookAgentRun) currentChapter() outlineChapter {
	idx := r.completedChapters
	if idx >= 0 && idx < len(r.outlineChapters) {
		return r.outlineChapters[idx]
	}
	return outlineChapter{Title: fmt.Sprintf("第%d章", r.chapterNumber())}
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
	prompt, ok := bookAgentPrompts[node]
	if !ok {
		prompt = bookAgentPrompts["orchestrator"]
	}
	// 用户填写的背景设定是硬约束，拼进第一条 system：既让所有节点共享，
	// 也避免上下文裁剪时被丢弃（trimMessages 只保证保留首条 system）。
	if background := r.userBackgroundContext(); background != "" {
		prompt += "\n\n## 作品设定（用户提供，必须遵守）\n\n" + background
	}
	// 篇幅要求同样放进首条 system，Architect 与 Writer 都必须遵守。
	// Guard 只校验故事逻辑，不注入篇幅要求，避免它按字数判定不通过。
	if node != "guard" && !r.constraints.empty() {
		prompt += "\n\n## 用户篇幅要求（必须遵守）\n\n" + r.constraints.text()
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
		sb.WriteString("## 写作任务书\n\n" + brief + "\n\n")
	}
	// 用户手写的大纲优先于 Architect 自动生成的章节规划。
	if outline := r.userOutlineContext(false); outline != "" {
		sb.WriteString("## 用户既定大纲（必须遵守，优先级高于自动规划）\n\n" + outline + "\n\n")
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
		sb.WriteString("\n## 本章出场角色档案\n\n" + cast + "\n")
	} else {
		sb.WriteString("\n## 本章出场角色档案\n\n本章没有配置出场角色，请严格依据台账状态与章纲渲染。\n")
	}

	if summary := r.ledgerSummary(); summary != "" {
		sb.WriteString("\n## 结构台账\n\n" + summary + "\n")
	}
	if previous := r.previousChapterContext(); previous != "" {
		sb.WriteString("\n" + previous + "\n")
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
		sb.WriteString("\n## 结构台账\n\n" + summary + "\n")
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
	sb.WriteString("\n## 连续性与伏笔预警\n\n" + r.guardWarnings() + "\n")
	sb.WriteString("\n请检查正文与台账是否一致，输出报告和结论标记。完成后调用 route 切换到 orchestrator。")
	return sb.String()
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
func (r *bookAgentRun) buildHistoryContext() string {
	records, err := db.GetBookAgentsByBookID(r.bookID) // 按 createdAt 倒序
	if err != nil {
		return ""
	}
	history := make([]convMessage, 0)
	for i := len(records) - 1; i >= 0; i-- {
		rec := records[i]
		if rec.ID == r.recordID {
			continue
		}
		if rec.Title != "" {
			history = append(history, convMessage{Agent: "user", Role: "user", Content: rec.Title})
		}
		var msgs []convMessage
		if err := json.Unmarshal(rec.Messages, &msgs); err == nil {
			history = append(history, msgs...)
		}
	}
	if len(history) > bookAgentHistoryMaxMessages {
		history = history[len(history)-bookAgentHistoryMaxMessages:]
	}
	var sb strings.Builder
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		label := "用户"
		if m.Role == "assistant" && m.Agent != "" && m.Agent != "user" {
			label = m.Agent
		}
		content := m.Content
		if len([]rune(content)) > bookAgentHistoryMaxChars {
			content = string([]rune(content)[:bookAgentHistoryMaxChars]) + "..."
		}
		fmt.Fprintf(&sb, "[%s] %s\n", label, content)
	}
	return strings.TrimSpace(sb.String())
}

const (
	bookAgentHistoryMaxMessages = 40
	bookAgentHistoryMaxChars    = 3000
)

// previousChapterContext 返回上一章末尾片段，用于让新章节自然承接前文。
// 只读取上一章一行，避免随章节增多而反复载入整本书的正文。
func (r *bookAgentRun) previousChapterContext() string {
	order := r.chapterNumber() - 1
	if order <= 0 {
		return ""
	}
	previous, err := db.GetChapterByOrder(r.bookID, int64(order))
	if err != nil || previous == nil {
		return ""
	}
	text := previous.EffectiveContent()
	if isBlank(text) {
		return ""
	}
	return fmt.Sprintf("## 上一章《%s》结尾（承接用）\n\n%s", previous.Title, tailText(text, 1200))
}

// characterProfilesText 把人物档案渲染成精简文本，供工具与公共上下文复用。
// skipSlotBit 为 true 时跳过 Agent 为功能槽位生成的临时配角。
func (r *bookAgentRun) characterProfilesText(filter string, max int, skipSlotBit bool) string {
	characters, err := db.ListStoryCharacters(r.bookID)
	if err != nil {
		return ""
	}
	var sb strings.Builder
	shown := 0
	for i := range characters {
		c := &characters[i]
		if filter != "" && c.Importance != filter {
			continue
		}
		if skipSlotBit && c.Importance == db.CharacterImportanceBit && strings.Contains(c.Profile, "[槽位]") {
			continue
		}
		if shown >= max {
			sb.WriteString("- （其余人物已省略）\n")
			break
		}
		shown++
		fmt.Fprintf(&sb, "## %s（%s）\n", c.Name, characterImportanceText(c.Importance))
		field := func(label, value string) {
			if v := strings.TrimSpace(value); v != "" {
				fmt.Fprintf(&sb, "- %s：%s\n", label, clipText(v, 200))
			}
		}
		field("定位", c.Role)
		field("性别", c.Gender)
		field("年龄", c.Age)
		field("状态", c.Status)
		field("外貌", c.Appearance)
		field("性格", c.Personality)
		field("背景", c.Background)
		field("目标", c.Goal)
		field("简介", c.Profile)
		if stage := latestCharacterStageText(c.ID); stage != "" {
			sb.WriteString("- 最新阶段：" + clipText(stage, 240) + "\n")
		}
		sb.WriteString("\n")
	}
	return strings.TrimSpace(sb.String())
}

// refreshCommonContext 重新加载作品公共资料：书籍信息、章节列表与人物档案。
// 所有 Agent 都能在 system 上下文里看到它，无需各自调用查询工具。
func (r *bookAgentRun) refreshCommonContext() {
	var sb strings.Builder
	if info := strings.TrimSpace(r.buildBookInfo()); info != "" {
		sb.WriteString("### 书籍与章节\n" + info + "\n")
	}
	if characters := r.characterProfilesText("", 30, true); characters != "" {
		sb.WriteString("\n### 人物档案\n" + characters + "\n")
	}
	r.commonContext = strings.TrimSpace(sb.String())
}

var (
	// 兼容 Markdown 标题、加粗、列表前缀与无 # 的纯文本章节行，
	// 例如 "### 第一章: 开端"、"**第1章 开端**"、"- 第2章、冲突"。
	bookAgentChapterHeadingRe = regexp.MustCompile(`^\s*(?:[-*+]\s*)?(?:#{1,6}\s*)?(?:\*\*)?\s*第\s*[0-9一二三四五六七八九十百千零两]+\s*[章回节]\s*(?:[：:、.．]\s*)?(?:\*\*)?\s*(.*)$`)
	bookAgentSummaryRe        = regexp.MustCompile(`^\s*[-*+]?\s*(?:\*\*)?\s*(?:概要|简介|内容)\s*(?:\*\*)?\s*[：:、]?\s*(.*)$`)
)

// parseOutlineChapters 从大纲文本中提取章节标题与概要。
func parseOutlineChapters(outline string) []outlineChapter {
	var chapters []outlineChapter
	for _, line := range strings.Split(outline, "\n") {
		if m := bookAgentChapterHeadingRe.FindStringSubmatch(line); m != nil {
			title := strings.TrimSpace(m[1])
			title = strings.TrimSpace(strings.TrimSuffix(title, "**"))
			chapters = append(chapters, outlineChapter{Title: title})
			continue
		}
		if len(chapters) > 0 {
			if m := bookAgentSummaryRe.FindStringSubmatch(line); m != nil {
				summary := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "**"))
				chapters[len(chapters)-1].Summary = summary
			}
		}
	}
	return chapters
}

// ──────────────────── 用户设定（背景 / 大纲 / 人物） ────────────────────

// loadUserBackground 在运行开始时读取一次背景设定；整轮写作期间不变。
func (r *bookAgentRun) loadUserBackground() {
	bg, err := db.GetBookBackground(r.bookID)
	if err != nil {
		log.Printf("BookAgent 读取背景设定失败: %v", err)
		return
	}
	r.userBackground = bg
}

// userBackgroundContext 把背景七项渲染为紧凑文本，空项跳过。
func (r *bookAgentRun) userBackgroundContext() string {
	bg := r.userBackground
	if bg == nil {
		return ""
	}
	entries := []struct{ label, value string }{
		{"题材", bg.Genre},
		{"主题", bg.Theme},
		{"时代", bg.Era},
		{"世界观", bg.Worldview},
		{"设定", bg.Setting},
		{"基调", bg.Tone},
		{"梗概", bg.Synopsis},
	}
	var sb strings.Builder
	for _, e := range entries {
		if v := strings.TrimSpace(e.value); v != "" {
			fmt.Fprintf(&sb, "- %s：%s\n", e.label, clipText(v, 800))
		}
	}
	return strings.TrimSpace(sb.String())
}

// userOutlineContext 汇总用户手写的大纲。
// full=true 供 Architect 规划使用：总纲全文 + 卷纲标题 + 全部章纲摘要；
// full=false 供 Writer/Guard 使用：总纲全文 + 卷纲标题 + 当前章匹配的章纲。
func (r *bookAgentRun) userOutlineContext(full bool) string {
	outlines, err := db.ListOutlines(r.bookID)
	if err != nil || len(outlines) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, o := range outlines {
		if o.Level != "book" || strings.TrimSpace(o.Content) == "" {
			continue
		}
		fmt.Fprintf(&sb, "### 总纲：%s\n%s\n\n", o.Title, clipText(o.Content, 2000))
	}
	var volumes []string
	for _, o := range outlines {
		if o.Level == "volume" && strings.TrimSpace(o.Title) != "" {
			volumes = append(volumes, o.Title)
		}
	}
	if len(volumes) > 0 {
		sb.WriteString("### 卷纲\n")
		for _, title := range volumes {
			fmt.Fprintf(&sb, "- %s\n", title)
		}
		sb.WriteString("\n")
	}
	if full {
		sb.WriteString("### 章纲\n")
		count := 0
		for _, o := range outlines {
			if o.Level != "chapter" {
				continue
			}
			count++
			if count > 30 {
				sb.WriteString("- （其余章纲已省略）\n")
				break
			}
			line := "- " + o.Title
			if content := strings.TrimSpace(o.Content); content != "" {
				line += "：" + clipText(content, 200)
			}
			sb.WriteString(line + "\n")
		}
		sb.WriteString("\n")
	} else if cur := r.matchChapterOutline(outlines); cur != nil && strings.TrimSpace(cur.Content) != "" {
		fmt.Fprintf(&sb, "### 当前章章纲：%s\n%s\n\n", cur.Title, clipText(cur.Content, 1500))
	}
	return strings.TrimSpace(sb.String())
}

// matchChapterOutline 按标题匹配当前写作章对应的用户章纲；匹配不到就不注入，
// 避免把别的章纲误当成约束。
func (r *bookAgentRun) matchChapterOutline(outlines []db.Outline) *db.Outline {
	title := strings.TrimSpace(r.currentChapter().Title)
	if title == "" {
		return nil
	}
	for i := range outlines {
		o := &outlines[i]
		if o.Level != "chapter" {
			continue
		}
		ot := strings.TrimSpace(o.Title)
		if ot == "" {
			continue
		}
		if strings.Contains(ot, title) || strings.Contains(title, ot) {
			return o
		}
	}
	return nil
}

func characterImportanceText(importance string) string {
	switch importance {
	case db.CharacterImportanceMain:
		return "主角"
	case db.CharacterImportanceBit:
		return "龙套"
	default:
		return "配角"
	}
}

// ──────────────────── 书籍信息头部 ────────────────────

func (r *bookAgentRun) buildBookInfo() string {
	book, err := db.GetBook(r.bookID)
	if err != nil {
		return "获取书籍信息失败: " + err.Error()
	}
	if book == nil {
		return fmt.Sprintf("未找到书籍 (ID: %s)", r.bookID)
	}
	chapters, err := db.GetChapterMetaByBookID(r.bookID)
	if err != nil {
		return "获取书籍信息失败: " + err.Error()
	}

	desc := book.Description
	if desc == "" {
		desc = "无"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "书籍标题: %s\n", book.Title)
	fmt.Fprintf(&sb, "简介: %s\n", desc)
	fmt.Fprintf(&sb, "已有章节: %d章\n", len(chapters))
	for i, c := range chapters {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "  - %s (%d字)", c.Title, c.WordCount)
	}
	return sb.String()
}
