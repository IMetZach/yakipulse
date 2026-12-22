// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package storage

import (
	"strings"
	"testing"
)

func TestLockExclusive(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Fatalf("second lock err = %v", err)
	}
	unlock()
	unlock2, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock2()
}
