package config

import (
	"os"
	"strconv"
	"strings"
)

// ModelConfig 是 OpenAI 兼容接口配置。两个字段均来自前端：用户在
// APIKey 页面自行添加模型与 base URL，后端不保存预设列表。
type ModelConfig struct {
	Model string `json:"model"`
	URL   string `json:"url"`
}

// DefaultBookAgentContextWindow 是写书 Agent 上下文窗口的默认上限（token）。
// 与主流模型窗口对齐：默认 128K，可通过环境变量调到 1M。
const DefaultBookAgentContextWindow = 131072

// BookAgentContextWindow 返回写书 Agent 的上下文窗口上限（token）。
// 可用环境变量 MEMORY_BOOK_AGENT_CONTEXT_WINDOW 覆盖（如 1048576 表示 1M）。
func BookAgentContextWindow() int {
	if v := strings.TrimSpace(os.Getenv("MEMORY_BOOK_AGENT_CONTEXT_WINDOW")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return DefaultBookAgentContextWindow
}

// ResolveRequest 将前端传入的模型 id 与 base URL 转为接口配置，
// 除裁剪空白外不做其他改动。
func ResolveRequest(name, baseURL string) ModelConfig {
	return ModelConfig{
		Model: strings.TrimSpace(name),
		URL:   strings.TrimSpace(baseURL),
	}
}
