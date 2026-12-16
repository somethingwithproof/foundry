// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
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
