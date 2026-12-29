// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"io"
	"os"
	"strings"
)

const (
	tailLines = 20
	tailBytes = 4096
)

// Failure describes the step that made a run fail, with enough output to act on
// without opening the full log.
type Failure struct {
	ID       string `json:"id"`
	Error    string `json:"error"`
	LogFile  string `json:"log_file,omitempty"`
	LogTail  string `json:"log_tail,omitempty"`
	ExitCode int    `json:"exit_code"`
}

func newFailure(result StepResult) *Failure {
	return &Failure{
		ID:       result.ID,
		Error:    result.Error,
		ExitCode: result.ExitCode,
		LogFile:  result.LogFile,
		LogTail:  tailLog(result.LogFile),
	}
}

// tailLog returns the last lines of a log. The summary is a convenience, so a log
// that cannot be read gives an empty tail instead of hiding the failure itself.
func tailLog(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()

	size, _ := file.Seek(0, io.SeekEnd)
	start := max(0, size-tailBytes)
	data, _ := io.ReadAll(io.NewSectionReader(file, start, tailBytes))
	text := strings.TrimRight(strings.ToValidUTF8(string(data), "\uFFFD"), "\r\n")
	if start > 0 {
		// The first line is probably cut. Keep it only if there is nothing else.
		if _, whole, ok := strings.Cut(text, "\n"); ok {
			text = whole
		}
	}
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-tailLines):], "\n")
}
