// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lcmps/chdman-go"

	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestCopyKeepsMultiFileCueSetIntact(t *testing.T) {
	env := newEnv(t, "batocera")
	trackA := []byte("CUE-TRACK-A")
	trackB := []byte("CUE-TRACK-B")
	if err := os.WriteFile(filepath.Join(env.roms, "game (Track 1).bin"), trackA, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.roms, "game (Track 2).bin"), trackB, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "FILE \"game (Track 1).bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\nFILE \"game (Track 2).bin\" BINARY\n  TRACK 02 AUDIO\n    INDEX 01 00:00:00\n"
	if err := os.WriteFile(filepath.Join(env.roms, "game.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDiscDAT(t, env, "Sony - PlayStation", []romHash{
		{Name: "game (Track 1).bin", Data: trackA},
		{Name: "game (Track 2).bin", Data: trackB},
	})

	plan, err := Run(env.opts(false, "copy"))
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(env.out, "psx")
	for _, name := range []string{"game.cue", "game (Track 1).bin", "game (Track 2).bin"} {
		if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
			t.Fatalf("missing %s after copy: %v\n%s", name, err, summarize(plan))
		}
	}
	gotCue, err := os.ReadFile(filepath.Join(dest, "game.cue"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotCue, []byte(cue)) {
		t.Fatal("cue sheet bytes changed")
	}
}

func TestMoveKeepsMultiFileCueSetIntact(t *testing.T) {
	env := newEnv(t, "batocera")
	track := []byte("MOVE-TRACK")
	srcBin := filepath.Join(env.roms, "disc.bin")
	srcCue := filepath.Join(env.roms, "disc.cue")
	if err := os.WriteFile(srcBin, track, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcCue, []byte("FILE \"disc.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDiscDAT(t, env, "Sony - PlayStation", []romHash{{Name: "disc.bin", Data: track}})

	if _, err := Run(env.opts(false, "move")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(srcBin); !os.IsNotExist(err) {
		t.Fatal("move should remove the bin")
	}
	if _, err := os.Stat(srcCue); !os.IsNotExist(err) {
		t.Fatal("move should remove the cue")
	}
	if _, err := os.Stat(filepath.Join(env.out, "psx", "disc.bin")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.out, "psx", "disc.cue")); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveKeepsMultiFileCueSetIntact(t *testing.T) {
	env := newEnv(t, "batocera")
	env.cfg.UniformArchive = "zip"
	trackA := []byte("ZIP-TRACK-A")
	trackB := []byte("ZIP-TRACK-B")
	if err := os.WriteFile(filepath.Join(env.roms, "set.bin"), trackA, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.roms, "set (Track 2).bin"), trackB, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.roms, "set.cue"), []byte("FILE \"set.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\nFILE \"set (Track 2).bin\" BINARY\n  TRACK 02 AUDIO\n    INDEX 01 00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDiscDAT(t, env, "Sony - PlayStation", []romHash{
		{Name: "set.bin", Data: trackA},
		{Name: "set (Track 2).bin", Data: trackB},
	})

	plan, err := Run(env.opts(false, "copy"))
	if err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(env.out, "psx", "set.zip")
	members := readZip(t, zipPath)
	for _, name := range []string{"set.cue", "set.bin", "set (Track 2).bin"} {
		if _, ok := members[name]; !ok {
			t.Fatalf("zip missing %s: %v\n%s", name, zipNames(members), summarize(plan))
		}
	}
}

func TestSortCopiesCHDContainerNotDecodedTracks(t *testing.T) {
	env := newEnv(t, "batocera")
	iso := bytes.Repeat([]byte{0x3c}, 4096)
	isoPath := filepath.Join(env.roms, "game.iso")
	if err := os.WriteFile(isoPath, iso, 0o644); err != nil {
		t.Fatal(err)
	}
	chdPath := filepath.Join(env.roms, "game.chd")
	if _, err := chdman.CreateDVD(context.Background(), isoPath, chdPath, chdman.CreateOptions{Force: true, Codecs: []string{"zlib"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(isoPath); err != nil {
		t.Fatal(err)
	}
	writeDiscDAT(t, env, "Sony - PlayStation 2", []romHash{{Name: "game.iso", Data: iso}})

	plan, err := Run(env.opts(false, "copy"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.out, "ps2", "game.chd")); err != nil {
		t.Fatalf("expected CHD container in output: %v\n%s", err, summarize(plan))
	}
	if _, err := os.Stat(filepath.Join(env.out, "ps2", "game.iso")); err == nil {
		t.Fatal("sort extracted the CHD instead of keeping the container")
	}
}

type romHash struct {
	Name string
	Data []byte
}

func writeDiscDAT(t *testing.T, env *env, system string, roms []romHash) {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\"?>\n<datafile>\n\t<header><name>" + system + "</name></header>\n")
	b.WriteString("\t<game name=\"Disc Game (USA)\">\n\t\t<description>Disc Game (USA)</description>\n")
	for _, rom := range roms {
		item := hash.HashBytes(rom.Data, rom.Name)
		b.WriteString("\t\t<rom name=\"" + rom.Name + "\" size=\"" + itoa(item.Digest.Size) + "\" crc=\"" + item.Digest.CRC32 + "\" sha1=\"" + item.Digest.SHA1 + "\"/>\n")
	}
	b.WriteString("\t</game>\n</datafile>\n")
	if err := os.WriteFile(filepath.Join(env.dats, "disc.dat"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func zipNames(members map[string][]byte) []string {
	var names []string
	for name := range members {
		names = append(names, name)
	}
	return names
}
