// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package storage holds the state-directory lock for one YakiPulse process.
package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const lockName = "yakipulse.lock"

// Lock creates an exclusive lock file in stateDir. A second process exits
// with an error that names the directory.
func Lock(stateDir string) (func(), error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(stateDir, lockName)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return nil, fmt.Errorf("another yakipulse process is using %s", stateDir)
		}
		return nil, err
	}
	if _, err := fmt.Fprintf(f, "%d\n", os.Getpid()); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return func() {
		_ = os.Remove(path)
	}, nil
}

// Held reports whether a lock file is present.
func Held(stateDir string) bool {
	_, err := os.Stat(filepath.Join(stateDir, lockName))
	return err == nil
}

// ReadPID returns the pid stored in the lock file, or 0.
func ReadPID(stateDir string) int {
	data, err := os.ReadFile(filepath.Join(stateDir, lockName))
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}
