// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package playlist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/hash"
	romsort "github.com/IMetZach/yakipulse/internal/sort"
)

func TestEncodeRetroArchJSON(t *testing.T) {
	t.Parallel()
	file := NewFile()
	file.Items = []Item{{
		Path:   "/roms/nes/game.nes",
		Label:  "Test Game (USA)",
		CRC32:  "aabbccdd",
		DBName: "Nintendo - Nintendo Entertainment System",
	}}
	data, err := Encode(file)
	if err != nil {
		t.Fatal(err)
	}
	var decoded File
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Version != Version {
		t.Fatalf("version = %q", decoded.Version)
	}
	if len(decoded.Items) != 1 {
		t.Fatalf("items = %d", len(decoded.Items))
	}
	item := decoded.Items[0]
	if item.Path != "/roms/nes/game.nes" || item.Label != "Test Game (USA)" {
		t.Fatalf("item = %+v", item)
	}
	if item.CorePath != Detect || item.CoreName != Detect {
		t.Fatalf("cores = %q %q", item.CorePath, item.CoreName)
	}
	if item.CRC32 != "AABBCCDD|crc" {
		t.Fatalf("crc32 = %q", item.CRC32)
	}
	if item.DBName != "Nintendo - Nintendo Entertainment System.lpl" {
		t.Fatalf("db_name = %q", item.DBName)
	}
	if !strings.Contains(string(data), `"db_name"`) || !strings.HasSuffix(string(data), "\n") {
		t.Fatalf("encoded = %s", data)
	}
}

func TestFormatCRCAndDBName(t *testing.T) {
	t.Parallel()
	if got := FormatCRC("deadbeef|crc"); got != "DEADBEEF|crc" {
		t.Fatalf("crc = %q", got)
	}
	if got := FormatCRC("nope"); got != Detect {
		t.Fatalf("bad crc = %q", got)
	}
	if got := DBName("Nintendo - Nintendo Entertainment System", "nes"); got != "Nintendo - Nintendo Entertainment System.lpl" {
		t.Fatalf("dat db = %q", got)
	}
	if got := DBName("", "snes"); got != "Nintendo - Super Nintendo Entertainment System.lpl" {
		t.Fatalf("system db = %q", got)
	}
	if got := DBName("MAME", "mame"); got != "MAME.lpl" {
		t.Fatalf("mame db = %q", got)
	}
}

func TestFromPlanWritesSortedPlaylist(t *testing.T) {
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

	payload := []byte("PLAYLIST-PAYLOAD")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	dirty := append([]byte(nil), headered...)
	copy(dirty[7:], []byte("DiskDude!"))
	romPath := filepath.Join(roms, "game.nes")
	if err := os.WriteFile(romPath, dirty, 0o644); err != nil {
		t.Fatal(err)
	}
	item := hash.HashBytes(payload, "game.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Nintendo - Nintendo Entertainment System</name></header>
	<game name="Playlist Game (USA)">
		<description>Playlist Game (USA)</description>
		<rom name="game.nes" size="` + itoa(item.Digest.Size) + `" crc="` + item.Digest.CRC32 + `" sha1="` + item.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(dats, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.FolderStandard = "batocera"
	cfg.OutputDir = out
	cfg.DATDir = dats
	plan, err := romsort.Run(romsort.Options{
		Config:    cfg,
		Source:    roms,
		DATDir:    dats,
		OutputDir: out,
		Action:    "copy",
	})
	if err != nil {
		t.Fatal(err)
	}

	lists, err := FromPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 1 {
		t.Fatalf("playlists = %d", len(lists))
	}
	if err := WriteAll(lists); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(out, "nes", "game.nes")
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(dirty) {
		t.Fatal("playlist generation rewrote the sorted dump")
	}
	src, err := os.ReadFile(romPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(src) != string(dirty) {
		t.Fatal("playlist generation rewrote the source dump")
	}

	raw, err := os.ReadFile(lists[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded File
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Items) != 1 {
		t.Fatalf("items = %+v", decoded.Items)
	}
	entry := decoded.Items[0]
	if entry.Label != "Playlist Game (USA)" {
		t.Fatalf("label = %q", entry.Label)
	}
	if entry.Path != CleanPath(dest) {
		t.Fatalf("path = %q want %q", entry.Path, CleanPath(dest))
	}
	if entry.CRC32 != FormatCRC(item.Digest.CRC32) {
		t.Fatalf("crc32 = %q want %q", entry.CRC32, FormatCRC(item.Digest.CRC32))
	}
	if entry.DBName != "Nintendo - Nintendo Entertainment System.lpl" {
		t.Fatalf("db_name = %q", entry.DBName)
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
