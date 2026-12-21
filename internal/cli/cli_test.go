// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMetZach/yakipulse/internal/config"
)

func TestVersionAndHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"--version"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse 0.1.0-dev") {
		t.Fatalf("stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := MainIO([]string{"version"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stdout.String(), "0.1.0-dev") {
		t.Fatalf("stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := MainIO([]string{"--help"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stdout.String(), "yakipulse standards") {
		t.Fatalf("help = %q", stdout.String())
	}
}

func TestStandardsListsPresets(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"standards"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"batocera", "es-de", "onion", "megadrive", "genesis", "FC", "wswan", "tg16", "ARCADE"} {
		if !strings.Contains(out, want) {
			t.Errorf("standards output missing %q\n%s", want, out)
		}
	}
}

func TestReplayList(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay", "list"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty list, got %q", stdout.String())
	}

	if err := config.SaveReplay(config.Replay{Name: "weekly-nes", File: config.Default()}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "yakipulse", "replays", "notes.txt"), []byte("skip"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	if code := MainIO([]string{"replay", "list"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "weekly-nes" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"sort"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestReplayRequiresSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
}
