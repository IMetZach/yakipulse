// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestCopyMatchedROM(t *testing.T) {
	env := newEnv(t, "batocera")
	payload := []byte("COPY-PAYLOAD")
	rom := env.writeROM("game.nes", payload)
	env.writeDAT("game.nes", payload)

	plan, err := Run(env.opts(false, "copy"))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Matched != 1 {
		t.Fatalf("matched = %d errors=%v", plan.Matched, plan.Errors)
	}
	dest := filepath.Join(env.out, "nes", "game.nes")
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("dest bytes = %q", got)
	}
	if _, err := os.Stat(rom); err != nil {
		t.Fatal("copy should leave the source in place")
	}
}

func TestMoveMatchedROM(t *testing.T) {
	env := newEnv(t, "batocera")
	payload := []byte("MOVE-PAYLOAD")
	rom := env.writeROM("game.nes", payload)
	env.writeDAT("game.nes", payload)

	if _, err := Run(env.opts(false, "move")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rom); !os.IsNotExist(err) {
		t.Fatal("move should remove the source")
	}
	got, err := os.ReadFile(filepath.Join(env.out, "nes", "game.nes"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("dest bytes = %q", got)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	env := newEnv(t, "batocera")
	payload := []byte("DRY-PAYLOAD")
	rom := env.writeROM("game.nes", payload)
	env.writeDAT("game.nes", payload)

	plan, err := Run(env.opts(true, "move"))
	if err != nil {
		t.Fatal(err)
	}
	if !plan.DryRun {
		t.Fatal("expected dry-run plan")
	}
	if len(plan.Steps) == 0 {
		t.Fatal("expected planned steps")
	}
	if _, err := os.Stat(rom); err != nil {
		t.Fatal("dry-run moved the source")
	}
	if _, err := os.Stat(filepath.Join(env.out, "nes", "game.nes")); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote the destination")
	}
	if _, err := os.Stat(env.out); !os.IsNotExist(err) {
		t.Fatal("dry-run created the output directory")
	}
}

func TestSourcePriorityPrefersArchive(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.SourcePriority = "archived"
	env.cfg.DuplicatePolicy = "leave"
	payload := []byte("PRIORITY-PAYLOAD")
	loose := env.writeROM("loose.nes", payload)
	zipPath := filepath.Join(env.roms, "game.zip")
	writeTestZip(t, zipPath, map[string][]byte{"game.nes": payload})
	env.writeDAT("game.nes", payload)

	plan, err := Run(env.opts(false, "copy"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.out, "nes", "game.zip")); err != nil {
		t.Fatalf("expected archived winner, steps=%s err=%v", summarize(plan), err)
	}
	if _, err := os.Stat(loose); err != nil {
		t.Fatal("duplicate extracted dump should stay when policy is leave")
	}
}

func TestSourcePriorityPrefersExtracted(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.SourcePriority = "extracted"
	env.cfg.DuplicatePolicy = "move"
	payload := []byte("EXTRACT-PRIORITY")
	env.writeROM("game.nes", payload)
	zipPath := filepath.Join(env.roms, "game.zip")
	writeTestZip(t, zipPath, map[string][]byte{"game.nes": payload})
	env.writeDAT("game.nes", payload)

	if _, err := Run(env.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(env.out, "nes", "game.nes"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("extracted winner bytes = %q", got)
	}
	if _, err := os.Stat(filepath.Join(env.out, "duplicates", "nes", "game.nes")); err != nil {
		t.Fatal("archived duplicate should move to duplicates/")
	}
}

func TestUniformZipAnd7z(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.UniformArchive = "zip"
	payload := []byte("UNIFORM-ZIP")
	env.writeROM("game.nes", payload)
	env.writeDAT("game.nes", payload)

	if _, err := Run(env.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(env.out, "nes", "game.zip")
	members := readZip(t, zipPath)
	if !bytes.Equal(members["game.nes"], payload) {
		t.Fatalf("zip member = %v", members)
	}

	env7 := newEnv(t, "batocera")
	env7.cfg.UniformArchive = "7z"
	payload7 := []byte("UNIFORM-7Z")
	env7.writeROM("game.nes", payload7)
	env7.writeDAT("game.nes", payload7)
	if _, err := Run(env7.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	seven := filepath.Join(env7.out, "nes", "game.7z")
	items, err := hash.HashArchive(seven)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Member != "game.nes" {
		t.Fatalf("7z items = %+v", items)
	}
	data, err := readMember(seven, "game.nes")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, payload7) {
		t.Fatalf("7z member = %q", data)
	}
}

func TestArchiveOverrideKeepsArcadeZip(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.UniformArchive = "7z"
	env.cfg.Archives = map[string]string{"mame": "zip"}
	payload := []byte("MAME-ROM")
	zipPath := filepath.Join(env.roms, "puckman.zip")
	writeTestZip(t, zipPath, map[string][]byte{"namcopac.6e": payload})
	item := hash.HashBytes(payload, "namcopac.6e")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>MAME</name></header>
	<machine name="puckman">
		<description>Puck Man</description>
		<rom name="namcopac.6e" size="` + itoa(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</machine>
</datafile>`
	if err := os.WriteFile(filepath.Join(env.dats, "mame.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Run(env.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.out, "mame", "puckman.zip")); err != nil {
		t.Fatal("mame override should keep zip")
	}
	if _, err := os.Stat(filepath.Join(env.out, "mame", "puckman.7z")); err == nil {
		t.Fatal("mame override should not write 7z")
	}
}

func TestDuplicateDeleteAndNumbering(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.SourcePriority = "extracted"
	env.cfg.DuplicatePolicy = "delete"
	payload := []byte("DUP-DELETE")
	keep := env.writeROM("aaa.nes", payload)
	dup := env.writeROM("zzz.nes", payload)
	env.writeDAT("game.nes", payload)
	if _, err := Run(env.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dup); !os.IsNotExist(err) {
		t.Fatal("duplicate should be deleted")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("winner should remain on copy")
	}

	env2 := newEnv(t, "batocera")
	env2.cfg.SourcePriority = "extracted"
	env2.cfg.DuplicatePolicy = "move"
	env2.cfg.MultiDuplicatePolicy = "numbered"
	payload2 := []byte("DUP-NUMBER")
	env2.writeROM("a.nes", payload2)
	env2.writeROM("b.nes", payload2)
	env2.writeROM("c.nes", payload2)
	env2.writeDAT("game.nes", payload2)
	if _, err := Run(env2.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env2.out, "duplicates", "nes", "game.nes")); err != nil {
		t.Fatal("first duplicate missing")
	}
	if _, err := os.Stat(filepath.Join(env2.out, "duplicates", "nes", "game (1).nes")); err != nil {
		t.Fatal("numbered duplicate missing")
	}
}

func TestUnmatchedLeaveAndMove(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.UnmatchedPolicy = "leave"
	unknown := env.writeROM("mystery.nes", []byte("NO-MATCH"))
	env.writeDAT("game.nes", []byte("OTHER"))
	if _, err := Run(env.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(unknown); err != nil {
		t.Fatal("unmatched leave should keep source")
	}
	if _, err := os.Stat(filepath.Join(env.out, "nes", "unknown", "mystery.nes")); err == nil {
		t.Fatal("unmatched leave wrote unknown/")
	}

	env2 := newEnv(t, "batocera")
	env2.cfg.UnmatchedPolicy = "move"
	src := env2.writeROM("mystery.nes", []byte("NO-MATCH-2"))
	env2.writeDAT("game.nes", []byte("OTHER2"))
	if _, err := Run(env2.opts(false, "move")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("unmatched move should remove source")
	}
	got, err := os.ReadFile(filepath.Join(env2.out, "nes", "unknown", "mystery.nes"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "NO-MATCH-2" {
		t.Fatalf("unknown dest = %q", got)
	}

	env3 := newEnv(t, "batocera")
	env3.cfg.UnmatchedPolicy = "move"
	blob := filepath.Join(env3.roms, "blob.bin")
	if err := os.WriteFile(blob, []byte("UNKNOWN-SYSTEM"), 0o644); err != nil {
		t.Fatal(err)
	}
	env3.writeDAT("game.nes", []byte("OTHER3"))
	if _, err := Run(env3.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env3.out, "unknown", "blob.bin")); err != nil {
		t.Fatal("unknown system should fall back to output/unknown")
	}
}

func TestFolderStandardAndOverride(t *testing.T) {
	env := newEnv(t, "es-de")
	payload := []byte("GENESIS-PAYLOAD")
	path := filepath.Join(env.roms, "sonic.md")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(payload, "sonic.md")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Sega - Mega Drive - Genesis</name></header>
	<game name="Sonic">
		<description>Sonic</description>
		<rom name="sonic.md" size="` + itoa(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(env.dats, "md.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(env.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.out, "genesis", "sonic.md")); err != nil {
		t.Fatal("es-de should place Mega Drive dumps in genesis/")
	}

	onion := newEnv(t, "onion")
	onion.cfg.Folders = map[string]string{"nes": "nintendo"}
	payloadNES := []byte("ONION-NES")
	onion.writeROM("game.nes", payloadNES)
	onion.writeDAT("game.nes", payloadNES)
	if _, err := Run(onion.opts(false, "copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(onion.out, "nintendo", "game.nes")); err != nil {
		t.Fatal("folder override should win over Onion FC")
	}
}

func TestHeaderedDumpCopiedIntact(t *testing.T) {
	env := newEnv(t, "batocera")
	payload := []byte("HEADER-PAYLOAD!!")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	dirty := append([]byte(nil), headered...)
	copy(dirty[7:], []byte("DiskDude!"))
	rom := env.writeROM("game.nes", dirty)
	item := hash.HashBytes(payload, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="Header Game (USA)">
		<description>Header Game (USA)</description>
		<rom name="game.nes" size="` + itoa(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(env.dats, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := Run(env.opts(false, "copy"))
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(rom)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, dirty) {
		t.Fatal("sort rewrote the source dump")
	}
	dest, err := os.ReadFile(filepath.Join(env.out, "nes", "game.nes"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dest, dirty) {
		t.Fatal("sort stripped or rewrote the header")
	}
	var sawAudit bool
	for _, step := range plan.Steps {
		if step.Header.Skip == 16 {
			sawAudit = true
		}
		if step.Audit != nil && step.Audit.Flagged() {
			sawAudit = true
		}
	}
	if !sawAudit {
		t.Fatalf("header audit flags missing from plan: %s", summarize(plan))
	}
}

func Test7zRoundTripStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.7z")
	payload := []byte("STORE-7Z-BYTES")
	if err := write7z(path, []archiveMember{{Name: "game.nes", Data: payload}}); err != nil {
		t.Fatal(err)
	}
	got, err := readMember(path, "game.nes")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("member = %q", got)
	}
}

type env struct {
	t    *testing.T
	root string
	roms string
	dats string
	out  string
	cfg  config.File
}

func newEnv(t *testing.T, standard string) *env {
	t.Helper()
	root := t.TempDir()
	e := &env{
		t:    t,
		root: root,
		roms: filepath.Join(root, "roms"),
		dats: filepath.Join(root, "dats"),
		out:  filepath.Join(root, "out"),
		cfg:  config.Default(),
	}
	e.cfg.FolderStandard = standard
	e.cfg.OutputDir = e.out
	e.cfg.DATDir = e.dats
	e.cfg.OneGameOneROM = boolPtr(false)
	if err := os.MkdirAll(e.roms, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.dats, 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) opts(dry bool, action string) Options {
	return Options{
		Config:    e.cfg,
		Source:    e.roms,
		DATDir:    e.dats,
		OutputDir: e.out,
		Action:    action,
		DryRun:    dry,
	}
}

func (e *env) writeROM(name string, data []byte) string {
	e.t.Helper()
	path := filepath.Join(e.roms, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		e.t.Fatal(err)
	}
	return path
}

func (e *env) writeDAT(romName string, payload []byte) {
	e.t.Helper()
	item := hash.HashBytes(payload, romName)
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="Test Game (USA)">
		<description>Test Game (USA)</description>
		<rom name="` + romName + `" size="` + itoa(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(e.dats, "nes.dat"), []byte(datXML), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func writeTestZip(t *testing.T, path string, members map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range members {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := map[string][]byte{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		out[zf.Name] = buf.Bytes()
	}
	return out
}

func summarize(plan *Plan) string {
	if plan == nil {
		return "<nil>"
	}
	var b bytes.Buffer
	for _, step := range plan.Steps {
		b.WriteString(step.Kind)
		b.WriteString(" ")
		b.WriteString(step.DisplaySource())
		b.WriteString(" -> ")
		b.WriteString(step.Dest)
		b.WriteString(" ")
		b.WriteString(step.Reason)
		b.WriteString("\n")
	}
	for _, err := range plan.Errors {
		b.WriteString(err.Error())
		b.WriteString("\n")
	}
	return b.String()
}

func boolPtr(v bool) *bool { return &v }

func itoa(n int64) string {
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
