// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestIntegrationCartridgeTreeHeaderlessAnd1G1R(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	datDir := filepath.Join(root, "dats")
	romDir := filepath.Join(root, "roms")
	if err := os.MkdirAll(datDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(romDir, 0o755); err != nil {
		t.Fatal(err)
	}

	usaPayload := []byte("USA-PAYLOAD-BYTES")
	jpPayload := []byte("JPN-PAYLOAD-BYTES")
	usaHeadered := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, usaPayload...)
	usaPath := filepath.Join(romDir, "Example (USA).nes")
	jpPath := filepath.Join(romDir, "Example (Japan).nes")
	zipPath := filepath.Join(romDir, "japan.zip")
	if err := os.WriteFile(usaPath, usaHeadered, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jpPath, jpPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	writeZip(t, zipPath, "Example (Japan).nes", jpPayload)

	usaItem := hash.HashBytes(usaPayload, "usa.nes")
	jpItem := hash.HashBytes(jpPayload, "jp.nes")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header>
		<name>Nintendo - Nintendo Entertainment System</name>
		<author>No-Intro</author>
	</header>
	<game name="Example (USA)">
		<description>Example (USA)</description>
		<release name="Example" region="USA"/>
		<rom name="Example (USA).nes" size="` + itoa(usaItem.Digest.Size) + `" crc="` + usaItem.Digest.CRC32 + `" sha1="` + usaItem.Digest.SHA1 + `"/>
	</game>
	<game name="Example (Japan)" cloneof="Example (USA)">
		<description>Example (Japan)</description>
		<release name="Example" region="Japan"/>
		<rom name="Example (Japan).nes" size="` + itoa(jpItem.Digest.Size) + `" crc="` + jpItem.Digest.CRC32 + `" sha1="` + jpItem.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(datDir, "nes.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultOptions()
	opts.Regions = []string{"USA", "Japan"}
	out, err := MatchDir(datDir, romDir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := Unchanged(usaPath, usaHeadered); err != nil {
		t.Fatal(err)
	}
	if err := Unchanged(jpPath, jpPayload); err != nil {
		t.Fatal(err)
	}

	var usa *Result
	japanMatched, japanFiltered := 0, 0
	for i := range out.Results {
		res := out.Results[i]
		if res.Path == usaPath {
			usa = &out.Results[i]
		}
		if res.Selected != nil && res.Selected.Game != nil && res.Selected.Game.Name == "Example (Japan)" {
			if res.Status == StatusMatched {
				japanMatched++
			}
		}
		if res.Status == StatusFiltered {
			japanFiltered++
		}
	}
	if usa == nil || usa.Status != StatusMatched {
		t.Fatalf("USA result = %+v unmatched=%d filtered=%d", usa, out.Unmatched, out.Filtered)
	}
	if usa.Selected == nil || usa.Selected.HashKind != HashPayload {
		t.Fatalf("USA should match headerless payload, got %+v", usa.Selected)
	}
	if usa.Header.Skip != 16 {
		t.Fatalf("USA header = %+v", usa.Header)
	}
	if japanFiltered < 1 {
		t.Fatalf("expected Japan dumps filtered by 1G1R; japanMatched=%d filtered=%d results=\n%s", japanMatched, japanFiltered, summarize(out))
	}

	loaded, err := dat.LoadDir(datDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Datafiles) != 1 {
		t.Fatalf("dats = %d", len(loaded.Datafiles))
	}
}

func itoa(n int64) string {
	return fmtInt(n)
}

func fmtInt(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
