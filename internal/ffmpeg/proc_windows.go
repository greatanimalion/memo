//go:build windows

package ffmpeg

import (
	"os/exec"
	"strconv"
	"syscall"
)

// hideWindow 避免 Windows 下执行 ffmpeg 时弹出控制台黑框。
func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}

// killTree 结束 ffmpeg 及其子进程，避免取消后残留。
func killTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	killer := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	hideWindow(killer)
	_ = killer.Run()
	_ = cmd.Process.Kill()
	return nil
}
