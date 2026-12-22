// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestMatchCartridgeByPayloadAndFile(t *testing.T) {
	t.Parallel()
	payload := []byte("PRGCHRDATA123456")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	plain := hash.HashBytes(payload, "plain.nes")
	headed := hash.HashBytes(headered, "headed.nes")

	df := mustDAT(t, cartridgeDAT(plain.Digest, "10-Yard Fight (USA)", "10-Yard Fight (USA).nes"))
	opts := DefaultOptions()
	opts.OneG1R = false

	out := MatchItems([]hash.Item{
		withPath(plain, "plain.nes"),
		withPath(headed, "headed.nes"),
	}, []*dat.Datafile{df}, opts)

	if out.Matched != 2 || out.Unmatched != 0 {
		t.Fatalf("matched=%d unmatched=%d results=%+v", out.Matched, out.Unmatched, summarize(out))
	}
	var sawPayload, sawFile bool
	for _, res := range out.Results {
		if res.Selected == nil {
			t.Fatalf("missing selection for %s", res.DisplayPath())
		}
		if res.Selected.Game.Name != "10-Yard Fight (USA)" {
			t.Fatalf("game = %s", res.Selected.Game.Name)
		}
		switch res.Path {
		case "headed.nes":
			if res.Header.Skip != 16 || res.Header.Format != "iNES" {
				t.Fatalf("header = %+v", res.Header)
			}
			if res.Selected.HashKind != HashPayload {
				t.Fatalf("headered match kind = %s", res.Selected.HashKind)
			}
			if res.Digest == res.Payload {
				t.Fatal("headered dump should keep distinct full and payload digests")
			}
			sawPayload = true
		case "plain.nes":
			if res.Selected.HashKind != HashFile {
				t.Fatalf("plain match kind = %s", res.Selected.HashKind)
			}
			sawFile = true
		}
	}
	if !sawPayload || !sawFile {
		t.Fatalf("payload=%v file=%v", sawPayload, sawFile)
	}
}

func TestMatchRejectsCRCWhenSHA1Disagrees(t *testing.T) {
	t.Parallel()
	payload := []byte("hello-rom")
	item := hash.HashBytes(payload, "game.bin")
	other := hash.HashBytes([]byte("other-rom"), "other.bin")
	xml := fmt.Sprintf(`<?xml version="1.0"?>
<datafile>
	<header><name>Test</name></header>
	<game name="Collision">
		<description>Collision</description>
		<rom name="game.bin" size="%d" crc="%s" sha1="%s"/>
	</game>
</datafile>`, item.Digest.Size, item.Digest.CRC32, other.Digest.SHA1)
	df := parseDAT(t, xml)
	out := MatchItems([]hash.Item{withPath(item, "game.bin")}, []*dat.Datafile{df}, DefaultOptions())
	if out.Unmatched != 1 || out.Matched != 0 {
		t.Fatalf("expected unmatched CRC collision, got %+v", summarize(out))
	}
}

func TestMatchArchiveMember(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	payload := []byte("ZIP-MEMBER-ROM")
	item := hash.HashBytes(payload, "game.nes")
	zipPath := filepath.Join(dir, "game.zip")
	writeZip(t, zipPath, "game.nes", payload)

	df := mustDAT(t, cartridgeDAT(item.Digest, "Zip Game (USA)", "game.nes"))
	out, err := MatchPath(zipPath, []*dat.Datafile{df}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if out.Matched != 1 {
		t.Fatalf("matched=%d unmatched=%d errors=%v", out.Matched, out.Unmatched, out.Errors)
	}
	res := out.Results[0]
	if res.Member != "game.nes" || res.Selected == nil || res.Selected.Game.Name != "Zip Game (USA)" {
		t.Fatalf("result = %+v", res)
	}
}

func TestMatchPreservesDirtyHeaderFlags(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	data := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(data[7:], []byte("DiskDude!"))
	path := filepath.Join(dir, "dirty.nes")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	item, err := hash.HashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	df := mustDAT(t, cartridgeDAT(item.Payload, "Dirty Game (USA)", "dirty.nes"))
	out, err := MatchPath(path, []*dat.Datafile{df}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := Unchanged(path, data); err != nil {
		t.Fatal(err)
	}
	if out.Matched != 1 {
		t.Fatalf("matched=%d unmatched=%d", out.Matched, out.Unmatched)
	}
	res := out.Results[0]
	if res.Selected == nil || res.Selected.HashKind != HashPayload {
		t.Fatalf("expected payload match, got %+v", res.Selected)
	}
	if res.Audit == nil || !res.Audit.Flagged() {
		t.Fatalf("expected flagged audit, got %+v", res.Audit)
	}
	found := false
	for _, issue := range res.Audit.Issues {
		if strings.Contains(issue.Message, "DiskDude") || issue.Code == "dirty_bytes" {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit issues = %+v", res.Audit.Issues)
	}
	if res.Header.Format != "iNES" || res.Header.Skip != 16 {
		t.Fatalf("header metadata = %+v", res.Header)
	}
}

func TestRegionAliasesAndGameRegions(t *testing.T) {
	t.Parallel()
	if CanonicalRegion("eur") != "Europe" || CanonicalRegion("JPN") != "Japan" {
		t.Fatalf("aliases failed")
	}
	game := &dat.Game{
		Name:        "Example (USA, Europe)",
		Description: "Example (USA, Europe)",
		Releases:    []dat.Release{{Region: "USA"}, {Region: "EUR"}},
	}
	got := GameRegions(game)
	if len(got) < 2 || got[0] != "USA" || got[1] != "Europe" {
		t.Fatalf("regions = %v", got)
	}
}

func cartridgeDAT(d hash.Digest, game, rom string) string {
	return fmt.Sprintf(`<?xml version="1.0"?>
<datafile>
	<header>
		<name>Nintendo - Nintendo Entertainment System</name>
		<author>No-Intro</author>
	</header>
	<game name="%s">
		<description>%s</description>
		<rom name="%s" size="%d" crc="%s" md5="%s" sha1="%s"/>
	</game>
</datafile>`, game, game, rom, d.Size, d.CRC32, d.MD5, d.SHA1)
}

func parseDAT(t *testing.T, xml string) *dat.Datafile {
	t.Helper()
	files, err := dat.Parse(strings.NewReader(xml), "test.dat")
	if err != nil {
		t.Fatal(err)
	}
	return files[0]
}

func mustDAT(t *testing.T, xml string) *dat.Datafile {
	t.Helper()
	return parseDAT(t, xml)
}

func withPath(item hash.Item, path string) hash.Item {
	item.Path = path
	return item
}

func writeZip(t *testing.T, path, member string, data []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(member)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func summarize(out *Outcome) string {
	var b strings.Builder
	for _, res := range out.Results {
		fmt.Fprintf(&b, "%s %s", res.DisplayPath(), res.Status)
		if res.Selected != nil && res.Selected.Game != nil {
			fmt.Fprintf(&b, " %s/%s", res.Selected.Game.Name, res.Selected.HashKind)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
