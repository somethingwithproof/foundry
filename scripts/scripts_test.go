// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

//go:build unix

// Package scripts tests the release scripts against real Git repositories and
// archives. Only the gh command is replaced.
package scripts

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH puts a gh command first in PATH. It logs its arguments, then runs body.
func fakeGH(t *testing.T, body string) (logFile string) {
	t.Helper()
	dir := t.TempDir()
	logFile = filepath.Join(dir, "calls")
	script := "#!/usr/bin/env bash\nset -euo pipefail\necho \"$*\" >> '" + logFile + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_REPO", "example/ranclean")
	return logFile
}

func script(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func execute(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func must(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	out, err := execute(t, dir, name, args...)
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return out
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckReleaseTag(t *testing.T) {
	check := script(t, "check-release-tag.sh")
	repo := t.TempDir()
	commit := func(message string) string {
		must(t, repo, "git", "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
			"commit", "-q", "--allow-empty", "-m", message)
		return must(t, repo, "git", "rev-parse", "HEAD")
	}
	must(t, repo, "git", "init", "-q")
	onMain := commit("on main")
	must(t, repo, "git", "update-ref", "refs/remotes/origin/main", onMain)
	offMain := commit("not merged")

	for _, tc := range []struct {
		name, tag, commit, ref, object, want string
	}{
		{"signed", "v1.2.3", onMain, "tag abc", "true " + onMain + " v1.2.3", ""},
		{"signed prerelease", "v1.2.3-rc.1", onMain, "tag abc", "true " + onMain + " v1.2.3-rc.1", ""},
		{"not a version", "v1.2", onMain, "tag abc", "true " + onMain + " v1.2", "not a semantic version"},
		{"not on main", "v1.2.3", offMain, "tag abc", "true " + offMain + " v1.2.3", "not on main"},
		{"lightweight", "v1.2.3", onMain, "commit " + onMain, "", "not an annotated tag"},
		{"unsigned", "v1.2.3", onMain, "tag abc", "false " + onMain + " v1.2.3", "no verified signature"},
		{"signature for another commit", "v1.2.3", onMain, "tag abc", "true " + offMain + " v1.2.3", "no verified signature"},
		{"signature for another version", "v9.9.9", onMain, "tag abc", "true " + onMain + " v1.0.0", "no verified signature"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeGH(t, fmt.Sprintf(`case "$2" in
  repos/example/ranclean/git/ref/tags/%s) echo '%s' ;;
  repos/example/ranclean/git/tags/abc) echo '%s' ;;
  *) exit 1 ;;
esac`, tc.tag, tc.ref, tc.object))
			out, err := execute(t, repo, check, tc.tag, tc.commit)
			if (err != nil) != (tc.want != "") || !strings.Contains(out, tc.want) {
				t.Fatalf("got %v, %q, want %q", err, out, tc.want)
			}
		})
	}

	t.Run("GitHub is unavailable", func(t *testing.T) {
		fakeGH(t, "exit 1")
		if out, err := execute(t, repo, check, "v1.2.3", onMain); err == nil {
			t.Fatalf("accepted a tag it could not check: %s", out)
		}
	})
	if _, err := execute(t, repo, check, "v1.2.3"); err == nil {
		t.Error("ran without a commit")
	}
}

var platforms = []string{"linux-amd64", "linux-arm64", "darwin-arm64"}

// addPackage creates what CI uploads for one platform and attempt.
func addPackage(t *testing.T, root, platform, attempt string) {
	t.Helper()
	dir := filepath.Join(root, "packages", "ranclean-"+platform+"-"+attempt)
	write(t, filepath.Join(dir, "ranclean.tar.gz"), platform+" attempt "+attempt)
	write(t, filepath.Join(dir, "SHA256SUMS"), must(t, dir, "shasum", "-a", "256", "ranclean.tar.gz")+"\n")
}

func TestCollectReleaseUsesLatestAttempt(t *testing.T) {
	collect := script(t, "collect-release.sh")
	root := t.TempDir()
	for _, platform := range platforms {
		addPackage(t, root, platform, "2")
	}
	// Attempts compare as numbers: 10 is later than 9.
	addPackage(t, root, "linux-amd64", "9")
	addPackage(t, root, "linux-amd64", "10")
	must(t, root, collect, "packages", "dist", "v1.2.3")

	for _, platform := range platforms {
		attempt := "2"
		if platform == "linux-amd64" {
			attempt = "10"
		}
		data, err := os.ReadFile(filepath.Join(root, "dist", "ranclean-v1.2.3-"+platform+".tar.gz"))
		if want := platform + " attempt " + attempt; err != nil || string(data) != want {
			t.Errorf("got %q, %v, want %q", data, err, want)
		}
	}
	if out := must(t, filepath.Join(root, "dist"), "shasum", "-a", "256", "-c", "SHA256SUMS"); strings.Count(out, "OK") != 3 {
		t.Errorf("expected three checksums:\n%s", out)
	}
}

func TestCollectReleaseRejectsBadInput(t *testing.T) {
	collect := script(t, "collect-release.sh")

	t.Run("missing platform", func(t *testing.T) {
		root := t.TempDir()
		addPackage(t, root, "linux-amd64", "1")
		if out, err := execute(t, root, collect, "packages", "dist", "v1.2.3"); err == nil || !strings.Contains(out, "linux-arm64") {
			t.Fatalf("got %v, %q", err, out)
		}
	})

	t.Run("corrupt archive", func(t *testing.T) {
		root := t.TempDir()
		for _, platform := range platforms {
			addPackage(t, root, platform, "1")
		}
		write(t, filepath.Join(root, "packages", "ranclean-darwin-arm64-1", "ranclean.tar.gz"), "tampered")
		if out, err := execute(t, root, collect, "packages", "dist", "v1.2.3"); err == nil {
			t.Fatalf("collected a corrupt archive: %s", out)
		}
	})

	if out, err := execute(t, t.TempDir(), collect); err == nil || !strings.Contains(out, "usage") {
		t.Errorf("got %v, %q, want usage", err, out)
	}
}

func TestPublishRelease(t *testing.T) {
	publish := script(t, "publish-release.sh")
	for _, tc := range []struct {
		name, tag, drafts, want string
		calls                   []string
	}{
		{"new", "v1.2.3", "", "", []string{
			"release create v1.2.3 dist/ranclean.tar.gz --verify-tag --draft --generate-notes",
			"release edit v1.2.3 --draft=false",
		}},
		{"new prerelease", "v1.2.3-rc.1", "", "", []string{
			"release create v1.2.3-rc.1 dist/ranclean.tar.gz --verify-tag --draft --generate-notes --prerelease",
			"release edit v1.2.3-rc.1 --draft=false",
		}},
		{"resumed draft", "v1.2.3", "true", "", []string{
			"release upload v1.2.3 dist/ranclean.tar.gz --clobber",
			"release edit v1.2.3 --draft=false",
		}},
		{"already published", "v1.2.3", "false", "already published", nil},
		{"several drafts", "v1.2.3", `true\ntrue`, "Several releases", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "dist", "ranclean.tar.gz"), "archive")
			calls := fakeGH(t, `if [[ "$2" == list ]]; then printf '`+tc.drafts+`'; fi`)
			out, err := execute(t, root, publish, tc.tag, "dist")
			if (err != nil) != (tc.want != "") || !strings.Contains(out, tc.want) {
				t.Fatalf("got %v, %q, want %q", err, out, tc.want)
			}
			data, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			// The first call lists releases. The rest change them.
			got := strings.Split(strings.TrimSpace(string(data)), "\n")[1:]
			if strings.Join(got, "\n") != strings.Join(tc.calls, "\n") {
				t.Fatalf("gh calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.calls, "\n"))
			}
		})
	}

	t.Run("failed upload stays a draft", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, "dist", "ranclean.tar.gz"), "archive")
		calls := fakeGH(t, `if [[ "$2" == create ]]; then exit 1; fi`)
		if _, err := execute(t, root, publish, "v1.2.3", "dist"); err == nil {
			t.Fatal("reported a failed upload as published")
		}
		if data, err := os.ReadFile(calls); err != nil || strings.Contains(string(data), "release edit") {
			t.Fatalf("published an incomplete release: %s, %v", data, err)
		}
	})
}
