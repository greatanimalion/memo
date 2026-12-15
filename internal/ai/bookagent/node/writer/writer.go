package writer

import (
	"context"
	"fmt"
	"strings"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/bookagent/node/guard"
	"memo/internal/ai/llm"
)

// Name 是本节点在调度器里的标识。
const Name = "writer"

// 单次节点执行内最多回放的模型轮次。
const maxRounds = 6

type agent struct{}

// Agent 是写作节点：把章纲、角色档案与台账渲染成正文。
var Agent node.Agent = agent{}

func (agent) Name() string { return Name }

func (agent) Prompt() string { return systemPrompt }

func (agent) Tools() []string {
	return []string{"get_chapter", "find_chapters", "get_characters",
		"save_chapter", "update_chapter", "update_character"}
}

// Run 执行 Writer：组装自己的写作上下文，回放自己的工具调用（读资料、
// 保存正文、更新角色），最后把本节点消息与路由交给调度层。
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
		// 正文已落库：本轮写作完成，下一步是确定的 guard，无需模型路由。
		if env.CurrentDraft() != "" {
			break
		}
	}

	if last != nil {
		// 结果处理：工具已落库的交给工具；输出被截断时不保存残缺章节；
		// 其余情况由运行态把正文自动保存为本章正文。
		switch {
		case env.HasToolCall(last, "save_chapter", "update_chapter"):
		case env.OutputTruncated():
			env.NoteTruncatedOutput(Name)
		default:
			env.AutoSaveWriter(last.Content)
		}
	}
	if env.CurrentDraft() == "" {
		env.MarkWriterMiss()
	} else {
		env.MarkWriterSuccess()
	}
	// writer 的下一步只能是 guard 校验。
	return node.Result{Message: last, Route: guard.Name}, nil
}

// buildMessages 组装 Writer 自己的上下文：系统提示词 + 公共记忆 +
// 本节点私有历史 + 写作输入 + 上一节点返回。
func buildMessages(ctx context.Context, in node.Input, env node.Env) []llm.Message {
	system := env.SystemPrompt(Name, in.Prompt)
	if background := env.UserBackground(); background != "" {
		system += "\n\n## 作品设定（用户提供，必须遵守）\n\n" + background
	}
	if constraints := env.Constraints(); constraints != "" {
		system += "\n\n## 用户篇幅要求（必须遵守）\n\n" + constraints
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

	input := renderInput(env.WriterData())
	var sb strings.Builder
	fmt.Fprintf(&sb, "## 用户需求\n\n%s\n\n", env.UserPrompt())
	sb.WriteString(input)
	if prev := node.PreviousSection(in.Previous); prev != "" {
		sb.WriteString("\n\n" + prev)
	}
	msgs = append(msgs, llm.Message{Role: "user", Content: sb.String()})
	if env.WriterNudge() {
		msgs = append(msgs, llm.Message{
			Role:    "user",
			Content: "注意：上一轮没有产出可保存的本章正文。请直接输出本章正文（Markdown，至少 800 字），不要只调用 get_book_info 等查询工具；写完后调用 save_chapter 或 update_chapter 保存，系统会自动进入 Guard 校验。",
		})
	}
	return node.TrimMessages(msgs, node.MaxInputTokens)
}

// renderInput 组装 Writer 的写作输入：返工只给待修订正文与问题，
// 正常写作按任务书 → 大纲 → 本章章纲 → 角色档案 → 台账 → 上一章顺序渲染。
func renderInput(d node.WriterData) string {
	if d.Reworking && strings.TrimSpace(d.Draft) != "" {
		return "## 待修订正文\n\n" + d.Draft +
			"\n\n## 需要修正的一致性问题\n\n" + d.Issues +
			"\n\n请根据以上问题修订本章正文，修订后保存即可，系统会自动进入 Guard 校验。"
	}

	var sb strings.Builder
	if d.Brief != "" {
		sb.WriteString("## 写作任务书\n\n" + d.Brief + "\n\n")
	}
	// 用户手写的大纲优先于 Architect 自动生成的章节规划。
	if d.UserOutline != "" {
		sb.WriteString("## 用户既定大纲（必须遵守，优先级高于自动规划）\n\n" + d.UserOutline + "\n\n")
	}
	if plan := node.Clip(d.BookPlan, 4000); strings.TrimSpace(plan) != "" {
		sb.WriteString("## 全书大纲\n\n" + plan + "\n\n")
	}

	fmt.Fprintf(&sb, "## 本章章纲（第%d章）\n\n", d.Chapter.Order)
	fmt.Fprintf(&sb, "- 标题：%s\n", d.Chapter.Title)
	if d.Chapter.Summary != "" {
		fmt.Fprintf(&sb, "- 核心事件：%s\n", d.Chapter.Summary)
	}
	if len(d.Chapter.Characters) > 0 {
		fmt.Fprintf(&sb, "- 出场角色：%s\n", strings.Join(d.Chapter.Characters, "、"))
	}
	if len(d.Chapter.Slots) > 0 {
		fmt.Fprintf(&sb, "- 功能槽位：%s\n", strings.Join(d.Chapter.Slots, "；"))
	}
	if d.Chapter.Location != "" {
		fmt.Fprintf(&sb, "- 地点：%s\n", d.Chapter.Location)
	}
	if d.Chapter.NarrativeTime != "" {
		fmt.Fprintf(&sb, "- 叙事时间：%s\n", d.Chapter.NarrativeTime)
	}
	if d.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 目标字数：约 %d 字（必须控制在 ±15%% 内）\n", d.WordsPerChapter)
	}
	if d.Chapter.Foreshadow != "" {
		fmt.Fprintf(&sb, "- 本章伏笔：%s\n", d.Chapter.Foreshadow)
	}
	if d.Chapter.ResolveForeshadow != "" {
		fmt.Fprintf(&sb, "- 本章回收：%s\n", d.Chapter.ResolveForeshadow)
	}

	if d.Cast != "" {
		sb.WriteString("\n## 本章出场角色档案\n\n" + d.Cast + "\n")
	} else {
		sb.WriteString("\n## 本章出场角色档案\n\n本章没有配置出场角色，请严格依据台账状态与章纲渲染。\n")
	}
	if d.Ledger != "" {
		sb.WriteString("\n## 结构台账\n\n" + d.Ledger + "\n")
	}
	if d.Previous != "" {
		sb.WriteString("\n" + d.Previous + "\n")
	}

	sb.WriteString("\n只输出本章正文（Markdown），不要输出其它章节，也不要输出调度/说明文字。")
	if d.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "本章严格控制在约 %d 字（±15%%）以内，不要扩写。", d.WordsPerChapter)
	}
	sb.WriteString("写完后直接结束输出即可，系统会自动进入 Guard 校验，不要调用 route。")
	if strings.TrimSpace(d.Draft) != "" {
		sb.WriteString("\n\n【状态】本章正文已保存到数据库，切勿再次调用 get_chapter/get_book_info 读取本章或重复写作，请直接结束输出。")
	}
	return sb.String()
}
