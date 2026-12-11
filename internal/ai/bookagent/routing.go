package bookagent

import (
	"fmt"
	"hash/crc32"
	"log"
	"strings"

	"memo/internal/ai/bookagent/prompts"
)

// hasPendingRoute 报告是否有待处理的 route 目标（加锁读取）。
func (r *bookAgentRun) hasPendingRoute() bool {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	return r.pendingRoute != ""
}

// progressKey 是流程进度的指纹：章节游标、当前章节 id、大纲长度、
// 角色决策数量与正文内容。
func (r *bookAgentRun) progressKey() string {
	return fmt.Sprintf("%d|%s|%d|%d|%d|%t|%d|%t|%t",
		r.completedChapters, r.chapterID, len(r.outlineChapters),
		r.lastDraftCursor, crc32.ChecksumIEEE([]byte(r.lastDraft)),
		r.castPrepared, len(r.castQueue), r.chapterFinalized, r.brief != nil)
}

// trackStall 在每次节点/工具轮结束后记录进度；连续无进展达到上限返回 false。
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
// 其余任务（短文、文章、剧本、润色、修改）写完一篇即结束。
func (r *bookAgentRun) isMultiChapter() bool {
	return strings.EqualFold(strings.TrimSpace(r.workType), "novel")
}

// planFinished 报告本次任务是否已经写完：唯一合法的小说结束条件是
// 「任务书要求的章节数全部完成」，而不是某一轮章纲用完。
func (r *bookAgentRun) planFinished() bool {
	// 单篇任务（修改 / 润色 / 短文 / 文章 / 剧本）：校验完成即结束。
	if r.completedChapters > 0 && (r.isEditTask() || !r.isMultiChapter()) {
		return true
	}
	if total := r.totalChapters(); total > 0 {
		return r.completedChapters >= total
	}
	// 未指定章节数时按已规划章纲兜底，避免死循环。
	return len(r.outlineChapters) > 0 && !r.hasMoreChapters()
}

// routePhase 计算下一个节点。节点之间的固定边由这里强制：
// architect → planner、writer → guard、guard → planner；
// 只有 planner 进入 architect / writer / end 的分支交给 Planner 判断。
func (r *bookAgentRun) routePhase() string {
	// Guard 结论处理：通过才定稿写回台账并推进章节；不通过退回 Writer 一次。
	if r.currentPhase == "guard" {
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
			// 没有结论标记：重检一次；仍无结论则按通过处理并记录问题。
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

	target := r.takePendingRoute()

	switch r.currentPhase {
	case "architect":
		// 固定边：Architect 规划完章纲一定回到 Planner 核对进度。
		return "planner"
	case "writer":
		// 固定边：Writer 完成后一定进入 Guard 校验。
		if r.chapterID == "" && r.currentDraft() == "" {
			// Writer 已连续多轮没有产出正文：不再退回 Writer 形成死循环，
			// 直接终止本轮运行并给出可理解的原因。
			if r.writerMisses >= prompts.MaxWriterMisses {
				r.abortRun(fmt.Sprintf("Writer 连续 %d 轮未产出本章正文（第%d章），已停止；已完成章节已保存，请重试",
					r.writerMisses, r.chapterNumber()))
				return prompts.End
			}
			// 未落库章节却请求离开：重试一次，避免空章节进入校验流程。
			if r.writerRetries < 1 {
				r.writerRetries++
				return "writer"
			}
		}
		return "guard"
	case "planner":
		if target != "" && !prompts.RouteAllowed("planner", target) {
			log.Printf("BookAgent 非法路由 planner -> %s，已忽略", target)
			target = ""
		}
		return r.routeFromPlanner(target)
	}
	// 未知阶段一律交回中枢，由 Planner 按状态纠偏。
	return "planner"
}

// routeFromPlanner 实现 Planner 的分支判断：只有全书写完才结束，
// 没有当前章章纲时先规划，章纲就绪后进入写作。
func (r *bookAgentRun) routeFromPlanner(target string) string {
	if r.planFinished() {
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
		// Planner 明确要求重新规划时允许回到 Architect，但同一章只接受一次，
		// 避免 architect ↔ planner 反复空转。
		if target == "architect" && r.architectPlanOrder != r.chapterNumber() {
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
