// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

//go:build unix

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IMetZach/LibNuri/notify"
	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestReplayNotifyMockSocket(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)

	datDir := filepath.Join(root, "dats")
	romDir := filepath.Join(root, "roms")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(datDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(romDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("NOTIFY-PAYLOAD")
	romPath := filepath.Join(romDir, "game.nes")
	if err := os.WriteFile(romPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(payload, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="Notify Game (USA)">
		<description>Notify Game (USA)</description>
		<rom name="game.nes" size="` + fmtIntCLI(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(datDir, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Source = romDir
	cfg.DATDir = datDir
	cfg.OutputDir = outDir
	if err := config.SaveReplay(config.Replay{Name: "notify-nes", File: cfg}); err != nil {
		t.Fatal(err)
	}

	sock, got := serveNotifyOnce(t)
	t.Setenv(notify.EnvSocket, sock)

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay", "--dry-run", "notify-nes"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	body := waitNotify(t, got)
	if !strings.Contains(body, "Replay notify-nes") || !strings.Contains(body, "dry-run") {
		t.Fatalf("notify body = %q", body)
	}
}

func TestReplayErrorNotifyMockSocket(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)

	sock, got := serveNotifyOnce(t)
	t.Setenv(notify.EnvSocket, sock)

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay", "missing"}, &stdout, &stderr); code != ExitError {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	body := waitNotify(t, got)
	if !strings.Contains(body, "failed") {
		t.Fatalf("notify body = %q", body)
	}
}

func serveNotifyOnce(t *testing.T) (string, <-chan []byte) {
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

func waitNotify(t *testing.T, got <-chan []byte) string {
	t.Helper()
	select {
	case payload := <-got:
		if len(payload) == 0 {
			t.Fatal("empty notify payload")
		}
		var msg struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		trim := bytes.TrimSpace(payload)
		if err := json.Unmarshal(trim, &msg); err != nil {
			t.Fatalf("payload %q: %v", payload, err)
		}
		if msg.Title != "YakiPulse" {
			t.Fatalf("title = %q", msg.Title)
		}
		return msg.Body
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for notify payload")
		return ""
	}
}
