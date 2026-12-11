package server

import (
	"github.com/go-chi/chi/v5"

	"memo/internal/ai/handler"
)

// registerBookAgentRoutes 挂载写书相关端点，实际实现位于 internal/ai/handler。
func registerBookAgentRoutes(api chi.Router) {
	handler.RegisterBookAgentRoutes(api)
}
