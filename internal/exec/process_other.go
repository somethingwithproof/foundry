// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package exec

import (
	"os/exec"
	"time"
)

// runCommand runs cmd. Without Unix process groups, ending the context kills only
// the direct child.
func runCommand(cmd *exec.Cmd, _ time.Duration) error {
	return cmd.Run()
}
