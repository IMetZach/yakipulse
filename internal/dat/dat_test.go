// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const logiqxDAT = `<?xml version="1.0"?>
<!DOCTYPE datafile PUBLIC "-//Logiqx//DTD ROM Management Datafile//EN" "http://www.logiqx.com/Dats/datafile.dtd">
<datafile>
	<header>
		<name>Nintendo - Nintendo Entertainment System</name>
		<description>Nintendo Entertainment System (No-Intro)</description>
		<version>20240101-000000</version>
		<author>No-Intro</author>
		<homepage>https://www.no-intro.org</homepage>
	</header>
	<game name="10-Yard Fight (USA, Europe)">
		<description>10-Yard Fight (USA, Europe)</description>
		<release name="10-Yard Fight" region="USA" language="EN"/>
		<release name="10-Yard Fight" region="EUR" language="EN"/>
		<rom name="10-Yard Fight (USA, Europe).nes" size="24592" crc="A1B2C3D4" md5="D41D8CD98F00B204E9800998ECF8427E" sha1="DA39A3EE5E6B4B0D3255BFEF95601890AFD80709"/>
	</game>
	<game name="10-Yard Fight (Japan)" cloneof="10-Yard Fight (USA, Europe)" romof="10-Yard Fight (USA, Europe)">
		<description>10-Yard Fight (Japan)</description>
		<rom name="10-Yard Fight (Japan).nes" size="24592" crc="1" md5="00000000000000000000000000000001" sha1="0000000000000000000000000000000000000001" status="baddump"/>
	</game>
	<machine name="nes-bios" isbios="yes">
		<description>NES BIOS</description>
		<rom name="bios.bin" size="16" crc="FFFFFFFF" sha1="FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF"/>
	</machine>
</datafile>
`

const clrMameProDAT = `// example ClrMamePro DAT
/* block comment */
clrmamepro (
	name "Sega - Mega Drive - Genesis"
	description "Mega Drive (ClrMamePro)"
	version "20240202"
	author "No-Intro"
	homepage "https://www.no-intro.org"
)

game (
	name "Sonic The Hedgehog (USA, Europe)"
	description "Sonic The Hedgehog (USA, Europe)"
	rom ( name "Sonic The Hedgehog (USA, Europe).md" size 524288 crc 9B4B4B4B md5 0123456789ABCDEFFEDCBA9876543210 sha1 0123456789ABCDEFFEDCBA9876543210ABCDEF01 )
)

game (
	name clone-sonic
	cloneof "Sonic The Hedgehog (USA, Europe)"
	romof "Sonic The Hedgehog (USA, Europe)"
	sampleof "Sonic The Hedgehog (USA, Europe)"
	rom ( name "bad.md" size 16 crc ABCDEF01 flags baddump )
	rom ( name "missing.md" size 16 flags nodump )
)

resource (
	name bios-md
	isbios yes
	rom ( name bios.md size 8 crc 1 )
)
`

const mameXML = `<?xml version="1.0"?>
<!DOCTYPE mame [
<!ELEMENT mame (machine+)>
<!ATTLIST mame build CDATA #IMPLIED>
]>
<mame build="0.261 (mame0261)" debug="no" mameconfig="10">
	<machine name="puckman" sourcefile="pacman.cpp">
		<description>Puck Man (Japan set 1)</description>
		<year>1980</year>
		<manufacturer>Namco</manufacturer>
		<rom name="pm1_prg1.6e" size="2048" crc="F36E88AB" sha1="813CECF44BF5464B1AED64B36F5047E4C79BA176"/>
		<device_ref name="namco51"/>
	</machine>
	<machine name="pacman" cloneof="puckman" romof="puckman" sourcefile="pacman.cpp">
		<description>Pac-Man (Midway)</description>
		<year>1980</year>
		<manufacturer>Namco (Midway license)</manufacturer>
		<rom name="pacman.6e" merge="pm1_prg1.6e" size="2048" crc="f36e88ab" sha1="813cecf44bf5464b1aed64b36f5047e4c79ba176"/>
	</machine>
	<machine name="namco51" isdevice="yes" runnable="no" sourcefile="namco51.cpp">
		<description>Namco 51xx</description>
		<rom name="51xx.bin" size="1024" crc="c2f57ef3" sha1="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"/>
	</machine>
	<machine name="neogeo" isbios="yes" runnable="yes" sourcefile="neogeo.cpp">
		<description>Neo-Geo</description>
		<rom name="sp-s2.sp1" size="131072" crc="9036d879" sha1="4f5c2d1b0a9e8d7c6b5a4938271605f4e3d2c1b0"/>
		<rom name="nodump.bin" size="1024" status="nodump"/>
		<rom name="bad.bin" size="1024" crc="00000001" sha1="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" status="baddump"/>
		<disk name="cdrom.chd" sha1="cccccccccccccccccccccccccccccccccccccccc"/>
	</machine>
</mame>
`

func TestDetectFormats(t *testing.T) {
	t.Parallel()
	if got := Detect([]byte(logiqxDAT)); got != FormatLogiqx {
		t.Fatalf("logiqx detect = %q", got)
	}
	if got := Detect([]byte(clrMameProDAT)); got != FormatClrMamePro {
		t.Fatalf("cmp detect = %q", got)
	}
	if got := Detect([]byte(mameXML)); got != FormatMAME {
		t.Fatalf("mame detect = %q", got)
	}
	if got := Detect([]byte("PK\x03\x04rest")); got != FormatZip {
		t.Fatalf("zip detect = %q", got)
	}
	if got := Detect([]byte("not a dat")); got != "" {
		t.Fatalf("unknown detect = %q", got)
	}
	bom := append([]byte{0xef, 0xbb, 0xbf}, []byte(logiqxDAT)...)
	if got := Detect(bom); got != FormatLogiqx {
		t.Fatalf("bom detect = %q", got)
	}
}

func TestParseLogiqx(t *testing.T) {
	t.Parallel()
	files, err := Parse(strings.NewReader(logiqxDAT), "nes.dat")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("files = %d", len(files))
	}
	df := files[0]
	if df.Header.Format != FormatLogiqx {
		t.Fatalf("format = %q", df.Header.Format)
	}
	if df.Header.Name != "Nintendo - Nintendo Entertainment System" {
		t.Fatalf("name = %q", df.Header.Name)
	}
	if df.Header.Author != "No-Intro" || df.Header.Version != "20240101-000000" {
		t.Fatalf("header = %+v", df.Header)
	}
	if df.Header.Homepage != "https://www.no-intro.org" {
		t.Fatalf("homepage = %q", df.Header.Homepage)
	}
	if df.GameCount() != 3 || df.ROMCount() != 3 {
		t.Fatalf("counts games=%d roms=%d", df.GameCount(), df.ROMCount())
	}

	parent, ok := df.Index().Game("10-Yard Fight (USA, Europe)")
	if !ok {
		t.Fatal("missing parent game")
	}
	if parent.CloneOf != "" || len(parent.Releases) != 2 {
		t.Fatalf("parent = %+v", parent)
	}
	if parent.Releases[0].Region != "USA" || parent.Releases[0].Language != "EN" {
		t.Fatalf("release = %+v", parent.Releases[0])
	}
	rom := parent.ROMs[0]
	if rom.CRC32 != "a1b2c3d4" || rom.MD5 != "d41d8cd98f00b204e9800998ecf8427e" {
		t.Fatalf("hashes = %+v", rom)
	}
	if rom.SHA1 != "da39a3ee5e6b4b0d3255bfef95601890afd80709" {
		t.Fatalf("sha1 = %q", rom.SHA1)
	}
	if rom.Status != StatusGood || rom.Size != 24592 {
		t.Fatalf("rom = %+v", rom)
	}

	clone, ok := df.Index().Game("10-Yard Fight (Japan)")
	if !ok {
		t.Fatal("missing clone")
	}
	if clone.CloneOf != "10-Yard Fight (USA, Europe)" || clone.RomOf != clone.CloneOf {
		t.Fatalf("clone links = %+v", clone)
	}
	if clone.ROMs[0].CRC32 != "00000001" {
		t.Fatalf("padded crc = %q", clone.ROMs[0].CRC32)
	}
	if clone.ROMs[0].Status != StatusBaddump {
		t.Fatalf("status = %q", clone.ROMs[0].Status)
	}

	bios, ok := df.Index().Game("nes-bios")
	if !ok || !bios.IsBIOS || bios.Kind != KindMachine {
		t.Fatalf("bios = %+v", bios)
	}

	hits := df.Index().LookupSHA1("DA39A3EE5E6B4B0D3255BFEF95601890AFD80709")
	if len(hits) != 1 || hits[0].Game.Name != parent.Name {
		t.Fatalf("sha1 hits = %+v", hits)
	}
	if got := df.Index().LookupCRC32("A1B2C3D4"); len(got) != 1 {
		t.Fatalf("crc hits = %d", len(got))
	}
	if got := df.Index().LookupMD5("d41d8cd98f00b204e9800998ecf8427e"); len(got) != 1 {
		t.Fatalf("md5 hits = %d", len(got))
	}
}

func TestParseClrMamePro(t *testing.T) {
	t.Parallel()
	files, err := Parse(strings.NewReader(clrMameProDAT), "md.dat")
	if err != nil {
		t.Fatal(err)
	}
	df := files[0]
	if df.Header.Format != FormatClrMamePro {
		t.Fatalf("format = %q", df.Header.Format)
	}
	if df.Header.Name != "Sega - Mega Drive - Genesis" || df.Header.Author != "No-Intro" {
		t.Fatalf("header = %+v", df.Header)
	}
	if df.GameCount() != 3 {
		t.Fatalf("games = %d", df.GameCount())
	}
	parent, ok := df.Index().Game("Sonic The Hedgehog (USA, Europe)")
	if !ok {
		t.Fatal("missing parent")
	}
	if parent.ROMs[0].CRC32 != "9b4b4b4b" || parent.ROMs[0].MD5 != "0123456789abcdeffedcba9876543210" {
		t.Fatalf("rom = %+v", parent.ROMs[0])
	}
	clone, ok := df.Index().Game("clone-sonic")
	if !ok {
		t.Fatal("missing clone")
	}
	if clone.CloneOf != "Sonic The Hedgehog (USA, Europe)" || clone.SampleOf != clone.CloneOf {
		t.Fatalf("clone = %+v", clone)
	}
	if clone.ROMs[0].Status != StatusBaddump || clone.ROMs[1].Status != StatusNodump {
		t.Fatalf("statuses = %+v", clone.ROMs)
	}
	if clone.ROMs[1].CRC32 != "" {
		t.Fatalf("nodump crc = %q", clone.ROMs[1].CRC32)
	}
	bios, ok := df.Index().Game("bios-md")
	if !ok || !bios.IsBIOS || bios.Kind != KindResource {
		t.Fatalf("bios = %+v ok=%v", bios, ok)
	}
	if bios.ROMs[0].CRC32 != "00000001" {
		t.Fatalf("bios crc = %q", bios.ROMs[0].CRC32)
	}
}

func TestParseMAME(t *testing.T) {
	t.Parallel()
	files, err := Parse(strings.NewReader(mameXML), "mame.xml")
	if err != nil {
		t.Fatal(err)
	}
	df := files[0]
	if df.Header.Format != FormatMAME || df.Header.Version != "0.261 (mame0261)" {
		t.Fatalf("header = %+v", df.Header)
	}
	if df.Header.SystemHint != "mame" {
		t.Fatalf("system hint = %q", df.Header.SystemHint)
	}
	parent, ok := df.Index().Game("puckman")
	if !ok {
		t.Fatal("missing puckman")
	}
	if parent.Kind != KindMachine || parent.Year != "1980" || parent.Manufacturer != "Namco" {
		t.Fatalf("parent = %+v", parent)
	}
	if len(parent.DeviceRefs) != 1 || parent.DeviceRefs[0] != "namco51" {
		t.Fatalf("device refs = %v", parent.DeviceRefs)
	}
	if parent.ROMs[0].CRC32 != "f36e88ab" || parent.ROMs[0].SHA1 != "813cecf44bf5464b1aed64b36f5047e4c79ba176" {
		t.Fatalf("rom = %+v", parent.ROMs[0])
	}

	clone, _ := df.Index().Game("pacman")
	if clone.CloneOf != "puckman" || clone.RomOf != "puckman" {
		t.Fatalf("clone = %+v", clone)
	}

	dev, _ := df.Index().Game("namco51")
	if !dev.IsDevice || dev.Runnable {
		t.Fatalf("device = %+v", dev)
	}

	bios, _ := df.Index().Game("neogeo")
	if !bios.IsBIOS || !bios.Runnable {
		t.Fatalf("bios = %+v", bios)
	}
	var nodump, baddump, disk ROM
	for _, rom := range bios.ROMs {
		switch rom.Name {
		case "nodump.bin":
			nodump = rom
		case "bad.bin":
			baddump = rom
		case "cdrom.chd":
			disk = rom
		}
	}
	if nodump.Status != StatusNodump || nodump.CRC32 != "" {
		t.Fatalf("nodump = %+v", nodump)
	}
	if baddump.Status != StatusBaddump {
		t.Fatalf("baddump = %+v", baddump)
	}
	if !disk.Disk || disk.SHA1 != "cccccccccccccccccccccccccccccccccccccccc" {
		t.Fatalf("disk = %+v", disk)
	}

	hits := df.Index().LookupCRC32("f36e88ab")
	if len(hits) != 2 {
		t.Fatalf("shared crc hits = %d", len(hits))
	}
}

func TestParseMalformed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		data string
	}{
		{"xml", `<datafile><game name="x"><rom name="a" crc="zzzzzzzz" size="1"/></game></datafile>`},
		{"unclosed-xml", `<datafile><header><name>x</name></header>`},
		{"cmp-unclosed", "clrmamepro (\n\tname \"x\"\n"},
		{"cmp-unclosed-string", "clrmamepro (\n\tname \"x\n)\n"},
		{"unknown", "hello world"},
		{"empty", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(strings.NewReader(tc.data), tc.name); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestZipLoadAndBombLimits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	single := filepath.Join(dir, "nes.zip")
	writeZip(t, single, map[string][]byte{
		"Nintendo - NES.dat": []byte(logiqxDAT),
		"readme.txt":         []byte("ignore me"),
	})
	files, err := Load(single)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Member != "Nintendo - NES.dat" {
		t.Fatalf("zip files = %+v", files)
	}
	if files[0].Header.Author != "No-Intro" {
		t.Fatalf("header = %+v", files[0].Header)
	}
	if _, err := LoadFile(single); err != nil {
		t.Fatal(err)
	}

	multi := filepath.Join(dir, "multi.zip")
	writeZip(t, multi, map[string][]byte{
		"nes.dat":  []byte(logiqxDAT),
		"mame.xml": []byte(mameXML),
	})
	files, err = Load(multi)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("multi zip files = %d", len(files))
	}
	if _, err := LoadFile(multi); err == nil {
		t.Fatal("expected LoadFile to reject multi-DAT zip")
	}

	unsafe := filepath.Join(dir, "unsafe.zip")
	writeZip(t, unsafe, map[string][]byte{
		"../escape.dat": []byte(logiqxDAT),
	})
	if _, err := Load(unsafe); err == nil {
		t.Fatal("expected unsafe zip path error")
	}

	bomb := filepath.Join(dir, "bomb.zip")
	writeZip(t, bomb, map[string][]byte{
		"huge.dat": bytes.Repeat([]byte("A"), 2<<20),
	})
	if _, err := Load(bomb); err == nil {
		t.Fatal("expected zip bomb rejection")
	} else if !strings.Contains(err.Error(), "compression ratio") && !strings.Contains(err.Error(), "zip") {
		t.Fatalf("bomb error = %v", err)
	}

	nested := filepath.Join(dir, "nested.zip")
	inner := filepath.Join(dir, "inner.zip")
	writeZip(t, inner, map[string][]byte{"nes.dat": []byte(logiqxDAT)})
	innerBytes, err := os.ReadFile(inner)
	if err != nil {
		t.Fatal(err)
	}
	writeZip(t, nested, map[string][]byte{"inner.dat": innerBytes})
	if _, err := Load(nested); err == nil {
		t.Fatal("expected nested zip rejection")
	}
}

func TestLoadDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "nes.dat"), logiqxDAT)
	mustWrite(t, filepath.Join(dir, "md.dat"), clrMameProDAT)
	mustWrite(t, filepath.Join(dir, "notes.txt"), "not a dat")
	mustWrite(t, filepath.Join(dir, "broken.dat"), "this is not a dat")
	mustWrite(t, filepath.Join(dir, ".hidden.dat"), logiqxDAT)
	if err := os.Mkdir(filepath.Join(dir, "arcade"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "arcade", "mame.xml"), mameXML)
	writeZip(t, filepath.Join(dir, "pack.zip"), map[string][]byte{
		"inner.dat": []byte(logiqxDAT),
	})
	// Wrong extension, XML content: still ingested because detection is by content.
	mustWrite(t, filepath.Join(dir, "nointro.txt"), logiqxDAT)

	result, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Datafiles) != 5 {
		names := make([]string, 0, len(result.Datafiles))
		for _, df := range result.Datafiles {
			names = append(names, df.DisplayPath())
		}
		t.Fatalf("loaded %d datafiles: %v errors=%v skipped=%v", len(result.Datafiles), names, result.Errors, result.Skipped)
	}
	if len(result.Errors) != 1 {
		t.Fatalf("errors = %v", result.Errors)
	}
	if !strings.Contains(result.Errors[0].Error(), "broken.dat") {
		t.Fatalf("error = %v", result.Errors[0])
	}
	skipped := strings.Join(result.Skipped, "\n")
	if !strings.Contains(skipped, "notes.txt") || !strings.Contains(skipped, ".hidden.dat") {
		t.Fatalf("skipped = %v", result.Skipped)
	}

	found := FindDatafile(result.Datafiles, "Nintendo - Nintendo Entertainment System")
	if found == nil {
		t.Fatal("FindDatafile missed header name")
	}
	set := NewSet(result.Datafiles)
	if hits := set.LookupCRC32("a1b2c3d4"); len(hits) < 1 {
		t.Fatal("set crc lookup missed")
	}
}

func TestLoadFileAndMissingDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "nes.xml")
	mustWrite(t, path, logiqxDAT)
	df, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if df.Path != path || df.GameCount() != 3 {
		t.Fatalf("loaded %+v", df)
	}
	if _, err := LoadDir(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected missing dir error")
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("expected directory load error")
	}
}

func TestHashNormalizationHelpers(t *testing.T) {
	t.Parallel()
	got, err := canonicalHash("0xABC", 8)
	if err != nil || got != "00000abc" {
		t.Fatalf("crc = %q err=%v", got, err)
	}
	if _, err := canonicalHash("xyz", 8); err == nil {
		t.Fatal("expected invalid crc")
	}
	if _, err := canonicalHash("abcd", 32); err == nil {
		t.Fatal("expected short md5 error")
	}
	if parseBool("YES") != true || parseBool("no") {
		t.Fatal("parseBool")
	}
	if normalizeStatus("BadDump") != StatusBaddump || normalizeStatus("") != StatusGood {
		t.Fatal("status")
	}
}

func writeZip(t *testing.T, path string, members map[string][]byte) {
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

func mustWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}
