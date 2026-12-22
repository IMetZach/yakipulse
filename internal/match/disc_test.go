// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/lcmps/chdman-go"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/disc"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestMatchDiscContainersAgainstRedumpHashes(t *testing.T) {
	root := t.TempDir()
	roms := filepath.Join(root, "roms")
	if err := os.MkdirAll(roms, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := bytes.Repeat([]byte{0x5a}, 4096)
	isoPath := filepath.Join(roms, "game.iso")
	if err := os.WriteFile(isoPath, iso, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := disc.WriteCSO(filepath.Join(roms, "game.cso"), iso); err != nil {
		t.Fatal(err)
	}
	if err := disc.WritePBP(filepath.Join(roms, "game.pbp"), iso); err != nil {
		t.Fatal(err)
	}
	rvzISO := make([]byte, 0x10000)
	copy(rvzISO, iso)
	if err := disc.WriteRVZ(filepath.Join(roms, "game.rvz"), rvzISO); err != nil {
		t.Fatal(err)
	}
	if _, err := chdman.CreateDVD(context.Background(), isoPath, filepath.Join(roms, "game.chd"), chdman.CreateOptions{Force: true, Codecs: []string{"zlib"}}); err != nil {
		t.Fatal(err)
	}

	isoItem := hash.HashBytes(iso, "game.iso")
	rvzItem := hash.HashBytes(rvzISO, "game.iso")
	df := mustDAT(t, discDAT("Sony - PlayStation 2", []datROM{
		{Game: "ISO Game (USA)", ROM: "game.iso", Digest: isoItem.Digest},
		{Game: "RVZ Game (USA)", ROM: "game.iso", Digest: rvzItem.Digest},
	}))

	opts := DefaultOptions()
	opts.OneG1R = false
	out, err := MatchPath(roms, []*dat.Datafile{df}, opts)
	if err != nil {
		t.Fatal(err)
	}
	matched := map[string]bool{}
	for _, res := range out.Results {
		if res.Status == StatusMatched {
			matched[filepath.Base(res.Path)] = true
		}
	}
	for _, name := range []string{"game.iso", "game.cso", "game.pbp", "game.chd", "game.rvz"} {
		if !matched[name] {
			t.Fatalf("%s did not match\n%s", name, summarize(out))
		}
	}
}

func TestMatchDreamcastGDILayoutDiffersFromCueBinCHD(t *testing.T) {
	root := t.TempDir()
	low := bytes.Repeat([]byte{0x11}, 2352*4)
	high := bytes.Repeat([]byte{0x22}, 2048*4)
	gd := filepath.Join(root, "dc.chd")
	if err := disc.WriteGDCHD(gd, []disc.GDTrackSpec{
		{Type: "MODE1_RAW", SectorSize: 2352, Data: low},
		{Type: "MODE1", SectorSize: 2048, Data: high, Pad: 45000},
	}); err != nil {
		t.Fatal(err)
	}

	cooked := make([]byte, 2352*4)
	for i := 0; i < 4; i++ {
		copy(cooked[i*2352+16:], high[i*2048:(i+1)*2048])
	}
	if err := os.WriteFile(filepath.Join(root, "cd.bin"), cooked, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := filepath.Join(root, "cd.cue")
	if err := os.WriteFile(cue, []byte("FILE \"cd.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cdCHD := filepath.Join(root, "cd.chd")
	if _, err := chdman.CreateCD(context.Background(), cue, cdCHD, chdman.CreateOptions{Force: true, Codecs: []string{"cdzl"}}); err != nil {
		t.Fatal(err)
	}

	gdiTrack := hash.HashBytes(high, "track02.bin")
	df := mustDAT(t, discDAT("Sega - Dreamcast", []datROM{
		{Game: "Dreamcast Game (USA)", ROM: "track02.bin", Digest: gdiTrack.Digest},
	}))
	opts := DefaultOptions()
	opts.OneG1R = false

	gdOut, err := MatchPath(gd, []*dat.Datafile{df}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if gdOut.Matched != 1 {
		t.Fatalf("GD-ROM CHD should match the GDI 2048-byte track\n%s", summarize(gdOut))
	}

	cdOut, err := MatchPath(cdCHD, []*dat.Datafile{df}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if cdOut.Matched != 0 {
		t.Fatalf("cue/bin CHD 2352-byte layout must not match the GDI track\n%s", summarize(cdOut))
	}
}

type datROM struct {
	Game   string
	ROM    string
	Digest hash.Digest
}

func discDAT(system string, roms []datROM) string {
	var b bytes.Buffer
	fmt.Fprintf(&b, "<?xml version=\"1.0\"?>\n<datafile>\n\t<header><name>%s</name></header>\n", system)
	for _, rom := range roms {
		fmt.Fprintf(&b, "\t<game name=\"%s\">\n\t\t<description>%s</description>\n\t\t<rom name=\"%s\" size=\"%d\" crc=\"%s\" md5=\"%s\" sha1=\"%s\"/>\n\t</game>\n",
			rom.Game, rom.Game, rom.ROM, rom.Digest.Size, rom.Digest.CRC32, rom.Digest.MD5, rom.Digest.SHA1)
	}
	b.WriteString("</datafile>\n")
	return b.String()
}
