package ffmpeg

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"memo/internal/config"
)

// Status 描述当前 ffmpeg 的可用状态，供设置页展示。
type Status struct {
	Available bool   `json:"available"`
	Path      string `json:"path"`
	Source    string `json:"source"` // setting | path | bundled | common | none
	Version   string `json:"version"`
	FFprobe   string `json:"ffprobe,omitempty"`
	Error     string `json:"error,omitempty"`
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "ffmpeg.exe"
	}
	return "ffmpeg"
}

func ffprobeName() string {
	if runtime.GOOS == "windows" {
		return "ffprobe.exe"
	}
	return "ffprobe"
}

func isFile(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// NormalizePath 允许用户填写 ffmpeg 可执行文件或其所在目录。
func NormalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return filepath.Join(p, executableName())
	}
	return p
}

// Version 执行 `ffmpeg -version` 并返回首行版本信息。
func Version(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, "-version")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(out))
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = line[:idx]
	}
	if line == "" {
		line = "ffmpeg"
	}
	return line, nil
}

// FindFFprobe 优先使用与 ffmpeg 同目录的 ffprobe，其次回退 PATH。
func FindFFprobe(ffmpegPath string) string {
	candidate := filepath.Join(filepath.Dir(ffmpegPath), ffprobeName())
	if isFile(candidate) {
		return candidate
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		return p
	}
	return ""
}

func commonCandidates() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		out = append(out, filepath.Join(dir, executableName()))
		out = append(out, filepath.Join(dir, "ffmpeg", executableName()))
	}
	if runtime.GOOS == "windows" {
		out = append(out, `C:\ffmpeg\bin\ffmpeg.exe`)
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			out = append(out, filepath.Join(pf, "ffmpeg", "bin", "ffmpeg.exe"))
		}
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			out = append(out, filepath.Join(la, "Microsoft", "WinGet", "Links", "ffmpeg.exe"))
		}
	}
	return out
}

type candidate struct {
	path   string
	source string
}

// Resolve 按 设置项 → PATH → 应用同目录/常见目录 的顺序查找 ffmpeg。
func Resolve() Status {
	configured := NormalizePath(config.LoadFFmpegSettings().Path)

	var candidates []candidate
	if configured != "" {
		candidates = append(candidates, candidate{configured, "setting"})
	}
	if lp, err := exec.LookPath("ffmpeg"); err == nil {
		candidates = append(candidates, candidate{lp, "path"})
	}
	for _, p := range commonCandidates() {
		candidates = append(candidates, candidate{p, "common"})
	}

	var firstErr string
	for _, c := range candidates {
		if !isFile(c.path) {
			continue
		}
		version, err := Version(c.path)
		if err != nil {
			if firstErr == "" {
				firstErr = err.Error()
			}
			continue
		}
		return Status{
			Available: true,
			Path:      c.path,
			Source:    c.source,
			Version:   version,
			FFprobe:   FindFFprobe(c.path),
		}
	}

	status := Status{Source: "none"}
	if configured != "" && !isFile(configured) {
		status.Error = "设置中的 ffmpeg 路径不存在"
	} else if firstErr != "" {
		status.Error = firstErr
	} else {
		status.Error = "未找到 ffmpeg，请在设置中指定路径或将其加入 PATH"
	}
	return status
}

// CheckPath 校验指定路径是否是可执行的 ffmpeg，返回其状态。
func CheckPath(path string) Status {
	p := NormalizePath(path)
	if p == "" {
		return Status{Source: "none", Error: "路径为空"}
	}
	if !isFile(p) {
		return Status{Source: "setting", Error: "文件不存在"}
	}
	version, err := Version(p)
	if err != nil {
		return Status{Path: p, Source: "setting", Error: err.Error()}
	}
	return Status{
		Available: true,
		Path:      p,
		Source:    "setting",
		Version:   version,
		FFprobe:   FindFFprobe(p),
	}
}
