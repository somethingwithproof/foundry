// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package receipt

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	runner "github.com/somethingwithproof/ranclean/internal/exec"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newRepo returns a repository with one commit.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, dir, "code.txt", "one\n")
	write(t, dir, ".gitignore", "*.log\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "first")
	return dir
}

func take(t *testing.T, dir string) Snapshot {
	t.Helper()
	s, err := Take(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCleanSnapshotMatchesTheCommit(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	want := Snapshot{Commit: git(t, dir, "rev-parse", "HEAD"), Tree: git(t, dir, "rev-parse", "HEAD^{tree}")}
	if got := take(t, dir); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSnapshotSeesEveryKindOfChange(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T, dir string){
		"edited":    func(t *testing.T, dir string) { write(t, dir, "code.txt", "two\n") },
		"untracked": func(t *testing.T, dir string) { write(t, dir, "new file.txt", "x") },
		"deleted": func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "code.txt")); err != nil {
				t.Fatal(err)
			}
		},
		"executable": func(t *testing.T, dir string) {
			if err := os.Chmod(filepath.Join(dir, "code.txt"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"hidden by assume-unchanged": func(t *testing.T, dir string) {
			git(t, dir, "update-index", "--assume-unchanged", "code.txt")
			write(t, dir, "code.txt", "two\n")
		},
		"hidden by skip-worktree": func(t *testing.T, dir string) {
			git(t, dir, "update-index", "--skip-worktree", "code.txt")
			write(t, dir, "code.txt", "two\n")
		},
		"tracked although ignored": func(t *testing.T, dir string) {
			write(t, dir, "kept.log", "x")
			git(t, dir, "add", "-f", "kept.log")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)
			before := take(t, dir)
			change(t, dir)
			after := take(t, dir)
			if after.Tree == before.Tree || !after.Dirty || after.Commit != before.Commit {
				t.Fatalf("before %+v, after %+v", before, after)
			}
		})
	}
}

func TestSnapshotLeavesTheRepositoryAlone(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "code.txt", "two\n")
	write(t, dir, "new.txt", "new\n")
	state := func() string {
		return git(t, dir, "status", "--porcelain") + "\n" + git(t, dir, "count-objects", "-v")
	}
	before := state()
	take(t, dir)
	if after := state(); after != before {
		t.Fatalf("before:\n%s\nafter:\n%s", before, after)
	}
}

func TestIgnoredFilesDoNotCount(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	before := take(t, dir)
	write(t, dir, "debug.log", "noise")
	if after := take(t, dir); after != before {
		t.Fatalf("before %+v, after %+v", before, after)
	}
}

func TestSnapshotCoversTheWholeRepositoryFromASubdirectory(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	sub := filepath.Join(dir, "sub")
	write(t, sub, "a.txt", "a")
	if got, want := take(t, sub), take(t, dir); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCommittingTestedFilesKeepsTheTree(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "code.txt", "two\n")
	tested := take(t, dir)
	git(t, dir, "commit", "-qam", "second")
	if got := take(t, dir); got.Tree != tested.Tree || got.Dirty || got.Commit == tested.Commit {
		t.Fatalf("tested %+v, committed %+v", tested, got)
	}
}

func TestRepositoryWithoutCommits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, dir, "code.txt", "one\n")
	if got := take(t, dir); got.Commit != "" || got.Tree == "" || !got.Dirty {
		t.Fatalf("got %+v", got)
	}
}

func TestDirtyNestedRepositoryIsRefused(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	git(t, dir, "submodule", "add", "-q", newRepo(t), "dep")
	git(t, dir, "commit", "-qm", "add dep")
	if got := take(t, dir); got.Dirty {
		t.Fatalf("clean submodule reported as %+v", got)
	}
	// Git records only a submodule's commit, so an edit inside it leaves the tree the same.
	write(t, dir, "dep/code.txt", "two\n")
	if got, err := Take(t.Context(), dir); err == nil || !strings.Contains(err.Error(), `"dep"`) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestUninitializedSubmoduleIsAccepted(t *testing.T) {
	t.Parallel()
	origin := newRepo(t)
	git(t, origin, "submodule", "add", "-q", newRepo(t), "dep")
	git(t, origin, "commit", "-qm", "add dep")
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, origin, "clone", "-q", origin, clone)
	if got := take(t, clone); got.Dirty {
		t.Fatalf("got %+v", got)
	}
}

func TestSnapshotErrors(t *testing.T) {
	t.Parallel()
	if _, err := Take(t.Context(), t.TempDir()); err == nil {
		t.Error("accepted a directory outside Git")
	}
	// Git cannot record a nested repository that has no commit.
	dir := newRepo(t)
	git(t, dir, "init", "-q", "nested")
	write(t, dir, "nested/file", "x")
	if _, err := Take(t.Context(), dir); err == nil {
		t.Error("accepted files that Git could not record")
	}
}

func TestSnapshotRequiresAbsoluteGitPath(t *testing.T) {
	dir := newRepo(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := Take(t.Context(), dir); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("missing git: %v", err)
	}

	// Even a caller that permits relative PATH entries must not select a
	// different Git executable when the snapshot changes directories.
	t.Chdir(t.TempDir())
	for _, name := range []string{"git", "git.exe"} {
		if err := os.WriteFile(name, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", ".")
	t.Setenv("GODEBUG", "execerrdot=0")
	if _, err := Take(t.Context(), dir); !errors.Is(err, exec.ErrDot) {
		t.Fatalf("relative git: %v", err)
	}
}

func TestSnapshotNeedsATemporaryDirectory(t *testing.T) {
	dir := newRepo(t)
	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	if _, err := Take(t.Context(), dir); err == nil {
		t.Error("ignored an unusable temporary directory")
	}
}

// A Git hook runs with these variables set, and they must not redirect a snapshot.
func TestSnapshotInsideAHook(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "submodule", "add", "-q", newRepo(t), "dep")
	write(t, dir, "code.txt", "two\n")
	want := take(t, dir)
	t.Setenv("GIT_DIR", filepath.Join(dir, ".git"))
	t.Setenv("GIT_INDEX_FILE", filepath.Join(dir, ".git", "index"))
	if got := take(t, dir); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()
	order := []string{"lint", "test"}
	now := Snapshot{Commit: "c2", Tree: "tree"}
	for _, tc := range []struct {
		name   string
		change func(r *Receipt)
		want   []string
	}{
		{"valid", func(*Receipt) {}, nil},
		{"tested before the commit was made", func(r *Receipt) { r.Commit, r.Dirty = "c1", true }, nil},
		{"code changed", func(r *Receipt) { r.Tree = "old" }, []string{"stale_code"}},
		{"config changed", func(r *Receipt) { r.ConfigHash = "old" }, []string{"stale_config"}},
		{"other profile", func(r *Receipt) { r.Profile = "quick" }, []string{"wrong_profile"}},
		{"changed while running", func(r *Receipt) { r.ChangedDuringRun = true }, []string{"changed_during_run"}},
		{"step missing", func(r *Receipt) { r.Steps = r.Steps[1:] }, []string{"partial"}},
		{"step failed", func(r *Receipt) { r.Steps[1].Status = "failed" }, []string{"failed"}},
		{"run failed", func(r *Receipt) { r.Status = "failed" }, []string{"failed"}},
		{"several", func(r *Receipt) { r.Tree, r.Steps = "old", nil }, []string{"stale_code", "partial"}},
	} {
		r := &Receipt{
			Version: Version, Profile: "default", ConfigHash: "hash", Status: "success", Snapshot: now,
			Steps: []runner.StepResult{{ID: "lint", Status: "success"}, {ID: "test", Status: "success"}},
		}
		tc.change(r)
		var got []string
		for _, problem := range r.Verify("default", "hash", order, now) {
			got = append(got, problem.Code)
			if problem.Message == "" {
				t.Errorf("%s: %s has no message", tc.name, problem.Code)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "good.json", `{"version": 1, "tree": "abc"}`)
	write(t, dir, "broken.json", `{`)
	write(t, dir, "future.json", `{"version": 2}`)
	if r, err := Load(filepath.Join(dir, "good.json")); err != nil || r.Tree != "abc" {
		t.Errorf("got %+v, %v", r, err)
	}
	for _, name := range []string{"broken.json", "future.json", "missing.json"} {
		if _, err := Load(filepath.Join(dir, name)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
