// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

func TestPackageInputs(t *testing.T) {
	src := fstest.MapFS{
		"LICENSE":                {Data: []byte("license")},
		"examples/.foundry.yaml": {Data: []byte("example")},
		"bin/anvil":              {Data: []byte("binary")},
	}
	build := func() []byte {
		t.Helper()
		var archive bytes.Buffer
		if err := pack(&archive, src); err != nil {
			t.Fatal(err)
		}
		return archive.Bytes()
	}

	first := build()
	for _, file := range src {
		file.Mode = 0o600
		file.ModTime = time.Unix(1700000000, 0)
	}
	if !bytes.Equal(first, build()) {
		t.Fatal("checkout metadata changed the package")
	}
	for path, file := range src {
		file.Data = append(file.Data, '!')
		if bytes.Equal(first, build()) {
			t.Fatalf("change to %s missing from package", path)
		}
		file.Data = file.Data[:len(file.Data)-1]
	}
	delete(src, "LICENSE")
	if err := pack(io.Discard, src); err == nil {
		t.Fatal("packaged without a license")
	}
}

// limitedWriter fails once more than n bytes arrive, like a full disk.
type limitedWriter struct{ n int }

func (w *limitedWriter) Write(p []byte) (int, error) {
	if len(p) > w.n {
		return 0, errors.New("no space left")
	}
	w.n -= len(p)
	return len(p), nil
}

func TestPackWriteErrors(t *testing.T) {
	// Random data does not compress, so gzip has to flush while writing the binary.
	large := make([]byte, 1<<20)
	random := rand.NewChaCha8([32]byte{})
	_, _ = random.Read(large)
	src := fstest.MapFS{
		"LICENSE":                {Data: []byte("license")},
		"examples/.foundry.yaml": {Data: []byte("example")},
		"bin/anvil":              {Data: []byte("binary")},
	}
	for _, tc := range []struct {
		name  string
		data  []byte
		limit int
	}{
		{"header", []byte("binary"), 0},
		{"content", large, 100},
		{"trailer", []byte("binary"), 10},
	} {
		src["bin/anvil"].Data = tc.data
		if err := pack(&limitedWriter{tc.limit}, src); err == nil {
			t.Errorf("%s: reported a truncated archive as complete", tc.name)
		}
	}
	if code := run(&limitedWriter{}, src); code != 1 {
		t.Errorf("exit status %d after a failed write, want 1", code)
	}
}

func TestMainWritesArchive(t *testing.T) {
	t.Chdir(t.TempDir())
	want := map[string]string{"LICENSE": "license", "examples/.foundry.yaml": "example", "anvil": "binary"}
	for name, data := range want {
		if name == "anvil" {
			name = "bin/anvil"
		}
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := os.Create("out.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()

	stdout := os.Stdout
	os.Stdout = out
	func() {
		defer func() {
			os.Stdout = stdout
			// The testing package turns os.Exit(0) into a panic.
			if recover() == nil {
				t.Error("main did not exit with status 0")
			}
		}()
		main()
	}()

	if _, err = out.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(out)
	if err != nil {
		t.Fatal(err)
	}
	archive := tar.NewReader(gz)
	for range want {
		header, err := archive.Next()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(archive)
		if err != nil || string(data) != want[header.Name] {
			t.Errorf("%s contains %q, %v", header.Name, data, err)
		}
		if executable := header.Mode&0o111 != 0; executable != (header.Name == "anvil") {
			t.Errorf("%s has mode %o", header.Name, header.Mode)
		}
	}
	if _, err := archive.Next(); err != io.EOF {
		t.Errorf("unexpected extra entry: %v", err)
	}
}
