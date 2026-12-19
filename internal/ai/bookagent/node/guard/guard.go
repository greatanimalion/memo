package guard

import (
	"context"
	"fmt"
	"strings"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/bookagent/node/planner"
	"memo/internal/ai/llm"
)

// Name 是本节点在调度器里的标识。
const Name = "guard"

// writerNode 是校验不通过时的返工节点名。用常量而非导入 writer 包，
// 避免 guard 与 writer 互相引用形成循环依赖。
const writerNode = "writer"

type agent struct{}

// Agent 是连续性校验节点。
var Agent node.Agent = agent{}

func (agent) Name() string { return Name }

func (agent) Prompt() string { return systemPrompt }

// Tools 不声明任何工具：Guard 只读取系统给出的当前章节正文（CurrentChapter）。
func (agent) Tools() []string { return nil }

// isPass 统一处理校验结论：通过时由 Guard 把 Writer 交来的正文写入章节库，
// 并清空待校验正文；正文为空或写库失败时视为不通过。
func (a agent) isPass(pass bool, draft string, env node.Env) bool {
	if !pass || strings.TrimSpace(draft) == "" {
		return false
	}
	return env.CommitChapter(draft)
}

// Run 执行 Guard：读取当前章节正文（CurrentChapter），一次模型调用产出
// 审查报告，再由确定性函数判定通过与否。Guard 不调用工具。
func (a agent) Run(ctx context.Context, in node.Input, env node.Env) (node.Result, error) {
	msgs := buildMessages(ctx, in, env)
	msg, err := env.Chat(ctx, Name, msgs, nil)
	if err != nil {
		return node.Result{}, err
	}
	if err := env.AppendHistory(ctx, Name, *msg); err != nil {
		return node.Result{}, err
	}

	// 通过与否由确定性函数判定，不依赖模型输出：模型报告只作为返工建议。
	// 判定通过时由 isPass 统一写库，Writer 不再直接写章节。
	data := env.GuardData()
	ok, reasons := Review(data)
	route := planner.Name
	verdict := "通过"
	if a.isPass(ok, data.Draft, env) {
		env.SetGuardFeedback("")
	} else {
		route = writerNode
		verdict = "不通过"
		feedback := strings.Join(reasons, "\n")
		if report := strings.TrimSpace(msg.Content); report != "" {
			feedback += "\n\n## Guard 审查报告\n" + report
		}
		env.SetGuardFeedback(feedback)
	}
	env.SetLastVerdict(verdict)
	env.RecordSharedContext(fmt.Sprintf("第 %d 章校验结论：%s", env.ChapterNumber(), verdict))
	return node.Result{Message: msg, Route: route}, nil
}

// Review 用确定性规则判断本章是否通过：guard → writer / planner 的路由
func Review(d node.GuardData) (bool, []string) {
	var issues []string
	draft := strings.TrimSpace(d.Draft)
	if draft == "" {
		issues = append(issues, "本章正文为空，没有可校验的内容")
	}
	if draft != "" && len(d.Chapter.Characters) > 0 {
		found := false
		for _, name := range d.Chapter.Characters {
			name = strings.TrimSpace(name)
			if name != "" && strings.Contains(draft, name) {
				found = true
				break
			}
		}
		if !found {
			issues = append(issues, "章纲出场角色（"+strings.Join(d.Chapter.Characters, "、")+"）部分未在正文出现")
		}
	}
	if warnings := strings.TrimSpace(d.Warnings); warnings != "" && warnings != "暂无预警。" {
		issues = append(issues, "存在连续性问题预警：\n"+warnings)
	}
	return len(issues) == 0, issues
}

// buildMessages 组装 Guard 自己的上下文：待校验正文、本章章纲、台账、
func buildMessages(ctx context.Context, in node.Input, env node.Env) []llm.Message {
	system := env.SystemPrompt(Name, in.Prompt)
	if background := env.UserBackground(); background != "" {
		system += "\n\n## 作品设定（用户提供，必须遵守）\n\n" + background
	}
	if shared := env.SharedTask(); shared != "" {
		system += "\n\n## 本轮任务（公共记忆，所有 Agent 共享）\n\n" + shared
	}

	msgs := []llm.Message{{Role: "system", Content: system}}
	if summary := env.HistorySummary(); summary != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 历史对话摘要\n" + summary})
	}
	if board := env.BoardSummary(); board != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 项目共享状态\n" + board})
	}
	if common := env.CommonContext(); common != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 作品资料\n" + common})
	}
	if state := env.SharedState(); len(state.Progress) > 0 {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 公共上下文\n- " + strings.Join(state.Progress, "\n- ")})
	}
	if history, err := env.LoadHistory(ctx, Name); err == nil && len(history) > 0 {
		msgs = append(msgs, history...)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "## 用户需求\n\n%s\n\n", env.UserPrompt())
	sb.WriteString(renderInput(env.GuardData()))
	if outline := env.UserOutline(false); outline != "" {
		sb.WriteString("\n\n## 用户既定大纲（校验依据）\n\n")
		sb.WriteString(outline)
	}
	if prev := node.PreviousSection(in.Previous); prev != "" {
		sb.WriteString("\n\n" + prev)
	}
	msgs = append(msgs, llm.Message{Role: "user", Content: sb.String()})
	return node.TrimMessages(msgs, node.MaxInputTokens)
}

// renderInput 组装 Guard 的校验输入：待校验正文 → 本章章纲 → 台账 →
// 需求硬性约束（过滤字数类）→ 连续性与伏笔预警。
func renderInput(d node.GuardData) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "## 待校验正文（第%d章《%s》）\n\n%s\n\n", d.Chapter.Order, d.Chapter.Title, d.Draft)
	sb.WriteString("## 本章章纲\n\n")
	if d.Chapter.Summary != "" {
		fmt.Fprintf(&sb, "- 核心事件：%s\n", d.Chapter.Summary)
	}
	if len(d.Chapter.Characters) > 0 {
		fmt.Fprintf(&sb, "- 出场角色：%s\n", strings.Join(d.Chapter.Characters, "、"))
	}
	if d.Chapter.Location != "" {
		fmt.Fprintf(&sb, "- 地点：%s\n", d.Chapter.Location)
	}
	if d.Ledger != "" {
		sb.WriteString("\n## 结构台账\n\n")
		sb.WriteString(d.Ledger)
		sb.WriteString("\n")
	}
	if items := filterLengthConstraints(d.Constraints); len(items) > 0 {
		sb.WriteString("\n## 需求硬性约束\n")
		for _, item := range items {
			fmt.Fprintf(&sb, "- %s\n", item)
		}
	}
	sb.WriteString("\n## 连续性与伏笔预警\n\n")
	sb.WriteString(d.Warnings)
	sb.WriteString("\n")
	sb.WriteString("\n请检查正文与台账是否一致，输出检查报告与修改建议；输出后直接结束，系统会自动判定并路由。")
	return sb.String()
}

// filterLengthConstraints 过滤掉字数 / 篇幅类约束：Guard 只校验故事逻辑，
// 不能按篇幅判定不通过。
func filterLengthConstraints(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "字数") ||
			(strings.Contains(trimmed, "每章") && strings.Contains(trimmed, "字")) ||
			(strings.Contains(trimmed, "每张") && strings.Contains(trimmed, "字")) {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}
