// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package version reports the YakiPulse release string from the VERSION file.
package version

import (
	"os"
	"path/filepath"
	"strings"
)

// stamped is set by -ldflags "-X github.com/IMetZach/yakipulse/internal/version.stamped=...".
var stamped string

// String returns the version. A linker stamp wins. Otherwise VERSION is read
// from the working directory, the executable directory, and their parents.
func String() string {
	if v := strings.TrimSpace(stamped); v != "" {
		return v
	}
	for _, path := range candidates() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if v := strings.TrimSpace(string(data)); v != "" {
			return v
		}
	}
	return "unknown"
}

func candidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		out = append(out, path)
	}
	if wd, err := os.Getwd(); err == nil {
		addWalk(wd, add)
	}
	if exe, err := os.Executable(); err == nil {
		addWalk(filepath.Dir(exe), add)
	}
	return out
}

func addWalk(start string, add func(string)) {
	dir := start
	for i := 0; i < 6; i++ {
		add(filepath.Join(dir, "VERSION"))
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}
