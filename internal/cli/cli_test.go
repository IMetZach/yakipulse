// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMetZach/LibNuri/notify"
	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/disc"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/playlist"
)

func TestVersionAndHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"--version"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	assertVersionReport(t, stdout.String())

	stdout.Reset()
	if code := MainIO([]string{"version"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	assertVersionReport(t, stdout.String())

	stdout.Reset()
	if code := MainIO([]string{"-V"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	assertVersionReport(t, stdout.String())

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
	if !strings.Contains(stdout.String(), "yakipulse replay [--dry-run]") {
		t.Fatalf("help = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse tui") {
		t.Fatalf("help = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "yakipulse completion") {
		t.Fatalf("help = %q", stdout.String())
	}
}

func assertVersionReport(t *testing.T, out string) {
	t.Helper()
	for _, want := range []string{
		"YakiPulse",
		"0.1.0-dev",
		"commit ",
		"built ",
		"https://github.com/IMetZach/yakipulse",
		"NuriNet",
		"MIT",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("version report missing %q\n%s", want, out)
		}
	}
}

func TestCompletionPrintsShellScripts(t *testing.T) {
	var stdout, stderr bytes.Buffer
	for _, shell := range []string{"bash", "zsh", "fish"} {
		stdout.Reset()
		stderr.Reset()
		if code := MainIO([]string{"completion", shell}, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s exit %d stderr %s", shell, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "yakipulse") {
			t.Fatalf("%s completion = %q", shell, stdout.String())
		}
	}
	stdout.Reset()
	if code := MainIO([]string{"completion", "powershell"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("unknown shell exit %d", code)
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

func TestMatchInspectCSO(t *testing.T) {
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
	iso := []byte("CLI-CSO-ISO-PAYLOAD-BYTES")
	csoPath := filepath.Join(romDir, "game.cso")
	if err := disc.WriteCSO(csoPath, iso); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(iso, "game.iso")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Sony - PlayStation Portable</name></header>
	<game name="CLI Disc (USA)">
		<description>CLI Disc (USA)</description>
		<rom name="game.iso" size="` + fmtIntCLI(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(datDir, "psp.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(csoPath)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"match", "inspect", "--dir", datDir, csoPath}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "Status:  matched") || !strings.Contains(out, "CLI Disc (USA)") {
		t.Fatalf("match inspect CSO output:\n%s", out)
	}
	after, err := os.ReadFile(csoPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("match inspect rewrote the CSO")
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

func TestReplayHeadlessDryRunAndRun(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	t.Setenv(notify.EnvSocket, "")

	datDir := filepath.Join(root, "dats")
	romDir := filepath.Join(root, "roms")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(datDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(romDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("CLI-REPLAY-PAYLOAD")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	romPath := filepath.Join(romDir, "game.nes")
	if err := os.WriteFile(romPath, headered, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(payload, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="CLI Replay (USA)">
		<description>CLI Replay (USA)</description>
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
	cfg.FolderStandard = "batocera"
	if err := config.SaveReplay(config.Replay{Name: "weekly-nes", File: cfg}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay", "--dry-run", "weekly-nes"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("dry-run exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "dry-run: no files written") {
		t.Fatalf("dry-run stdout = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "playlist-plan") {
		t.Fatalf("dry-run missing playlist plan: %q", stdout.String())
	}
	dest := filepath.Join(outDir, "nes", "game.nes")
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote destination")
	}
	playlistPath := filepath.Join(outDir, "playlists", "Nintendo - Nintendo Entertainment System.lpl")
	if _, err := os.Stat(playlistPath); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote playlist")
	}

	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"replay", "weekly-nes"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("replay exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, headered) {
		t.Fatal("replay stripped or rewrote the header")
	}
	src, err := os.ReadFile(romPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, headered) {
		t.Fatal("replay modified the source dump")
	}
	raw, err := os.ReadFile(playlistPath)
	if err != nil {
		t.Fatal(err)
	}
	var decoded playlist.File
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Items) != 1 {
		t.Fatalf("playlist items = %+v", decoded.Items)
	}
	entry := decoded.Items[0]
	if entry.Label != "CLI Replay (USA)" {
		t.Fatalf("label = %q", entry.Label)
	}
	if entry.DBName != "Nintendo - Nintendo Entertainment System.lpl" {
		t.Fatalf("db_name = %q", entry.DBName)
	}
	if entry.CRC32 != playlist.FormatCRC(item.Digest.CRC32) {
		t.Fatalf("crc32 = %q", entry.CRC32)
	}
	if entry.Path != playlist.CleanPath(dest) {
		t.Fatalf("path = %q", entry.Path)
	}
}

func TestReplayMissingAndNoSource(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	t.Setenv(notify.EnvSocket, "")

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay", "missing"}, &stdout, &stderr); code != ExitError {
		t.Fatalf("missing exit %d", code)
	}

	if err := config.SaveReplay(config.Replay{Name: "no-source", File: config.Default()}); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := MainIO([]string{"replay", "no-source"}, &stdout, &stderr); code != ExitError {
		t.Fatalf("no-source exit %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "source is not configured") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestSortDryRunPlansMultiDiscM3U(t *testing.T) {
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
	one := []byte("CLI-DISC-ONE")
	two := []byte("CLI-DISC-TWO")
	if err := os.WriteFile(filepath.Join(romDir, "CLI (USA) (Disc 1).iso"), one, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(romDir, "CLI (USA) (Disc 2).iso"), two, 0o644); err != nil {
		t.Fatal(err)
	}
	item1 := hash.HashBytes(one, "CLI (USA) (Disc 1).iso")
	item2 := hash.HashBytes(two, "CLI (USA) (Disc 2).iso")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Sony - PlayStation</name></header>
	<game name="CLI (USA) (Disc 1)"><description>CLI (USA) (Disc 1)</description>
		<rom name="CLI (USA) (Disc 1).iso" size="` + fmtIntCLI(item1.Digest.Size) + `" crc="` + item1.Digest.CRC32 + `" sha1="` + item1.Digest.SHA1 + `"/>
	</game>
	<game name="CLI (USA) (Disc 2)"><description>CLI (USA) (Disc 2)</description>
		<rom name="CLI (USA) (Disc 2).iso" size="` + fmtIntCLI(item2.Digest.Size) + `" crc="` + item2.Digest.CRC32 + `" sha1="` + item2.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(datDir, "psx.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"sort", "--dry-run", "--dir", datDir, "--out", outDir, romDir}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("dry-run exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "m3u-plan") || !strings.Contains(stdout.String(), "Disc 1") {
		t.Fatalf("dry-run missing m3u plan: %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "psx")); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote sorted discs")
	}

	cfg := config.Default()
	cfg.Source = romDir
	cfg.DATDir = datDir
	cfg.OutputDir = outDir
	cfg.FolderStandard = "batocera"
	if err := config.SaveReplay(config.Replay{Name: "disc-set", File: cfg}); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := MainIO([]string{"replay", "--dry-run", "disc-set"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("replay dry-run exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "m3u-plan") {
		t.Fatalf("replay dry-run missing m3u plan: %q", stdout.String())
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatal("replay dry-run wrote output")
	}
}

func TestReplayNotifyDegradesWithoutSocket(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	t.Setenv(notify.EnvSocket, filepath.Join(root, "missing.sock"))

	var stdout, stderr bytes.Buffer
	if code := MainIO([]string{"replay", "missing"}, &stdout, &stderr); code != ExitError {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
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
