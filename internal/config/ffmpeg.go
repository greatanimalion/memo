package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// FFmpegSettings 保存与外部 ffmpeg 相关的用户设置。
type FFmpegSettings struct {
	Path string `json:"ffmpegPath"`
}

var ffmpegSettingsMu sync.Mutex

// FFmpegSettingsPath 返回 ffmpeg 设置的持久化文件路径。
func FFmpegSettingsPath() string { return filepath.Join(DataDir(), "settings.json") }

// LoadFFmpegSettings 读取设置；文件不存在或损坏时返回空设置。
func LoadFFmpegSettings() FFmpegSettings {
	ffmpegSettingsMu.Lock()
	defer ffmpegSettingsMu.Unlock()

	var s FFmpegSettings
	data, err := os.ReadFile(FFmpegSettingsPath())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	return s
}

// SaveFFmpegSettings 持久化设置，自动创建数据目录。
func SaveFFmpegSettings(s FFmpegSettings) error {
	ffmpegSettingsMu.Lock()
	defer ffmpegSettingsMu.Unlock()

	if err := os.MkdirAll(DataDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(FFmpegSettingsPath(), data, 0o644)
}
