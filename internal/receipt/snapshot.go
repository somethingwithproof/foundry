// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package receipt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Snapshot identifies the code in a Git work tree.
type Snapshot struct {
	// Commit is empty in a repository without commits.
	Commit string `json:"commit"`
	// Tree is the Git tree ID of every file that is not ignored, including
	// uncommitted and untracked ones. Committing those files keeps the same ID.
	Tree string `json:"tree"`
	// Dirty reports whether Tree differs from the tree of Commit.
	Dirty bool `json:"dirty"`
}

// repository runs Git commands until one fails, then keeps that error.
type repository struct {
	ctx     context.Context
	err     error
	dir     string
	gitPath string
	env     []string
}

func (r *repository) git(stdin string, args ...string) string {
	if r.err != nil {
		return ""
	}
	// Do not refresh the user's index or trust a file system monitor.
	args = append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(r.ctx, r.gitPath, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = r.dir, r.env, strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			err = errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		r.err = fmt.Errorf("git %s: %w", args[3], err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

// Take identifies the code in the repository that contains dir. It changes
// neither the repository's index nor its objects.
func Take(ctx context.Context, dir string) (Snapshot, error) {
	// Pin the executable before switching from the caller's directory to the work tree.
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return Snapshot{}, fmt.Errorf("snapshot: %w", err)
	}
	if !filepath.IsAbs(gitPath) {
		return Snapshot{}, fmt.Errorf("snapshot: git: %w", exec.ErrDot)
	}
	repo := &repository{ctx: ctx, dir: dir, env: cleanEnv(), gitPath: gitPath}
	repo.dir = repo.git("", "rev-parse", "--show-toplevel")
	objects := repo.git("", "rev-parse", "--path-format=absolute", "--git-path", "objects")
	commit := repo.git("", "rev-parse", "--revs-only", "HEAD")
	committed := repo.git("", "rev-parse", "--revs-only", "HEAD^{tree}")
	// Copying entries instead of the index file drops the assume-unchanged and
	// skip-worktree flags, which would hide edits. It also forces a full reread.
	entries := repo.git("", "ls-files", "--stage", "-z")

	temp, err := os.MkdirTemp("", "ranclean-")
	if err != nil {
		return Snapshot{}, fmt.Errorf("snapshot: %w", err)
	}
	defer func() { _ = os.RemoveAll(temp) }()
	outer := repo.env
	repo.env = append(cleanEnv(),
		"GIT_INDEX_FILE="+filepath.Join(temp, "index"),
		"GIT_OBJECT_DIRECTORY="+temp,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects,
	)
	repo.git(entries, "update-index", "-z", "--index-info")
	repo.git("", "add", "--all")
	tree := repo.git("", "write-tree")
	added := repo.git("", "ls-files", "--stage", "-z")
	repo.env = outer
	repo.checkNested(added)
	if repo.err != nil {
		return Snapshot{}, fmt.Errorf("snapshot: %w", repo.err)
	}
	return Snapshot{Commit: commit, Tree: tree, Dirty: tree != committed}, nil
}

// checkNested refuses submodules and other nested repositories with uncommitted
// changes. The tree records only their commit, so it would miss those changes.
func (r *repository) checkNested(entries string) {
	for entry := range strings.SplitSeq(entries, "\x00") {
		meta, path, _ := strings.Cut(entry, "\t")
		if !strings.HasPrefix(meta, "160000 ") {
			continue
		}
		if _, err := os.Lstat(filepath.Join(r.dir, path, ".git")); err != nil {
			continue // A submodule that is not checked out has no files.
		}
		if r.git("", "-C", path, "status", "--porcelain", "--ignore-submodules=none") != "" {
			r.err = fmt.Errorf("nested repository %q has uncommitted changes", path)
		}
	}
}

// cleanEnv drops the variables that Git sets for hooks. They would point Git at
// another index, or at the outer repository when it inspects a nested one.
func cleanEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		switch name, _, _ := strings.Cut(entry, "="); name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_INDEX_FILE",
			"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
		default:
			env = append(env, entry)
		}
	}
	return env
}
