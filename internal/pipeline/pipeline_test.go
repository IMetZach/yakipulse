// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/playlist"
)

func TestPipelineDryRunAndWrite(t *testing.T) {
	root := t.TempDir()
	roms := filepath.Join(root, "roms")
	dats := filepath.Join(root, "dats")
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(roms, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dats, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("PIPE-PAYLOAD")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	romPath := filepath.Join(roms, "game.nes")
	if err := os.WriteFile(romPath, headered, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(payload, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="Pipe Game (USA)">
		<description>Pipe Game (USA)</description>
		<rom name="game.nes" size="` + itoa(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(dats, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Source = roms
	cfg.DATDir = dats
	cfg.OutputDir = out
	cfg.FolderStandard = "batocera"

	dry, err := Run(Options{Config: cfg, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.Plan == nil || !dry.Plan.DryRun {
		t.Fatal("expected dry-run plan")
	}
	if len(dry.Playlists) != 1 {
		t.Fatalf("dry playlists = %d", len(dry.Playlists))
	}
	if _, err := os.Stat(filepath.Join(out, "nes", "game.nes")); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote sorted dump")
	}
	if _, err := os.Stat(dry.Playlists[0].Path); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote playlist")
	}

	got, err := Run(Options{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(out, "nes", "game.nes")
	bytes, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(bytes) != string(headered) {
		t.Fatal("pipeline stripped or rewrote the header")
	}
	raw, err := os.ReadFile(got.Playlists[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded playlist.File
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Items) != 1 || decoded.Items[0].Label != "Pipe Game (USA)" {
		t.Fatalf("playlist = %+v", decoded)
	}
}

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
