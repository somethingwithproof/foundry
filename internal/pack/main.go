// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

// Command pack writes the native Anvil distribution to standard output.
package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
)

func main() {
	if err := pack(os.Stdout, os.DirFS(".")); err != nil {
		slog.Error("package anvil", "error", err)
		os.Exit(1)
	}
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
		{"examples/.foundry.yaml", "examples/.foundry.yaml", 0o644},
		{"bin/anvil", "anvil", 0o755},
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
	if err := tw.Close(); err != nil {
		return fmt.Errorf("finish tar: %w", err)
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("finish gzip: %w", err)
	}
	return nil
}
