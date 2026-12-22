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
	"github.com/IMetZach/yakipulse/internal/hash"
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
	if !strings.Contains(stdout.String(), "yakipulse dat list") {
		t.Fatalf("help = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse hash inspect") {
		t.Fatalf("help = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse audit inspect") {
		t.Fatalf("help = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse match inspect") {
		t.Fatalf("help = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse sort") {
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
	if code := MainIO([]string{"playlist"}, &stdout, &stderr); code != ExitUsage {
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

func TestDATListAndInspect(t *testing.T) {
	dir := t.TempDir()
	datPath := filepath.Join(dir, "nes.dat")
	content := `<?xml version="1.0"?>
<datafile>
	<header>
		<name>Nintendo - Nintendo Entertainment System</name>
		<description>NES</description>
		<version>1</version>
		<author>No-Intro</author>
	</header>
	<game name="Test Game (USA)">
		<description>Test Game (USA)</description>
		<rom name="test.nes" size="16" crc="AABBCCDD" sha1="0123456789ABCDEFFEDCBA9876543210ABCDEF01"/>
	</game>
	<game name="Test Game (Japan)" cloneof="Test Game (USA)">
		<description>Test Game (Japan)</description>
		<rom name="test-jp.nes" size="16" crc="AABBCCDD" status="baddump"/>
	</game>
</datafile>
`
	if err := os.WriteFile(datPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"dat", "list", "--dir", dir}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("list exit %d stderr %s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "Nintendo - Nintendo Entertainment System") || !strings.Contains(out, "logiqx") {
		t.Fatalf("list = %q", out)
	}

	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"dat", "inspect", "--dir", dir, "Nintendo - Nintendo Entertainment System"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("inspect exit %d stderr %s", code, stderr.String())
	}
	out = stdout.String()
	for _, want := range []string{"Author:      No-Intro", "Games:       2", "Clones:      1", "Baddump:     1"} {
		if !strings.Contains(out, want) {
			t.Errorf("inspect missing %q\n%s", want, out)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"dat", "inspect", datPath}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("inspect path exit %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Format:      logiqx") {
		t.Fatalf("inspect path = %q", stdout.String())
	}
}

func TestDATListRequiresDir(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"dat", "list"}, &stdout, &stderr); code != ExitError {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "dat directory is not configured") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestDATRequiresSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"dat"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
}

func TestHashInspect(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "game.nes")
	data := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("PAYLOAD-BYTES")...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"hash", "inspect", path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"CRC32:", "MD5:", "SHA1:", "Header:  iNES", "Payload:"} {
		if !strings.Contains(out, want) {
			t.Errorf("inspect missing %q\n%s", want, out)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"hash", "inspect", dir}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("dir exit %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), path) {
		t.Fatalf("dir inspect = %q", stdout.String())
	}
}

func TestHashRequiresPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"hash", "inspect"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
}

func TestAuditInspect(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "game.nes")
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	data := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"audit", "inspect", path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{"System:  nes", "Format:  iNES", "Status:  clean", "1 dumps"} {
		if !strings.Contains(out, want) {
			t.Errorf("inspect missing %q\n%s", want, out)
		}
	}

	dirty := append([]byte(nil), data...)
	copy(dirty[7:], []byte("DiskDude!"))
	if err := os.WriteFile(path, dirty, 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"audit", "inspect", path}, &stdout, &stderr); code != ExitError {
		t.Fatalf("dirty exit %d stdout %s", code, stdout.String())
	}
	if !strings.Contains(stdout.String(), "DiskDude") || !strings.Contains(stdout.String(), "Status:  flagged") {
		t.Fatalf("dirty inspect = %q", stdout.String())
	}
}

func TestAuditRequiresPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"audit", "inspect"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
}

func TestMatchInspect(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	datDir := filepath.Join(root, "dats")
	romDir := filepath.Join(root, "roms")
	if err := os.MkdirAll(datDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(romDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("CLI-MATCH-PAYLOAD")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	romPath := filepath.Join(romDir, "game.nes")
	if err := os.WriteFile(romPath, headered, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(headered, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="CLI Game (USA)">
		<description>CLI Game (USA)</description>
		<rom name="game.nes" size="` + fmtIntCLI(item.Payload.Size) + `" crc="` + item.Payload.CRC32 + `" sha1="` + item.Payload.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(datDir, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"match", "inspect", "--dir", datDir, romPath}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{"Status:  matched", "CLI Game (USA)", "payload", "Header:  iNES", "file unchanged"} {
		if !strings.Contains(out, want) {
			t.Errorf("match inspect missing %q\n%s", want, out)
		}
	}
	got, err := os.ReadFile(romPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, headered) {
		t.Fatal("match inspect rewrote the dump")
	}
}

func TestMatchRequiresPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"match", "inspect"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
}

func TestSortDryRunAndCopy(t *testing.T) {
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
	payload := []byte("CLI-SORT-PAYLOAD")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	romPath := filepath.Join(romDir, "game.nes")
	if err := os.WriteFile(romPath, headered, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(payload, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="CLI Sort (USA)">
		<description>CLI Sort (USA)</description>
		<rom name="game.nes" size="` + fmtIntCLI(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(datDir, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"sort", "--dry-run", "--dir", datDir, "--out", outDir, romDir}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("dry-run exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "dry-run: no files written") {
		t.Fatalf("dry-run stdout = %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "nes", "game.nes")); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote destination")
	}

	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"sort", "--dir", datDir, "--out", outDir, romDir}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("sort exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	got, err := os.ReadFile(filepath.Join(outDir, "nes", "game.nes"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, headered) {
		t.Fatal("sort stripped or rewrote the header")
	}
	src, err := os.ReadFile(romPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, headered) {
		t.Fatal("copy sort modified the source dump")
	}
}

func TestSortRequiresPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"sort"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
}

func fmtIntCLI(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
