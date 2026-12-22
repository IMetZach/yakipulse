// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpMentionsTUIAndHeadless(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"--help"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	out := stdout.String()
	for _, want := range []string{"yakipulse tui", "yakipulse --headless", "yakipulse audit plan", "yakipulse audit repair"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q\n%s", want, out)
		}
	}
}

func TestHeadlessDisabledKeepsStdoutEmpty(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_STATE_HOME", root)
	t.Setenv("HOME", root)
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"--headless"}, &stdout, &stderr); code != ExitError {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "MCP is disabled") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestAuditRepairRequiresApplyAndKeepsOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dirty.nes")
	original := dirtyNESCLI()
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"audit", "plan", path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plan exit %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "nes_clean_padding") {
		t.Fatalf("plan = %s", stdout.String())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("audit plan modified the original")
	}

	stdout.Reset()
	if code := MainIO([]string{"audit", "repair", path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("repair plan exit %d stderr %s", code, stderr.String())
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("repair without --apply modified the original")
	}

	stdout.Reset()
	if code := MainIO([]string{"audit", "repair", "--apply", path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("apply exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("audit repair --apply clobbered the original")
	}
	repaired := filepath.Join(dir, "dirty.repaired.nes")
	if _, err := os.Stat(repaired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal(err)
	}
}

func dirtyNESCLI() []byte {
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(clean[7:], []byte("DiskDude!"))
	return clean
}
