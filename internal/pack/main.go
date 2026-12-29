// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

// Command pack writes the native Ranclean distribution to standard output.
package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
)

func main() {
	os.Exit(run(os.Stdout, os.DirFS(".")))
}

func run(out io.Writer, src fs.FS) int {
	if err := pack(out, src); err != nil {
		slog.Error("package ranclean", "error", err)
		return 1
	}
	return 0
}

func pack(out io.Writer, src fs.FS) error {
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	// Store only the public names, permissions and contents. Checkout owners,
	// modification times and the builder's umask must not change the checksum.
	for _, file := range []struct {
		path, name string
		mode       int64
	}{
		{"LICENSE", "LICENSE", 0o644},
		{"examples/.ranclean.yaml", "examples/.ranclean.yaml", 0o644},
		{"bin/ranclean", "ranclean", 0o755},
	} {
		data, err := fs.ReadFile(src, file.path)
		if err != nil {
			return fmt.Errorf("read %s: %w", file.path, err)
		}
		header := &tar.Header{Name: file.name, Mode: file.mode, Size: int64(len(data)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(header); err != nil {
			return fmt.Errorf("write %s header: %w", file.name, err)
		}
		if _, err := tw.Write(data); err != nil {
			return fmt.Errorf("write %s: %w", file.name, err)
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		return fmt.Errorf("finish archive: %w", err)
	}
	return nil
}
