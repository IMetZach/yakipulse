// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package hash

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lcmps/chdman-go"

	"github.com/IMetZach/yakipulse/internal/disc"
)

func TestHashPathDecodesDiscContainers(t *testing.T) {
	dir := t.TempDir()
	iso := bytes.Repeat([]byte("ISO-PAYLOAD-"), 512) // 6144 bytes, divisible by 2048
	isoPath := filepath.Join(dir, "game.iso")
	if err := os.WriteFile(isoPath, iso, 0o644); err != nil {
		t.Fatal(err)
	}
	want := HashBytes(iso, "game.iso")

	csoPath := filepath.Join(dir, "game.cso")
	if err := disc.WriteCSO(csoPath, iso); err != nil {
		t.Fatal(err)
	}
	pbpPath := filepath.Join(dir, "game.pbp")
	if err := disc.WritePBP(pbpPath, iso); err != nil {
		t.Fatal(err)
	}
	rvzISO := make([]byte, 0x10000)
	copy(rvzISO, iso)
	rvzPath := filepath.Join(dir, "game.rvz")
	if err := disc.WriteRVZ(rvzPath, rvzISO); err != nil {
		t.Fatal(err)
	}
	dvdCHD := filepath.Join(dir, "dvd.chd")
	if _, err := chdman.CreateDVD(context.Background(), isoPath, dvdCHD, chdman.CreateOptions{Force: true, Codecs: []string{"zlib"}}); err != nil {
		t.Fatal(err)
	}

	assertDecoded := func(path string, payload []byte) {
		t.Helper()
		result, err := HashPath(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Errors) != 0 {
			t.Fatalf("%s errors: %v", path, result.Errors)
		}
		if len(result.Items) != 1 {
			t.Fatalf("%s items = %d", path, len(result.Items))
		}
		got := HashBytes(payload, filepath.Base(path))
		if result.Items[0].Digest != got.Digest {
			t.Fatalf("%s digest = %+v want %+v", path, result.Items[0].Digest, got.Digest)
		}
		if result.Items[0].Member == "" {
			t.Fatalf("%s should hash decoded tracks, not the container bytes", path)
		}
	}
	assertDecoded(csoPath, iso)
	assertDecoded(pbpPath, iso)
	assertDecoded(rvzPath, rvzISO)
	assertDecoded(dvdCHD, iso)

	plain, err := HashPath(isoPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.Items) != 1 || plain.Items[0].Digest != want.Digest || plain.Items[0].Member != "" {
		t.Fatalf("iso should hash as a file: %+v", plain.Items)
	}
}

func TestHashPathCHDCDTrack(t *testing.T) {
	dir := t.TempDir()
	bin := make([]byte, 2352*8)
	for i := range bin {
		bin[i] = byte(i)
	}
	if err := os.WriteFile(filepath.Join(dir, "game.bin"), bin, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := filepath.Join(dir, "game.cue")
	if err := os.WriteFile(cue, []byte("FILE \"game.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chdPath := filepath.Join(dir, "game.chd")
	if _, err := chdman.CreateCD(context.Background(), cue, chdPath, chdman.CreateOptions{Force: true, Codecs: []string{"cdzl"}}); err != nil {
		t.Fatal(err)
	}
	result, err := HashPath(chdPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("items = %+v errors=%v", result.Items, result.Errors)
	}
	want := HashBytes(bin, "game.bin")
	if result.Items[0].Digest != want.Digest {
		t.Fatalf("chd track digest mismatch")
	}
}

func TestHashPathCueHashesReferencedBins(t *testing.T) {
	dir := t.TempDir()
	a := []byte("TRACK-A-BYTES-2352-NOT-NEEDED")
	b := []byte("TRACK-B-BYTES")
	if err := os.WriteFile(filepath.Join(dir, "TrackA.bin"), a, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "trackb.bin"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := filepath.Join(dir, "game.cue")
	text := "FILE \"tracka.BIN\" BINARY\r\n  TRACK 01 MODE1/2352\r\n    INDEX 01 00:00:00\r\nFILE \"TRACKB.bin\" BINARY\r\n  TRACK 02 AUDIO\r\n    INDEX 01 00:00:00\r\n"
	if err := os.WriteFile(cue, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := HashPath(cue)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 2 {
		t.Fatalf("cue items = %+v errors=%v", result.Items, result.Errors)
	}
	got := map[string]Digest{}
	for _, item := range result.Items {
		got[filepath.Base(item.Path)] = item.Digest
	}
	if got["TrackA.bin"] != HashBytes(a, "TrackA.bin").Digest {
		t.Fatalf("track A = %+v", got)
	}
	if got["trackb.bin"] != HashBytes(b, "trackb.bin").Digest {
		t.Fatalf("track B = %+v", got)
	}
}

func TestScanSkipsCueSheetsAndHashesBins(t *testing.T) {
	dir := t.TempDir()
	bin := []byte("BIN-DUMP")
	if err := os.WriteFile(filepath.Join(dir, "game.bin"), bin, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "game.cue"), []byte("FILE \"game.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := HashPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || filepath.Base(result.Items[0].Path) != "game.bin" {
		t.Fatalf("items = %+v skipped=%v", result.Items, result.Skipped)
	}
}
