// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package notice sends YakiPulse completion and error messages through
// LibNuri/notify. A missing or unavailable MOCHIMUX_NOTIFY_SOCKET is a
// no-op: Send never fails a sort or Replay run.
package notice

import (
	"context"
	"strings"

	"github.com/IMetZach/LibNuri/notify"
)

const title = "YakiPulse"

// Complete reports a finished sort or Replay.
func Complete(body string) {
	send(body)
}

// Fail reports a sort or Replay error.
func Fail(body string) {
	send(body)
}

func send(body string) {
	body = strings.TrimSpace(body)
	if body == "" {
		return
	}
	_ = notify.Send(context.Background(), notify.Message{Title: title, Body: body})
}
