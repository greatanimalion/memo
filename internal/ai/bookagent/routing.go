package bookagent

import (
	"fmt"
	"hash/crc32"
	"strings"

	"memo/internal/ai/bookagent/prompts"
)

// progressKey 是流程进度的指纹：章节游标、当前章节 id、大纲长度、
// 角色决策数量与正文内容。
func (r *bookAgentRun) progressKey() string {
	return fmt.Sprintf("%d|%s|%d|%d|%d|%t|%d|%t|%t",
		r.completedChapters, r.chapterID, len(r.outlineChapters),
		r.lastDraftCursor, crc32.ChecksumIEEE([]byte(r.lastDraft)),
		r.castPrepared, len(r.castQueue), r.chapterFinalized, r.brief != nil)
}

// trackStall 在每次节点执行结束后记录进度；连续无进展达到上限返回 false。
func (r *bookAgentRun) trackStall() bool {
	key := r.progressKey()
	if key != r.lastProgressKey {
		r.lastProgressKey = key
		r.stalledCalls = 0
		return true
	}
	r.stalledCalls++
	return r.stalledCalls < prompts.MaxStalledCalls
}

// enterNode 检查并记录节点在本章内的执行次数；超出预算返回 false。
func (r *bookAgentRun) enterNode(node string) bool {
	if r.nodeCalls == nil {
		r.nodeCalls = map[string]int{}
	}
	if r.nodeCalls[node] >= prompts.MaxNodeCallsPerChapter {
		return false
	}
	r.nodeCalls[node]++
	return true
}

// totalChapters 返回本次任务要求的总章节数（0 表示未指定）。
func (r *bookAgentRun) totalChapters() int {
	if r.brief != nil && r.brief.Chapters > 0 {
		return r.brief.Chapters
	}
	return r.constraints.Chapters
}

// isMultiChapter 报告本次任务是否要写多章（长篇小说）。
func (r *bookAgentRun) isMultiChapter() bool {
	return strings.EqualFold(strings.TrimSpace(r.workType), "novel")
}

// planFinished 报告本次任务是否已经写完：唯一合法的小说结束条件是
// 「任务书要求的章节数全部完成」，而不是某一轮章纲用完。
func (r *bookAgentRun) planFinished() bool {
	if r.completedChapters > 0 && (r.isEditTask() || !r.isMultiChapter()) {
		return true
	}
	if total := r.totalChapters(); total > 0 {
		return r.completedChapters >= total
	}
	return len(r.outlineChapters) > 0 && !r.hasMoreChapters()
}

// afterGuard 处理 Guard 结论：通过才定稿写回并推进章节；不通过退回 Writer
// 一次；没有结论时重检一次，仍无结论按通过处理并记录问题。
func (r *bookAgentRun) afterGuard() string {
	switch r.lastVerdict {
	case "通过":
		r.finalizeCurrentChapter()
		r.markChapterComplete()
		return "planner"
	case "不通过":
		if !r.reworkPending {
			// 退回 writer 重写当前章，保留章节 id 以便更新同一行。
			r.reworkPending = true
			r.clearPendingRoute()
			return "writer"
		}
		// 返工后仍不通过：保留当前版本并记录问题，避免死循环。
		r.recordIssueText("返工后 Guard 仍判定不通过，已保留当前版本")
		r.finalizeCurrentChapter()
		r.markChapterComplete()
		return "planner"
	default:
		if r.guardRetries < 1 {
			r.guardRetries++
			r.clearPendingRoute()
			return "guard"
		}
		r.recordIssueText("Guard 未输出结论标记，已按通过处理")
		r.finalizeCurrentChapter()
		r.markChapterComplete()
		return "planner"
	}
}

// routeFromPlanner 实现 Planner 的分支判断：只有全书写完才结束，
// 没有当前章章纲时先规划，章纲就绪后进入写作。
func (r *bookAgentRun) routeFromPlanner(target string) string {
	if r.planFinished() {
		return prompts.End
	}
	// Planner 明确要求结束时收尾（章节是否写完由上面的终局判断保证）。
	if target == prompts.End {
		return prompts.End
	}
	// Architect 本轮没有产出可用规划：不伪造章节，也不再退回 Architect 空转。
	if r.planMissing {
		return prompts.End
	}
	// Architect 发现资料缺失/冲突且没有向用户提问：不带着问题继续写作。
	if r.planIssue != "" {
		return prompts.End
	}
	// 只做架构规划、不含写作步骤的任务：章纲规划完即收尾。
	if len(r.pipeline) > 0 && !r.pipelineHas("writer") {
		if !r.skipArchitect() && !r.hasMoreChapters() {
			return "architect"
		}
		return prompts.End
	}
	// 当前章没有可用章纲：让 Architect 只规划当前这一章。
	if !r.hasMoreChapters() {
		if !r.skipArchitect() {
			return "architect"
		}
		return r.routeToWriter()
	}
	// 当前章还没有正文：进入写作（先按章纲激活角色）。
	if r.currentDraft() == "" {
		// Planner 明确要求重新规划时允许回到 Architect，但同一章只接受一次。
		if target == "architect" && !r.skipArchitect() && r.architectPlanOrder != r.chapterNumber() {
			return "architect"
		}
		return r.routeToWriter()
	}
	// 正文已落库但尚未校验：补一次 Guard。
	return "guard"
}

// routeToWriter 在进入写作前先准备本章角色（cast 是确定性节点，不调用模型）。
func (r *bookAgentRun) routeToWriter() string {
	if !r.castPrepared {
		return "cast"
	}
	return "writer"
}

// takePendingRoute 读取并清空待处理的 route 目标。
func (r *bookAgentRun) takePendingRoute() string {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	target := r.pendingRoute
	r.pendingRoute = ""
	return target
}

func (r *bookAgentRun) clearPendingRoute() {
	r.pendingMu.Lock()
	r.pendingRoute = ""
	r.pendingMu.Unlock()
}

// abortRun 记录问题并向前端输出明确的终止原因；置位 aborted 后不再补发 done。
func (r *bookAgentRun) abortRun(reason string) {
	r.recordIssueText(reason)
	r.aborted = true
	if r.sse != nil {
		r.sse.Write("error", reason)
	}
}
