// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package notice

import (
	"testing"

	"github.com/IMetZach/LibNuri/notify"
)

func TestCompleteWithoutSocket(t *testing.T) {
	t.Setenv(notify.EnvSocket, "")
	Complete("Replay weekly-nes finished")
	Fail("Replay weekly-nes failed")
}

func TestCompleteMissingSocket(t *testing.T) {
	t.Setenv(notify.EnvSocket, t.TempDir()+"/missing.sock")
	Complete("sort finished")
	Fail("sort failed")
}
