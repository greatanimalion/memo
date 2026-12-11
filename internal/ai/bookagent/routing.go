package bookagent

import (
	"fmt"
	"hash/crc32"
	"log"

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

func (r *bookAgentRun) routePhase() string {
	// Guard 结论处理：通过才定稿写回台账并推进章节；不通过退回 Writer 一次。
	if r.currentPhase == "guard" {
		switch r.lastVerdict {
		case "通过":
			r.finalizeCurrentChapter()
			r.markChapterComplete()
			return "orchestrator"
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
			return "orchestrator"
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
			return "orchestrator"
		}
	}

	r.pendingMu.Lock()
	target := r.pendingRoute
	r.pendingRoute = ""
	r.pendingMu.Unlock()

	// 拒绝非法跳转，交由下方按阶段兜底，避免节点间互相跳转形成死循环。
	if target != "" && !prompts.RouteAllowed(r.currentPhase, target) {
		log.Printf("BookAgent 非法路由 %s -> %s，已忽略", r.currentPhase, target)
		target = ""
	}
	// Planner 只负责拆解需求：完成后统一交给 Orchestrator 分发，
	// 不直接跳转到 Architect/Writer 等执行节点。
	if r.currentPhase == "planner" {
		return "orchestrator"
	}
	// 只有调度层可以结束流程，防止 Writer/Guard 绕过校验直接收尾。
	if target == "end" && r.currentPhase != "orchestrator" {
		target = ""
	}

	// writer 未成功落库章节却请求离开（或没有 route）：重试一次，避免
	// 空章节进入校验流程造成“幽灵完成”。
	if r.currentPhase == "writer" && r.chapterID == "" && r.writerRetries < 1 &&
		(target == "" || target == "guard") {
		r.writerRetries++
		return "writer"
	}

	// 首轮调度必须先拆解用户需求：orchestrator 的任何跳转都先进入 planner。
	if r.currentPhase == "orchestrator" && !r.plannerTried {
		return "planner"
	}

	if target == "end" {
		return prompts.End
	}
	if len(r.outlineChapters) > 0 && !r.hasMoreChapters() {
		return prompts.End
	}

	switch target {
	case "architect":
		return "architect"
	case "writer":
		if len(r.outlineChapters) == 0 {
			return "architect"
		}
		if !r.castPrepared {
			return "cast"
		}
		return "writer"
	case "guard":
		if r.currentDraft() == "" {
			// Writer 已连续多轮没有产出正文：不再退回 Writer 形成死循环，
			// 直接终止本轮运行并给出可理解的原因。
			if r.writerMisses >= prompts.MaxWriterMisses {
				r.abortRun(fmt.Sprintf("Writer 连续 %d 轮未产出本章正文（第%d章），已停止；已完成章节已保存，请重试",
					r.writerMisses, r.chapterNumber()))
				return prompts.End
			}
			return "writer"
		}
		return "guard"
	}

	// 模型没有调用 route：按阶段兜底。
	switch r.currentPhase {
	case "orchestrator":
		if len(r.outlineChapters) == 0 {
			return "architect"
		}
		if !r.castPrepared {
			return "cast"
		}
		if r.currentDraft() != "" {
			return "guard"
		}
		return "writer"
	case "architect":
		if len(r.outlineChapters) == 0 {
			return "orchestrator"
		}
		return "cast"
	case "writer":
		return "guard"
	default:
		return "orchestrator"
	}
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
