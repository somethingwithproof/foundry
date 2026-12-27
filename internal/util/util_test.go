// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteJSON(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "nested", "out", "file.json")
	for _, value := range []string{"first", "second"} {
		if err := WriteJSON(path, map[string]string{"key": value}); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := "{\n  \"key\": \"" + value + "\"\n}\n"; string(got) != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected only the finished file, got %v, %v", entries, err)
	}
}

// Artifacts keep the mode a plain create would give them. A private temporary
// file would make them unreadable to other users of a shared CI workspace.
func TestWriteJSONUsesDefaultMode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "file.json")
	if err := WriteJSON(path, 1); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(plain)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode() != want.Mode() {
		t.Fatalf("mode %v, want %v", got.Mode(), want.Mode())
	}
}

func TestWriteJSONErrors(t *testing.T) {
	t.Parallel()

	t.Run("a failed encode keeps the previous file", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "file.json")
		if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := WriteJSON(path, make(chan int)); err == nil {
			t.Fatal("encoded a channel")
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "previous" {
			t.Fatalf("previous file changed: %q, %v", got, err)
		}
	})

	t.Run("parent is a file", func(t *testing.T) {
		t.Parallel()
		parent := filepath.Join(t.TempDir(), "parent")
		if err := os.WriteFile(parent, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := WriteJSON(filepath.Join(parent, "file.json"), 1); err == nil {
			t.Fatal("created a directory over a file")
		}
	})

	t.Run("temporary file cannot be created", func(t *testing.T) {
		t.Parallel()
		// The longest valid file name leaves no room for the temporary suffix.
		name := make([]byte, 255)
		for i := range name {
			name[i] = 'a'
		}
		if err := WriteJSON(filepath.Join(t.TempDir(), string(name)), 1); err == nil {
			t.Fatal("wrote a file with an overlong temporary name")
		}
	})

	t.Run("target is a directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "file.json")
		if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := WriteJSON(path, 1); err == nil {
			t.Fatal("replaced a directory")
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Fatalf("temporary file left behind: %v, %v", entries, err)
		}
	})
}
