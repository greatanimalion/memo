package planner

import (
	"context"
	"fmt"
	"strings"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/llm"
)

// Name 是本节点在调度器里的标识。
const Name = "planner"

// 单次节点执行内最多回放的模型轮次，防止模型只调工具不推进。
const maxRounds = 6

type agent struct{}

// Agent 是需求拆解与流程编排节点。
var Agent node.Agent = agent{}

func (agent) Name() string { return Name }

func (agent) Prompt() string { return systemPrompt }

func (agent) Tools() []string {
	return []string{"route", "find_chapters", "get_chapter", "ask_user"}
}

// Run 执行 Planner：组装自己的上下文、回放自己的工具调用，最后返回
// 本节点的消息与下一个路由。只有 Planner 的 Route 会被调度层直接采用。
func (a agent) Run(ctx context.Context, in node.Input, env node.Env) (node.Result, error) {
	msgs := buildMessages(ctx, in, env)
	tools := a.Tools()

	var last *llm.Message
	var texts []string
	route := ""
	for range maxRounds {
		msg, err := env.Chat(ctx, Name, msgs, tools)
		if err != nil {
			return node.Result{}, err
		}
		last = msg
		msgs = append(msgs, *msg)
		//追加本次模型的返回消息到本节点上下文种
		if err := env.AppendHistory(ctx, Name, *msg); err != nil {
			return node.Result{}, err
		}
		if content := strings.TrimSpace(msg.Content); content != "" {
			texts = append(texts, content)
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
		if route = env.TakeRoute(); route != "" {
			break
		}
		if env.AwaitingInput() {
			break
		}
	}
	// 任务书可能分散在多轮输出里，这里统一交给运行态解析（取第一个 JSON 对象）。
	if len(texts) > 0 {
		env.ApplyBookBrief(strings.Join(texts, "\n"))
	}
	return node.Result{Message: last, Route: route}, nil
}

// buildMessages 组装 Planner 自己的上下文：系统提示词 + 公共记忆 +
// 本节点私有历史 + 当前状态与下一步建议 + 上一节点返回。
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
	if state := env.SharedState(); !state.Empty() {
		var sb strings.Builder
		if state.CompletedChapters > 0 {
			fmt.Fprintf(&sb, "- 已完成章节：%d 章\n", state.CompletedChapters)
		}
		if state.PendingRework() {
			sb.WriteString("- 待返工正文（Writer 上一版产出）：\n")
			sb.WriteString(node.Clip(state.CurrentChapter, 4000) + "\n")
			sb.WriteString("- 不通过理由与修改建议：\n")
			sb.WriteString(state.GuardFeedback + "\n")
		} else if state.CurrentChapter != "" {
			sb.WriteString("- 待校验正文（Writer 产出）：\n")
			sb.WriteString(node.Clip(state.CurrentChapter, 4000) + "\n")
		}
		if state.GuardVerdict != "" {
			fmt.Fprintf(&sb, "- 最近校验结论：%s\n", state.GuardVerdict)
		}
		if state.GuardExhausted {
			sb.WriteString("- 本章已连续 3 次校验不通过：请分析原因后决定——按修改建议重写用 route writer，需要用户确认用 ask_user，放弃本章用 route end。\n")
		}
		for _, line := range state.Progress {
			sb.WriteString("- " + line + "\n")
		}
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 公共上下文\n" + sb.String()})
	}
	if history, err := env.LoadHistory(ctx, Name); err == nil && len(history) > 0 {
		msgs = append(msgs, history...)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "## 用户需求\n\n%s\n\n", env.UserPrompt())
	sb.WriteString(renderState(env.PlannerData()))
	if outline := env.UserOutline(true); outline != "" {
		sb.WriteString("\n\n## 用户既定大纲\n\n" + outline)
	}
	if prev := node.PreviousSection(in.Previous); prev != "" {
		sb.WriteString("\n\n" + prev)
	}
	msgs = append(msgs, llm.Message{Role: "user", Content: sb.String()})
	return node.TrimMessages(msgs, node.MaxInputTokens)
}

// renderState 渲染 Planner 每轮需要的当前进度与下一步建议。
func renderState(d node.PlannerData) string {
	var sb strings.Builder
	sb.WriteString("## 当前状态\n\n")
	if !d.BriefReady {
		sb.WriteString("- 任务书：未拆解（本轮先拆解用户需求并输出任务书 JSON）\n")
	} else {
		sb.WriteString("- 任务书：已拆解")
		fmt.Fprintf(&sb, "（%s）", d.WorkType)
		if len(d.Pipeline) > 0 {
			fmt.Fprintf(&sb, "，编排：%s", strings.Join(d.Pipeline, " → "))
		}
		sb.WriteString("\n")
	}
	if d.Total > 0 {
		fmt.Fprintf(&sb, "- 章节进度：已完成 %d/%d 章\n", d.Completed, d.Total)
	} else {
		fmt.Fprintf(&sb, "- 章节进度：已完成 %d 章\n", d.Completed)
	}
	if d.HasOutline {
		fmt.Fprintf(&sb, "- 当前章节：第%d章《%s》（章纲已就绪）\n", d.ChapterNumber, d.ChapterTitle)
	} else {
		sb.WriteString("- 当前章节：没有可用的章纲\n")
	}
	if d.HasDraft {
		sb.WriteString("- 本章正文：已产出\n")
	} else {
		sb.WriteString("- 本章正文：未产出\n")
	}
	if d.LastVerdict != "" {
		fmt.Fprintf(&sb, "- 最近 Guard 结论：%s\n", d.LastVerdict)
	}
	if d.PlanMissing {
		sb.WriteString("- 规划状态：Architect 未产出可用的大纲/章纲\n")
	}
	if d.PlanIssue != "" {
		sb.WriteString("- 规划待确认：" + d.PlanIssue + "\n")
	}
	sb.WriteString("\n## 下一步建议\n")
	sb.WriteString(hint(d))
	return sb.String()
}

// hint 按当前状态给出唯一正确的下一步，避免模型在节点间乱跳。
func hint(d node.PlannerData) string {
	switch {
	case !d.BriefReady:
		return "尚未拆解用户需求：先输出任务书 JSON，再 route 到第一个执行节点。"
	case d.Finished:
		return "任务书要求的章节已全部完成：route({ \"target\": \"end\" })。"
	case d.PlanMissing:
		return "Architect 未产出可用的大纲/章纲：调用 ask_user 询问用户是否要生成大纲（选项：生成大纲 / 我来提供大纲 / 先不写），不要自行编造章纲，也不要直接结束。"
	case d.PlanIssue != "":
		return "Architect 发现创作资料存在缺失或冲突（见「规划待确认」）：调用 ask_user 询问用户如何处理（选项：自动补全 / 我来提供 / 先按现有资料继续），不要自行猜测或直接推进写作。"
	case len(d.Pipeline) > 0 && !d.PipelineHasWriter:
		return "本轮只做架构规划：architect 完成后 route({ \"target\": \"end\" })。"
	case !d.HasOutline:
		if d.SkipArchitect {
			return "本章无需章纲规划：route({ \"target\": \"writer\" }) 开始写作。"
		}
		return "当前章没有可用章纲：route({ \"target\": \"architect\" })，只规划这一章。"
	case !d.HasDraft:
		return "本章章纲已就绪、正文未产出：route({ \"target\": \"writer\" })。"
	default:
		return "本章正文已产出但尚未校验：交给 Guard 校验。"
	}
}
