// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lcmps/chdman-go"
)

func TestParseCueToleratesTextDifferences(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "Track One.bin")
	if err := os.WriteFile(bin, []byte("track-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	cuePath := filepath.Join(dir, "game.cue")
	text := "\ufeffFILE \"track one.BIN\" BINARY\r\n  TRACK  01  MODE1/2352\r\n    INDEX 01 00:00:00\r\n"
	if err := os.WriteFile(cuePath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	cue, err := ParseCue(cuePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cue.Files) != 1 || cue.Files[0].Tracks[0].Number != 1 {
		t.Fatalf("cue = %+v", cue)
	}
	got, err := cue.Resolve(cue.Files[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "Track One.bin" {
		t.Fatalf("resolved %s", got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
}

func TestCSODecodesToISO(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	iso := bytes.Repeat([]byte("CSO-ISO-PAYLOAD-"), 256) // 4096 bytes, multiple of the CSO block size
	path := filepath.Join(dir, "game.cso")
	if err := WriteCSO(path, iso); err != nil {
		t.Fatal(err)
	}
	kind, tracks, err := Expand(path)
	if err != nil {
		t.Fatal(err)
	}
	if kind != KindCSO || len(tracks) != 1 {
		t.Fatalf("kind %s tracks %d", kind, len(tracks))
	}
	got, err := readAllTrack(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, iso) {
		t.Fatalf("decoded %d bytes, want %d", len(got), len(iso))
	}
}

func TestPBPDecodesToISO(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	iso := append(bytes.Repeat([]byte{0}, 0x8000), []byte{1, 'C', 'D', '0', '0', '1'}...)
	iso = append(iso, bytes.Repeat([]byte("PBP"), 100)...)
	path := filepath.Join(dir, "game.pbp")
	if err := WritePBP(path, iso); err != nil {
		t.Fatal(err)
	}
	_, tracks, err := Expand(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readAllTrack(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, iso) {
		t.Fatal("pbp iso mismatch")
	}
}

func TestRVZDecodesToISO(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	iso := make([]byte, 0x10000)
	for i := range iso {
		iso[i] = byte(i)
	}
	path := filepath.Join(dir, "game.rvz")
	if err := WriteRVZ(path, iso); err != nil {
		t.Fatal(err)
	}
	_, tracks, err := Expand(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readAllTrack(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, iso) {
		t.Fatal("rvz iso mismatch")
	}
}

func TestCHDCDDecodesTracks(t *testing.T) {
	dir := t.TempDir()
	bin := make([]byte, sectorRaw*8)
	for i := range bin {
		bin[i] = byte(i * 3)
	}
	if err := os.WriteFile(filepath.Join(dir, "game.bin"), bin, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "FILE \"game.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n"
	cuePath := filepath.Join(dir, "game.cue")
	if err := os.WriteFile(cuePath, []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	chdPath := filepath.Join(dir, "game.chd")
	if _, err := chdman.CreateCD(context.Background(), cuePath, chdPath, chdman.CreateOptions{Force: true, Codecs: []string{"cdzl"}}); err != nil {
		t.Fatal(err)
	}
	kind, tracks, err := Expand(chdPath)
	if err != nil {
		t.Fatal(err)
	}
	if kind != KindCHD || len(tracks) != 1 {
		t.Fatalf("kind %s tracks %d", kind, len(tracks))
	}
	got, err := readAllTrack(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bin) {
		t.Fatalf("chd track mismatch: got %d want %d", len(got), len(bin))
	}
}

func TestCHDDVDDecodesISO(t *testing.T) {
	dir := t.TempDir()
	iso := bytes.Repeat([]byte("DVD!"), 512)
	isoPath := filepath.Join(dir, "game.iso")
	if err := os.WriteFile(isoPath, iso, 0o644); err != nil {
		t.Fatal(err)
	}
	chdPath := filepath.Join(dir, "game.chd")
	if _, err := chdman.CreateDVD(context.Background(), isoPath, chdPath, chdman.CreateOptions{Force: true, Codecs: []string{"zlib"}}); err != nil {
		t.Fatal(err)
	}
	_, tracks, err := Expand(chdPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readAllTrack(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, iso) {
		t.Fatal("dvd chd mismatch")
	}
}

func TestDreamcastGDCHDKeepsGDILayout(t *testing.T) {
	dir := t.TempDir()
	low := bytes.Repeat([]byte{0x11}, 2352*4)
	high := bytes.Repeat([]byte{0x22}, 2048*4)
	chdPath := filepath.Join(dir, "dc.chd")
	if err := WriteGDCHD(chdPath, []GDTrackSpec{
		{Type: "MODE1_RAW", SectorSize: 2352, Data: low, Pad: 0},
		{Type: "MODE1", SectorSize: 2048, Data: high, Pad: 45000},
	}); err != nil {
		t.Fatal(err)
	}
	_, tracks, err := Expand(chdPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 2 {
		t.Fatalf("tracks = %d", len(tracks))
	}
	got0, err := readAllTrack(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	got1, err := readAllTrack(tracks[1])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got0, low) || !bytes.Equal(got1, high) {
		t.Fatalf("gdi layout mismatch %d %d", len(got0), len(got1))
	}

	// A cue/bin CHD of the same payload expanded to 2352-byte sectors is a
	// different track layout and must not hash as the GDI high-density track.
	cooked := make([]byte, 2352*4)
	for i := 0; i < 4; i++ {
		copy(cooked[i*2352+16:], high[i*2048:(i+1)*2048])
	}
	if bytes.Equal(cooked, high) {
		t.Fatal("cue/bin layout unexpectedly equals GDI track")
	}
}

func TestParseGDIToleratesCaseAndCRLF(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Track01.bin"), []byte("gdi-track"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "game.gdi")
	text := "1\r\n1 0 4 2352 track01.BIN 0\r\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	gdi, err := ParseGDI(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gdi.Resolve(gdi.Tracks[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "Track01.bin" {
		t.Fatalf("resolved %s", got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
}

func TestFindSetsKeepsCueMembers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), []byte("aaa"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.bin"), []byte("bbb"), 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "FILE \"A.BIN\" BINARY\r\n  TRACK 01 MODE1/2352\r\n    INDEX 01 00:00:00\r\nFILE \"b.bin\" BINARY\r\n  TRACK 02 AUDIO\r\n    INDEX 01 00:00:00\r\n"
	if err := os.WriteFile(filepath.Join(dir, "game.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	sets, err := FindSets(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sets) != 1 || len(sets[0].Members) != 3 {
		t.Fatalf("sets = %+v", sets)
	}
}
