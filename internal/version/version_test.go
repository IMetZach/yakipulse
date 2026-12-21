// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package version

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStringReadsRepoVERSION(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	want, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	got := String()
	if got != strings.TrimSpace(string(want)) {
		t.Fatalf("String() = %q, want %q", got, strings.TrimSpace(string(want)))
	}
	if got != "0.1.0-dev" {
		t.Fatalf("VERSION = %q, want 0.1.0-dev", got)
	}
}
