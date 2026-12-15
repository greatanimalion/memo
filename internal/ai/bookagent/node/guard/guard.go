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

// 单次节点执行内最多回放的模型轮次。
const maxRounds = 4

type agent struct{}

// Agent 是连续性校验节点。
var Agent node.Agent = agent{}

func (agent) Name() string { return Name }

func (agent) Prompt() string { return systemPrompt }

func (agent) Tools() []string { return []string{"get_chapter", "get_characters"} }

// Run 执行 Guard：组装校验上下文、回放自己的核对工具，提取结论并记录问题。
// guard → planner 的固定回边由调度层负责。
func (a agent) Run(ctx context.Context, in node.Input, env node.Env) (node.Result, error) {
	msgs := buildMessages(ctx, in, env)
	tools := a.Tools()

	var last *llm.Message
	for round := 0; round < maxRounds; round++ {
		msg, err := env.Chat(ctx, Name, msgs, tools)
		if err != nil {
			return node.Result{}, err
		}
		last = msg
		msgs = append(msgs, *msg)
		if err := env.AppendHistory(ctx, Name, *msg); err != nil {
			return node.Result{}, err
		}
		if len(msg.ToolCalls) == 0 {
			break
		}
		for _, tc := range msg.ToolCalls {
			result, err := env.ExecuteTool(ctx, Name, tc.Function.Name, node.ToolArgs(tc))
			if err != nil {
				result = "工具执行错误: " + err.Error()
			}
			toolMsg := llm.Message{Role: "tool", Content: result, ToolCallID: tc.ID, Name: tc.Function.Name}
			msgs = append(msgs, toolMsg)
			if err := env.AppendHistory(ctx, Name, toolMsg); err != nil {
				return node.Result{}, err
			}
		}
	}

	if last != nil {
		verdict := env.GuardVerdict(last.Content)
		env.SetLastVerdict(verdict)
		env.RecordIssues(last.Content)
		env.RecordSharedContext(fmt.Sprintf("第 %d 章校验结论：%s", env.ChapterNumber(), verdict))
	}
	// guard 的下一步固定回到 planner；是否返工由调度层按结论判断。
	return node.Result{Message: last, Route: planner.Name}, nil
}

// buildMessages 组装 Guard 自己的上下文：待校验正文、本章章纲、台账、
// 需求硬性约束（过滤字数类）与连续性问题；不注入篇幅要求。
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
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 作品资料（无需重复调用 get_book_info）\n" + common})
	}
	if shared := env.SharedContext(); len(shared) > 0 {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 公共上下文（所有 Agent 共享的关键进展）\n" + strings.Join(shared, "\n")})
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
	sb.WriteString("\n请检查正文与台账是否一致，输出报告和结论标记；输出后直接结束，系统会自动回到 Planner。")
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
