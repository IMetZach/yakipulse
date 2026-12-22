// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lcmps/chdman-go"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/disc"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/playlist"
)

func TestM3UGroupsDiscsInOrderFlatAndSubfolder(t *testing.T) {
	env := newDiscEnv(t, "batocera")
	disc2 := []byte("DISC-TWO-ISO-BYTES-XXXX")
	disc1 := []byte("DISC-ONE-ISO-BYTES-XXXX")
	writeISO(t, env.roms, "Saga (USA) (Disc 2).iso", disc2)
	writeISO(t, env.roms, "Saga (USA) (Disc 1).iso", disc1)
	writeMultiDAT(t, env.dats, "Sony - PlayStation", []namedDump{
		{Game: "Saga (USA) (Disc 1)", ROM: "Saga (USA) (Disc 1).iso", Data: disc1},
		{Game: "Saga (USA) (Disc 2)", ROM: "Saga (USA) (Disc 2).iso", Data: disc2},
	})

	off := false
	env.cfg.M3USubfolder = &off
	flat, err := Run(Options{Config: env.cfg, Source: env.roms, DATDir: env.dats, OutputDir: env.out, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(flat.M3Us) != 1 {
		t.Fatalf("flat m3u = %+v", flat.M3Us)
	}
	if got := flat.M3Us[0].Entries; len(got) != 2 || got[0] != "Saga (USA) (Disc 1).iso" || got[1] != "Saga (USA) (Disc 2).iso" {
		t.Fatalf("flat order = %v", got)
	}
	wantFlat := filepath.Join(env.out, "psx", "Saga (USA).m3u")
	if flat.M3Us[0].Path != wantFlat {
		t.Fatalf("flat path = %q want %q", flat.M3Us[0].Path, wantFlat)
	}
	if _, err := os.Stat(wantFlat); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote the flat m3u")
	}

	on := true
	env.cfg.M3USubfolder = &on
	env.out = filepath.Join(env.root, "out-sub")
	env.cfg.OutputDir = env.out
	sub, err := Run(Options{Config: env.cfg, Source: env.roms, DATDir: env.dats, OutputDir: env.out})
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.M3Us) != 1 {
		t.Fatalf("sub m3u = %+v steps=%v", sub.M3Us, sub.Plan.Steps)
	}
	dir := filepath.Join(env.out, "psx", "Saga (USA).m3u")
	wantSub := filepath.Join(dir, "Saga (USA).m3u")
	if sub.M3Us[0].Path != wantSub {
		t.Fatalf("sub path = %q want %q", sub.M3Us[0].Path, wantSub)
	}
	for _, name := range []string{"Saga (USA) (Disc 1).iso", "Saga (USA) (Disc 2).iso", "Saga (USA).m3u"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	body, err := os.ReadFile(wantSub)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "Saga (USA) (Disc 1).iso\nSaga (USA) (Disc 2).iso\n" {
		t.Fatalf("m3u body = %q", body)
	}
	if strings.Contains(string(body), "\\") || strings.Contains(string(body), "..") {
		t.Fatalf("m3u path is not a clean relative name: %q", body)
	}
}

func TestM3UCueAndCHDSetsAndLPL(t *testing.T) {
	env := newDiscEnv(t, "es-de")
	track1 := []byte("CUE-DISC-ONE-TRACK")
	track2 := []byte("CUE-DISC-TWO-TRACK")
	writeCueSet(t, env.roms, "Quest (USA) (Disc 1)", track1)
	writeCueSet(t, env.roms, "Quest (USA) (Disc 2)", track2)

	iso1 := bytes.Repeat([]byte{0x41}, 4096)
	iso2 := bytes.Repeat([]byte{0x42}, 4096)
	writeCHD(t, env.roms, "Quest CHD (USA) (Disc 1)", iso1)
	writeCHD(t, env.roms, "Quest CHD (USA) (Disc 2)", iso2)

	writeMultiDAT(t, env.dats, "Sony - PlayStation", []namedDump{
		{Game: "Quest (USA) (Disc 1)", ROM: "Quest (USA) (Disc 1).bin", Data: track1},
		{Game: "Quest (USA) (Disc 2)", ROM: "Quest (USA) (Disc 2).bin", Data: track2},
		{Game: "Quest CHD (USA) (Disc 1)", ROM: "disc.iso", Data: iso1},
		{Game: "Quest CHD (USA) (Disc 2)", ROM: "disc.iso", Data: iso2},
	})

	got, err := Run(Options{Config: env.cfg, Source: env.roms, DATDir: env.dats, OutputDir: env.out})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.M3Us) != 2 {
		t.Fatalf("m3u count = %d %+v", len(got.M3Us), got.M3Us)
	}
	byTitle := map[string]playlist.M3U{}
	for _, list := range got.M3Us {
		byTitle[list.Title] = list
		body, err := os.ReadFile(list.Path)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != playlist.EncodeM3U(list) {
			t.Fatalf("written m3u %s = %q", list.Path, body)
		}
	}
	cueList, ok := byTitle["Quest (USA)"]
	if !ok {
		t.Fatalf("missing cue m3u: %+v", byTitle)
	}
	if len(cueList.Entries) != 2 || !strings.HasSuffix(cueList.Entries[0], ".cue") || !strings.HasSuffix(cueList.Entries[1], ".cue") {
		t.Fatalf("cue entries = %v", cueList.Entries)
	}
	if !strings.Contains(cueList.Entries[0], "Disc 1") || !strings.Contains(cueList.Entries[1], "Disc 2") {
		t.Fatalf("cue order = %v", cueList.Entries)
	}
	chdList, ok := byTitle["Quest CHD (USA)"]
	if !ok {
		t.Fatalf("missing chd m3u: %+v", byTitle)
	}
	if len(chdList.Entries) != 2 || !strings.Contains(chdList.Entries[0], "Disc 1") || !strings.HasSuffix(chdList.Entries[0], ".chd") {
		t.Fatalf("chd entries = %v", chdList.Entries)
	}

	if len(got.Playlists) != 1 {
		t.Fatalf("lpl count = %d", len(got.Playlists))
	}
	raw, err := os.ReadFile(got.Playlists[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded playlist.File
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Items) != 2 {
		t.Fatalf("lpl items = %+v", decoded.Items)
	}
	for _, item := range decoded.Items {
		if !strings.HasSuffix(item.Path, ".m3u") {
			t.Fatalf("lpl path %q should point at the m3u", item.Path)
		}
		if strings.Contains(item.Label, "Disc ") {
			t.Fatalf("lpl label still names a disc: %q", item.Label)
		}
	}
}

func TestM3UCompressedContainersAndOnionFlatDefault(t *testing.T) {
	env := newDiscEnv(t, "onion")
	iso1 := []byte("CSO-DISC-ONE-PAYLOAD")
	iso2 := []byte("PBP-DISC-TWO-PAYLOAD")
	rvz1 := make([]byte, 0x10000)
	rvz2 := make([]byte, 0x10000)
	copy(rvz1, []byte("RVZ-DISC-ONE"))
	copy(rvz2, []byte("RVZ-DISC-TWO"))
	if err := disc.WriteCSO(filepath.Join(env.roms, "Pack (USA) (Disc 1).cso"), iso1); err != nil {
		t.Fatal(err)
	}
	if err := disc.WritePBP(filepath.Join(env.roms, "Pack (USA) (Disc 2).pbp"), iso2); err != nil {
		t.Fatal(err)
	}
	if err := disc.WriteRVZ(filepath.Join(env.roms, "Cube (USA) (Disc 1).rvz"), rvz1); err != nil {
		t.Fatal(err)
	}
	if err := disc.WriteRVZ(filepath.Join(env.roms, "Cube (USA) (Disc 2).rvz"), rvz2); err != nil {
		t.Fatal(err)
	}
	writeMultiDAT(t, env.dats, "Sony - PlayStation", []namedDump{
		{Game: "Pack (USA) (Disc 1)", ROM: "pack1.iso", Data: iso1},
		{Game: "Pack (USA) (Disc 2)", ROM: "pack2.iso", Data: iso2},
		{Game: "Cube (USA) (Disc 1)", ROM: "cube1.iso", Data: rvz1},
		{Game: "Cube (USA) (Disc 2)", ROM: "cube2.iso", Data: rvz2},
	})
	got, err := Run(Options{Config: env.cfg, Source: env.roms, DATDir: env.dats, OutputDir: env.out})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.M3Us) != 2 {
		t.Fatalf("compressed m3u = %+v", got.M3Us)
	}
	for _, list := range got.M3Us {
		if filepath.Base(filepath.Dir(list.Path)) == filepath.Base(list.Path) {
			t.Fatalf("onion default should stay flat, got %s", list.Path)
		}
		if _, err := os.Stat(list.Path); err != nil {
			t.Fatal(err)
		}
		if len(list.Entries) != 2 {
			t.Fatalf("entries = %v", list.Entries)
		}
	}
}

func TestM3UDryRunWritesNothing(t *testing.T) {
	env := newDiscEnv(t, "batocera")
	one := []byte("DRY-DISC-ONE")
	two := []byte("DRY-DISC-TWO")
	writeISO(t, env.roms, "Dry (USA) (Disc 1).iso", one)
	writeISO(t, env.roms, "Dry (USA) (Disc 2).iso", two)
	writeMultiDAT(t, env.dats, "Sony - PlayStation", []namedDump{
		{Game: "Dry (USA) (Disc 1)", ROM: "Dry (USA) (Disc 1).iso", Data: one},
		{Game: "Dry (USA) (Disc 2)", ROM: "Dry (USA) (Disc 2).iso", Data: two},
	})
	got, err := Run(Options{Config: env.cfg, Source: env.roms, DATDir: env.dats, OutputDir: env.out, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.M3Us) != 1 || len(got.Playlists) != 1 {
		t.Fatalf("dry plan m3u=%d lpl=%d", len(got.M3Us), len(got.Playlists))
	}
	if _, err := os.Stat(got.M3Us[0].Path); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote m3u")
	}
	if _, err := os.Stat(filepath.Join(env.out, "psx")); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote output folder")
	}
}

type discEnv struct {
	root string
	roms string
	dats string
	out  string
	cfg  config.File
}

func newDiscEnv(t *testing.T, standard string) *discEnv {
	t.Helper()
	root := t.TempDir()
	env := &discEnv{
		root: root,
		roms: filepath.Join(root, "roms"),
		dats: filepath.Join(root, "dats"),
		out:  filepath.Join(root, "out"),
		cfg:  config.Default(),
	}
	env.cfg.FolderStandard = standard
	env.cfg.OutputDir = env.out
	env.cfg.DATDir = env.dats
	off := false
	env.cfg.OneGameOneROM = &off
	if err := os.MkdirAll(env.roms, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(env.dats, 0o755); err != nil {
		t.Fatal(err)
	}
	return env
}

type namedDump struct {
	Game string
	ROM  string
	Data []byte
}

func writeISO(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeCueSet(t *testing.T, dir, stem string, track []byte) {
	t.Helper()
	bin := stem + ".bin"
	if err := os.WriteFile(filepath.Join(dir, bin), track, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "FILE \"" + bin + "\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n"
	if err := os.WriteFile(filepath.Join(dir, stem+".cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeCHD(t *testing.T, dir, stem string, iso []byte) {
	t.Helper()
	isoPath := filepath.Join(dir, stem+".iso")
	if err := os.WriteFile(isoPath, iso, 0o644); err != nil {
		t.Fatal(err)
	}
	chdPath := filepath.Join(dir, stem+".chd")
	if _, err := chdman.CreateDVD(context.Background(), isoPath, chdPath, chdman.CreateOptions{Force: true, Codecs: []string{"zlib"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(isoPath); err != nil {
		t.Fatal(err)
	}
}

func writeMultiDAT(t *testing.T, dir, system string, dumps []namedDump) {
	t.Helper()
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\"?>\n<datafile>\n\t<header><name>" + system + "</name></header>\n")
	for _, dump := range dumps {
		item := hash.HashBytes(dump.Data, dump.ROM)
		b.WriteString("\t<game name=\"" + dump.Game + "\">\n\t\t<description>" + dump.Game + "</description>\n")
		b.WriteString("\t\t<rom name=\"" + dump.ROM + "\" size=\"" + itoa(item.Digest.Size) + "\" crc=\"" + item.Digest.CRC32 + "\" sha1=\"" + item.Digest.SHA1 + "\"/>\n")
		b.WriteString("\t</game>\n")
	}
	b.WriteString("</datafile>\n")
	if err := os.WriteFile(filepath.Join(dir, "disc.dat"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
