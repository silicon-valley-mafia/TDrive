//go:build !windows

package file

import (
	"os/exec"
	"syscall"
)

// prepareURLToolCommand starts helpers in their own process group so
// cancellation reaches yt-dlp's FFmpeg/aria2c children as well.
func prepareURLToolCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
