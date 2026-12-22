// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

//go:build unix

package notice

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IMetZach/LibNuri/notify"
)

func TestCompleteWritesMockSocket(t *testing.T) {
	path, got := serveOnce(t)
	t.Setenv(notify.EnvSocket, path)
	Complete("Replay weekly-nes finished: 1 matched")
	payload := waitPayload(t, got)
	if len(payload) == 0 || payload[len(payload)-1] != '\n' {
		t.Fatalf("payload %q", payload)
	}
	var msg struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal(payload[:len(payload)-1], &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Title != "YakiPulse" || msg.Body != "Replay weekly-nes finished: 1 matched" {
		t.Fatalf("message = %+v", msg)
	}
}

func TestFailWritesMockSocket(t *testing.T) {
	path, got := serveOnce(t)
	t.Setenv(notify.EnvSocket, path)
	Fail("Replay weekly-nes failed: dat directory is not configured")
	payload := waitPayload(t, got)
	var msg struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal(payload[:len(payload)-1], &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Title != "YakiPulse" || msg.Body == "" {
		t.Fatalf("message = %+v", msg)
	}
}

func serveOnce(t *testing.T) (string, <-chan []byte) {
	t.Helper()
	path := shortSocketPath(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close(); _ = os.Remove(path) })
	got := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			got <- nil
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		payload, _ := io.ReadAll(conn)
		got <- payload
	}()
	return path, got
}

// shortSocketPath keeps the Unix socket under macOS's ~104-byte sun_path
// limit. t.TempDir includes the test name, which can exceed that limit.
func shortSocketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "yp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "n")
}

func waitPayload(t *testing.T, got <-chan []byte) []byte {
	t.Helper()
	select {
	case payload := <-got:
		return payload
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for notify payload")
		return nil
	}
}
