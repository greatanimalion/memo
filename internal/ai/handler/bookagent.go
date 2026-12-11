package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"memo/internal/ai/bookagent"
	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/service"
	"memo/internal/response"
)

// RegisterBookAgentRoutes 挂载写书相关端点：
//
//	POST /api/book-agent/tasks        后台启动任务，立即返回 taskId
//	GET  /api/book-agent/tasks/{id}   按 seq 拉取任务状态与事件
//	POST /api/book-agent/tasks/{id}/cancel
//	GET  /api/book-agent/active       查询某书进行中的任务
func RegisterBookAgentRoutes(api chi.Router) {
	api.Post("/book-agent/tasks", bookAgentTaskStartHandler)
	api.Get("/book-agent/tasks/{id}", bookAgentTaskStatusHandler)
	api.Post("/book-agent/tasks/{id}/cancel", bookAgentTaskCancelHandler)
	api.Get("/book-agent/active", bookAgentActiveTaskHandler)
	// 各 Agent 的内置系统提示词，供前端「提示词编辑」预填
	api.Get("/book-agent/prompts", bookAgentPromptsHandler)
	// 切换书籍时预热该书的后端写书上下文快照
	api.Post("/books/{bookId}/agent-context/load", bookAgentContextLoadHandler)
	// AI 大纲编写：生成全书大纲并创建主线/支线
	api.Post("/books/{bookId}/outline/generate", outlineGenerateHandler)
	// AI 大纲编写（流式）：边生成边推送总纲文本
	api.Post("/books/{bookId}/outline/generate/stream", outlineGenerateStreamHandler)
	// AI 背景生成：根据书籍信息生成背景设定
	api.Post("/books/{bookId}/background/generate", backgroundGenerateHandler)
}

// ──────────────────── 后台写书任务 ────────────────────

// bookAgentTaskStartHandler 在服务器后台启动写书任务，立即返回 taskId。
// 任务不依赖 HTTP 连接，前端可随时凭 taskId 拉取事件恢复现场。
func bookAgentTaskStartHandler(w http.ResponseWriter, r *http.Request) {
	var req bookagent.BookAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Raw(w, http.StatusBadRequest, map[string]any{"error": "Missing prompt, bookId, model, or apiKey"})
		return
	}
	if req.Prompt == "" || req.BookID == "" || req.Model == "" || req.APIKey == "" {
		response.Raw(w, http.StatusBadRequest, map[string]any{"error": "Missing prompt, bookId, model, or apiKey"})
		return
	}
	if strings.TrimSpace(req.BaseURL) == "" {
		response.Raw(w, http.StatusBadRequest, map[string]any{"error": "Missing baseUrl"})
		return
	}

	task := service.BookAgentTasks().Start(req)
	writeChatJSON(w, http.StatusOK, map[string]any{"taskId": task.ID, "status": "running"})
}

// bookAgentTaskStatusHandler 拉取任务状态与 from 之后的事件（分页 limit）。
func bookAgentTaskStatusHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	snap, ok := service.BookAgentTasks().Snapshot(id, from, limit)
	if !ok {
		response.Raw(w, http.StatusNotFound, map[string]any{"error": "未找到对应的写书任务"})
		return
	}
	writeChatJSON(w, http.StatusOK, snap)
}

// bookAgentTaskCancelHandler 取消后台写书任务。
func bookAgentTaskCancelHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !service.BookAgentTasks().Cancel(id) {
		response.Raw(w, http.StatusNotFound, map[string]any{"error": "未找到对应的写书任务"})
		return
	}
	writeChatJSON(w, http.StatusOK, chatCancelAck{Success: true, Message: "任务已取消"})
}

// bookAgentActiveTaskHandler 查询某本书当前进行中的任务，用于切页/刷新后恢复。
func bookAgentActiveTaskHandler(w http.ResponseWriter, r *http.Request) {
	bookID := strings.TrimSpace(r.URL.Query().Get("bookId"))
	if bookID == "" {
		response.Raw(w, http.StatusBadRequest, map[string]any{"error": "Missing bookId"})
		return
	}
	id, ok := service.BookAgentTasks().ActiveByBook(bookID)
	if !ok {
		writeChatJSON(w, http.StatusOK, map[string]any{"taskId": ""})
		return
	}
	writeChatJSON(w, http.StatusOK, map[string]any{"taskId": id})
}

// bookAgentPromptsHandler 返回各 Agent 的内置系统提示词，供前端编辑提示词时预填。
func bookAgentPromptsHandler(w http.ResponseWriter, r *http.Request) {
	names := node.Names()
	prompts := make(map[string]string, len(names))
	for _, name := range names {
		prompts[name] = node.Prompt(name)
	}
	writeChatJSON(w, http.StatusOK, map[string]any{"prompts": prompts})
}

// bookAgentContextLoadHandler 在前端切换书籍时调用，把该书上次任务写入
// 临时目录的上下文快照加载进进程缓存，供后续写书任务直接复用。
func bookAgentContextLoadHandler(w http.ResponseWriter, r *http.Request) {
	bookID := strings.TrimSpace(chi.URLParam(r, "bookId"))
	if bookID == "" {
		response.Raw(w, http.StatusBadRequest, map[string]any{"error": "Missing bookId"})
		return
	}
	loaded := bookagent.PrimeBookContext(bookID)
	writeChatJSON(w, http.StatusOK, map[string]any{"bookId": bookID, "loaded": loaded})
}
