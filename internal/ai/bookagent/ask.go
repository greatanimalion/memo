package bookagent

// 通用的「向用户提问」模块。
//
// 任何 Agent 在信息不确定时（例如用户提到的章节/角色不唯一、需求缺少关键项）
// 都可以通过 ask_user 工具或 r.askUser 把候选项推送给前端，由用户自己选择。
// 推送后本轮流程立即暂停（awaitingInput），用户选定后前端会把选项文本作为
// 新的用户消息发回，开启下一轮任务；模型不会自行猜测。

import (
	"fmt"
	"strings"
)

// askUser 把问题与候选项推送到前端，并暂停本轮运行。
// 返回给模型的文本说明「已等待用户选择，不要自行挑选」。
func (r *bookAgentRun) askUser(question string, options []askOption) (string, error) {
	question = strings.TrimSpace(question)
	if question == "" {
		return "提问失败：缺少 question", nil
	}
	if len(options) == 0 {
		return "提问失败：至少需要一个候选项", nil
	}
	if r.sse != nil {
		r.sse.Write("ask_user", jsonPayload(askUserEvent{
			Agent:    r.currentAgent,
			Question: question,
			Options:  options,
		}))
		r.sse.Write("message", fmt.Sprintf("\n\n[等待选择] %s\n", question))
	}
	r.awaitingInput = true

	var sb strings.Builder
	sb.WriteString(question)
	sb.WriteString("候选项已返回前端等待用户选择，本轮暂停；请不要自行挑选或继续推进：")
	for _, o := range options {
		if o.Description != "" {
			fmt.Fprintf(&sb, "\n- %s（%s）", o.Label, o.Description)
		} else {
			fmt.Fprintf(&sb, "\n- %s", o.Label)
		}
	}
	return sb.String(), nil
}

// toolAskUser 是 ask_user 工具的实现：Agent 主动向用户提问并给出候选项。
func (r *bookAgentRun) toolAskUser(args askUserArgs) (string, error) {
	options := make([]askOption, 0, len(args.Options))
	for _, raw := range args.Options {
		label := strings.TrimSpace(raw)
		if label == "" {
			continue
		}
		options = append(options, askOption{Label: label, Value: label})
	}
	return r.askUser(args.Question, options)
}
