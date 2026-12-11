package bookagent

import (
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"

	"memo/internal/ai/bookagent/prompts"
	"memo/internal/ai/bookagent/store"
	"memo/internal/ai/config"
)

// captureHandoff 记录节点的结构化结果。orchestrator 仅接收 Summary；
// 下游工作节点接收完整的 Output。
func (r *bookAgentRun) captureHandoff(node, content string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return
	}
	kind := node
	if node == "orchestrator" {
		kind = "dispatch"
	}
	summary := content
	if len([]rune(summary)) > 400 {
		summary = string([]rune(summary)[:400]) + "..."
	}
	// 各角色的结构化产物写进黑板，供后续节点/轮次共享。
	if node == "architect" {
		r.board.Plan = content
		r.persistBoard()
	}
	r.handoff = agentHandoff{From: node, Kind: kind, Summary: summary, Output: content}
}

func (r *bookAgentRun) appendProgress(item string) {
	if r.board == nil {
		return
	}
	var items []string
	if err := json.Unmarshal(r.board.Progress, &items); err != nil {
		items = nil
	}
	items = append(items, item)
	raw, _ := json.Marshal(items)
	r.board.Progress = raw
	r.persistBoard()
}

// recordIssueText 把一条问题写入黑板（去重）。
func (r *bookAgentRun) recordIssueText(text string) {
	if r.board == nil || text == "" {
		return
	}
	var issues []string
	if err := json.Unmarshal(r.board.Issues, &issues); err != nil {
		issues = nil
	}
	if slices.Contains(issues, text) {
		return
	}
	issues = append(issues, text)
	raw, _ := json.Marshal(issues)
	r.board.Issues = raw
	r.persistBoard()
}

func (r *bookAgentRun) recordIssues(content string) {
	// 依据结构化结论标记判断是否通过，避免报告模板里的"未通过项"字样误触发。
	if r.guardVerdict(content) != "不通过" {
		return
	}
	summary := content
	if len([]rune(summary)) > 300 {
		summary = string([]rune(summary)[:300]) + "..."
	}
	r.recordIssueText(summary)
}

// noteTruncatedOutput 记录并提示某节点的输出被长度上限截断，避免把残缺
// 章节静默写入数据库。
func (r *bookAgentRun) noteTruncatedOutput(node string) {
	msg := fmt.Sprintf("%s 的输出达到长度上限而被截断，本轮未保存章节。建议缩短单章篇幅后重试。", node)
	r.sse.Write("message", "\n\n["+msg+"]\n")
	r.recordIssueText(msg)
}

// guardVerdict 提取“结论: 通过 / 不通过 / 待检”标记。
func (r *bookAgentRun) guardVerdict(content string) string {
	switch {
	case strings.Contains(content, "结论: 不通过"), strings.Contains(content, "结论：不通过"):
		return "不通过"
	case strings.Contains(content, "结论: 待检"), strings.Contains(content, "结论：待检"):
		return "待检"
	case strings.Contains(content, "结论: 通过"), strings.Contains(content, "结论：通过"):
		return "通过"
	}
	return ""
}

func (r *bookAgentRun) persistBoard() {
	if r.board == nil {
		return
	}
	if _, err := store.UpsertBookAgentState(r.board); err != nil {
		log.Printf("BookAgent 保存共享状态失败: %v", err)
	}
}

// recordAgentAction 记录本 Agent 刚执行完的工具结果，供上下文重建后回忆。
// 例如 Writer 保存过某章后，下一轮仍能看到“save_chapter：第1章已保存”。
func (r *bookAgentRun) recordAgentAction(name, preview string) {
	if name == "route" || r.activeAgentKey == "" {
		return
	}
	if r.agentActions == nil {
		r.agentActions = map[string][]string{}
	}
	text := clipText(strings.TrimSpace(preview), 160)
	if text == "" {
		return
	}
	line := fmt.Sprintf("- %s：%s", name, text)
	actions := r.agentActions[r.activeAgentKey]
	for _, old := range actions {
		if old == line {
			return
		}
	}
	actions = append(actions, line)
	if len(actions) > prompts.MaxAgentActions {
		actions = actions[len(actions)-prompts.MaxAgentActions:]
	}
	r.agentActions[r.activeAgentKey] = actions
}

// recordSharedContext 记录关键产出摘要，供所有 Agent 共享（公共上下文）。
func (r *bookAgentRun) recordSharedContext(text string) {
	text = clipText(strings.TrimSpace(text), 240)
	if text == "" {
		return
	}
	for _, old := range r.sharedContext {
		if old == text {
			return
		}
	}
	r.sharedContext = append(r.sharedContext, text)
	if len(r.sharedContext) > prompts.MaxSharedContext {
		r.sharedContext = r.sharedContext[len(r.sharedContext)-prompts.MaxSharedContext:]
	}
}

// compactMemoryForWindow 在 Agent 执行前检查记忆占用：
// 超过配置的上下文窗口（token，按字符数近似）时，把较旧的条目
// 合并为摘要并删除这些旧条目。
func (r *bookAgentRun) compactMemoryForWindow() {
	window := config.BookAgentContextWindow()
	if window <= 0 {
		return
	}
	used := memoryLinesTokens(r.agentActions[r.activeAgentKey]) + memoryLinesTokens(r.sharedContext)
	if used <= window {
		return
	}
	// 先压缩当前 Agent 自己的记忆，保留最近 12 条。
	if compacted, ok := compactMemoryLines(r.agentActions[r.activeAgentKey], 12); ok {
		r.agentActions[r.activeAgentKey] = compacted
		log.Printf("BookAgent 压缩 %s 私有记忆：约 %d tokens（上限 %d）", r.activeAgentKey, used, window)
	}
	used = memoryLinesTokens(r.agentActions[r.activeAgentKey]) + memoryLinesTokens(r.sharedContext)
	// 仍超限时压缩公共记忆，保留最近 24 条。
	if used > window {
		if compacted, ok := compactMemoryLines(r.sharedContext, 24); ok {
			r.sharedContext = compacted
			log.Printf("BookAgent 压缩公共记忆：约 %d tokens（上限 %d）", used, window)
		}
	}
}

// memoryLinesTokens 粗略估算记忆占用的 token 数：
// 中文按 1 字 ≈ 1 token，英文按 4 字符 ≈ 1 token，这里用字符数作为上界估计。
func memoryLinesTokens(lines []string) int {
	total := 0
	for _, line := range lines {
		total += len([]rune(line))
	}
	return total
}

// compactMemoryLines 把除最近 keep 条之外的旧条目合并成一条摘要。
func compactMemoryLines(lines []string, keep int) ([]string, bool) {
	if keep < 0 {
		keep = 0
	}
	if len(lines) <= keep+1 {
		return lines, false
	}
	cut := len(lines) - keep
	head := lines[:cut]
	tail := lines[cut:]
	var sb strings.Builder
	fmt.Fprintf(&sb, "- 早期记忆已压缩（%d 条）：", len(head))
	for i, line := range head {
		if i > 0 {
			sb.WriteString("；")
		}
		sb.WriteString(clipText(strings.TrimPrefix(strings.TrimSpace(line), "- "), 40))
	}
	out := make([]string, 0, keep+1)
	out = append(out, clipText(sb.String(), 240))
	out = append(out, tail...)
	return out, true
}
