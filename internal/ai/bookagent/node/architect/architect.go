package architect

import (
	"context"
	"fmt"
	"strings"

	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/bookagent/node/planner"
	"memo/internal/ai/llm"
)

const Name = "architect"

// 单次节点执行内最多回放的模型轮次。
const maxRounds = 4

type agent struct{}

// Agent 是总纲规划节点：读取数据库现有资料后输出结构化 JSON，并可用
// 设定类工具补齐/修正背景、人物与大纲。
var Agent node.Agent = agent{}

func (agent) Name() string { return Name }

func (agent) Prompt() string { return systemPrompt }

// Tools 只声明 submit_plan：Architect 通过工具参数提交结构化规划，
// 不写正文、不切换路由。
func (agent) Tools() []string {
	return []string{"submit_plan"}
}

// Run 执行 Architect：先按数据库现状组装上下文，模型通过 submit_plan 工具
// 提交规划并落库。architect → planner 由调度层固定。
func (a agent) Run(ctx context.Context, in node.Input, env node.Env) (node.Result, error) {
	msgs := buildMessages(ctx, in, env)
	tools := a.Tools()

	var last *llm.Message
	var planArgs string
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
			// submit_plan 的参数就是规划本身，不需要再执行工具：落库由节点统一完成。
			if tc.Function.Name == "submit_plan" && strings.TrimSpace(tc.Function.Arguments) != "" {
				planArgs = tc.Function.Arguments
				continue
			}
			// 其它调用一律拒绝，便于模型在下一轮改正。
			toolMsg := llm.Message{
				Role:       "tool",
				Content:    "Architect 只接受 submit_plan 工具调用",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
			}
			msgs = append(msgs, toolMsg)
			if err := env.AppendHistory(ctx, Name, toolMsg); err != nil {
				return node.Result{}, err
			}
		}
		// 规划已提交：本轮结束，不再消耗额外模型调用。
		if planArgs != "" {
			break
		}
	}

	// 规划只通过 submit_plan 工具产出；没有提交视为没有可用规划。
	if !env.ApplyArchitectPlan(planArgs) {
		env.MarkPlanMissing()
		return node.Result{Message: last, Route: planner.Name}, nil
	}
	env.RecordSharedContext(fmt.Sprintf("章纲已规划：共 %d 章，当前第 %d 章《%s》",
		env.OutlineCount(), env.ChapterNumber(), env.CurrentChapterTitle()))
	env.RefreshCommonContext()
	// 显式声明下一节点：architect 固定回到 planner 核对进度。
	return node.Result{Message: last, Route: planner.Name}, nil
}

// buildMessages 组装 Architect 自己的上下文：它需要用户需求、任务书、
// 篇幅要求、用户既定大纲与本次规划范围，不注入章节正文或台账细节。
func buildMessages(ctx context.Context, in node.Input, env node.Env) []llm.Message {
	system := env.SystemPrompt(Name, in.Prompt)
	if background := env.UserBackground(); background != "" {
		system += "\n\n## 已有的背景设定\n\n" + background
	}
	if characters := env.ExistingCharacters(); characters != "" {
		system += "\n\n## 已有人物信息\n\n" + characters
	}
	if outline := env.UserOutline(true); outline != "" {
		system += "\n\n## 已有大纲信息\n\n" + outline
	}

	msgs := []llm.Message{{Role: "system", Content: system}}
	if summary := env.HistorySummary(); summary != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 历史对话摘要\n" + summary})
	}
	if board := env.BoardSummary(); board != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 项目共享状态\n" + board})
	}
	if info := env.BookInfo(); info != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: "## 数据库现有书籍与章节\n" + info})
	}
	if state := env.SharedState(); !state.Empty() {
		var sb strings.Builder
		if state.CompletedChapters > 0 {
			fmt.Fprintf(&sb, "- 已完成章节：%d 章\n", state.CompletedChapters)
		}
		for _, line := range state.Progress {
			sb.WriteString("- " + line + "\n")
		}
		if sb.Len() > 0 {
			msgs = append(msgs, llm.Message{Role: "system", Content: "## 公共上下文\n" + sb.String()})
		}
	}
	if history, err := env.LoadHistory(ctx, Name); err == nil && len(history) > 0 {
		msgs = append(msgs, history...)
	}

	var sb strings.Builder
	if brief := env.BriefSection(); brief != "" {
		sb.WriteString(brief)
	}
	if env.PipelineHas("writer") {
		next := env.NextChapterOrder()
		if written := env.WrittenChapters(); written > 0 {
			fmt.Fprintf(&sb, "\n\n## 本次规划范围\n本书已完成 %d 章。本次只规划第 %d 章的章纲，"+
				"chapters 数组只放这一章，order 必须是 %d；总纲与全部卷纲按全书规划完整。\n",
				written, next, next)
		} else {
			fmt.Fprintf(&sb, "\n\n## 本次规划范围\n本次只规划第 %d 章的章纲，chapters 数组只放这一章，order 必须是 %d；"+
				"总纲与全部卷纲按全书规划完整，后续章节由 Planner 在写完本章后再安排你规划。\n", next, next)
		}
	}
	if prev := node.PreviousSection(in.Previous); prev != "" {
		sb.WriteString("\n\n")
		sb.WriteString(prev)
	}
	msgs = append(msgs, llm.Message{Role: "user", Content: sb.String()})
	return node.TrimMessages(msgs, node.MaxInputTokens)
}
