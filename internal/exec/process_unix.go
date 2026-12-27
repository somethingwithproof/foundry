// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package exec

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

// runCommand runs cmd in its own session. When the command's context ends, every
// process in its group gets SIGTERM, then SIGKILL once grace has passed. Killing
// only the direct child would leave the programs a shell started running.
//
// A new session also has no terminal, so a step that prompts fails at once
// instead of stopping in the background until its timeout.
func runCommand(cmd *exec.Cmd, grace time.Duration) error {
	var deadline time.Time
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = grace
	cmd.Cancel = func() error {
		deadline = time.Now().Add(grace)
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); err != nil {
			return os.ErrProcessDone
		}
		return nil
	}

	err := cmd.Run()
	if deadline.IsZero() {
		return err
	}
	// The direct child is gone, but its descendants may still be cleaning up.
	for syscall.Kill(-cmd.Process.Pid, 0) == nil {
		if !time.Now().Before(deadline) {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}
