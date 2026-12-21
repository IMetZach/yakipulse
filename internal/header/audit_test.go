// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditNESCleanAndDirty(t *testing.T) {
	t.Parallel()
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	rep := AuditBytes(clean, "game.nes")
	if rep.Status != StatusClean || rep.Format != "iNES" || len(rep.Issues) != 0 {
		t.Fatalf("clean iNES = %+v", rep)
	}

	nes2 := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0x08, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	rep = AuditBytes(nes2, "game.nes")
	if rep.Status != StatusClean || rep.Format != "NES 2.0" {
		t.Fatalf("clean NES 2.0 = %+v", rep)
	}

	dirty := append([]byte(nil), clean...)
	copy(dirty[7:], []byte("DiskDude!"))
	rep = AuditBytes(dirty, "game.nes")
	if rep.Status != StatusFlagged || !hasIssue(rep, IssueDirtyBytes) {
		t.Fatalf("DiskDude = %+v", rep)
	}
	if !strings.Contains(rep.Issues[0].Message, "DiskDude") {
		t.Fatalf("dirty message = %+v", rep.Issues)
	}

	mismatch := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	rep = AuditBytes(mismatch, "game.nes")
	if rep.Status != StatusFlagged || !hasIssue(rep, IssueSizeMismatch) {
		t.Fatalf("PRG mismatch = %+v", rep)
	}

	headerless := AuditBytes(payload, "game.nes")
	if headerless.Status != StatusHeaderless || headerless.System != "nes" {
		t.Fatalf("headerless NES = %+v", headerless)
	}
}

func TestAuditNESTrainerAndTruncated(t *testing.T) {
	t.Parallel()
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	trainer := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0x04, 0, 0, 0, 0, 0, 0, 0, 0, 0}, bytes.Repeat([]byte{0x33}, 512)...)
	trainer = append(trainer, payload...)
	rep := AuditBytes(trainer, "game.nes")
	if rep.Status != StatusClean || rep.Header.Skip != 528 {
		t.Fatalf("trainer = %+v", rep)
	}

	short := []byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0}
	rep = AuditBytes(short, "game.nes")
	if !hasIssue(rep, IssueTruncated) {
		t.Fatalf("truncated = %+v", rep)
	}
}

func TestAuditFDSHeaderAndHeaderless(t *testing.T) {
	t.Parallel()
	side := fdsSide(1)
	headered := append([]byte{'F', 'D', 'S', 0x1a, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, side...)
	rep := AuditBytes(headered, "disk.fds")
	if rep.Status != StatusClean || rep.Format != "fwNES" || rep.Header.Skip != 16 {
		t.Fatalf("fwNES clean = %+v", rep)
	}

	dirty := append([]byte(nil), headered...)
	dirty[5] = 'X'
	rep = AuditBytes(dirty, "disk.fds")
	if !hasIssue(rep, IssueDirtyBytes) {
		t.Fatalf("fwNES dirty = %+v", rep)
	}

	badSides := append([]byte{'F', 'D', 'S', 0x1a, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, side...)
	rep = AuditBytes(badSides, "disk.fds")
	if !hasIssue(rep, IssueSizeMismatch) {
		t.Fatalf("side mismatch = %+v", rep)
	}

	rep = AuditBytes(side, "disk.fds")
	if rep.Status != StatusHeaderless || rep.System != "fds" {
		t.Fatalf("headerless FDS = %+v", rep)
	}

	rep = AuditBytes(side[:100], "disk.fds")
	if !hasIssue(rep, IssueSizeMismatch) && !hasIssue(rep, IssueTruncated) {
		t.Fatalf("short FDS = %+v", rep)
	}
}

func TestAuditSNESChecksumAndCopier(t *testing.T) {
	t.Parallel()
	lorom := makeSNES("LoROM", 0x8000, 0x7fc0, 0x20)
	rep := AuditBytes(lorom, "game.sfc")
	if rep.Status != StatusHeaderless || rep.Mapping != "LoROM" {
		t.Fatalf("headerless LoROM = %+v issues=%v", rep, rep.Issues)
	}

	headered := append(bytes.Repeat([]byte{0}, 512), lorom...)
	rep = AuditBytes(headered, "game.smc")
	if rep.Status != StatusClean || rep.Format != "SMC" || rep.Mapping != "LoROM" || rep.Header.Skip != 512 {
		t.Fatalf("SMC LoROM = %+v issues=%v", rep, rep.Issues)
	}

	swcHeader := bytes.Repeat([]byte{0}, 512)
	swcHeader[8], swcHeader[9] = 0xaa, 0xbb
	swc := append(swcHeader, lorom...)
	rep = AuditBytes(swc, "game.swc")
	if rep.Status != StatusClean || rep.Format != "SWC" {
		t.Fatalf("SWC = %+v issues=%v", rep, rep.Issues)
	}

	bad := append([]byte(nil), lorom...)
	bad[0x7fdc] ^= 0xff
	rep = AuditBytes(bad, "game.sfc")
	if !hasIssue(rep, IssueChecksum) {
		t.Fatalf("bad complement = %+v", rep)
	}

	hirom := makeSNES("HiROM", 0x10000, 0xffc0, 0x21)
	rep = AuditBytes(hirom, "game.sfc")
	if rep.Mapping != "HiROM" || (rep.Status != StatusHeaderless && rep.Status != StatusClean) {
		t.Fatalf("HiROM = %+v issues=%v", rep, rep.Issues)
	}

	ex := makeSNES("ExHiROM", 0x410000, 0x40ffc0, 0x25)
	rep = AuditBytes(ex, "game.sfc")
	if rep.Mapping != "ExHiROM" {
		t.Fatalf("ExHiROM = %+v issues=%v", rep, rep.Issues)
	}

	broken := append([]byte(nil), hirom...)
	broken[0xffde] ^= 0x01
	rep = AuditBytes(broken, "game.sfc")
	if !hasIssue(rep, IssueChecksum) {
		t.Fatalf("HiROM checksum = %+v", rep)
	}
}

func TestAuditAtariHeaders(t *testing.T) {
	t.Parallel()
	rom := bytes.Repeat([]byte{0x78}, 4096)
	a78 := makeA78(rom)
	rep := AuditBytes(a78, "game.a78")
	if rep.Status != StatusClean || rep.Format != "A78" || rep.Header.Skip != 128 {
		t.Fatalf("clean A78 = %+v issues=%v", rep, rep.Issues)
	}

	badSize := append([]byte(nil), a78...)
	binary.BigEndian.PutUint32(badSize[49:53], 99)
	rep = AuditBytes(badSize, "game.a78")
	if !hasIssue(rep, IssueSizeMismatch) {
		t.Fatalf("A78 size = %+v", rep)
	}

	dirty := append([]byte(nil), a78...)
	copy(dirty[100:], []byte("NOT THE STANDARD FOOTER TEXT!!!!"))
	rep = AuditBytes(dirty, "game.a78")
	if !hasIssue(rep, IssueDirtyBytes) {
		t.Fatalf("A78 footer = %+v", rep)
	}

	rep = AuditBytes(rom, "game.a78")
	if rep.Status != StatusHeaderless {
		t.Fatalf("headerless 7800 = %+v", rep)
	}

	lnxPayload := bytes.Repeat([]byte{0x11}, 0x100*256)
	lnx := makeLNX(lnxPayload, 0x100, 0)
	rep = AuditBytes(lnx, "game.lnx")
	if rep.Status != StatusClean || rep.Format != "LNX" || rep.Header.Skip != 64 {
		t.Fatalf("clean LNX = %+v issues=%v", rep, rep.Issues)
	}

	badLNX := append([]byte(nil), lnx...)
	badLNX[0x3b] = 1
	rep = AuditBytes(badLNX, "game.lnx")
	if !hasIssue(rep, IssueDirtyBytes) {
		t.Fatalf("LNX spare = %+v", rep)
	}

	shortLNX := append([]byte(nil), lnx...)
	binary.LittleEndian.PutUint16(shortLNX[4:6], 0x200)
	rep = AuditBytes(shortLNX, "game.lnx")
	if !hasIssue(rep, IssueSizeMismatch) {
		t.Fatalf("LNX size = %+v", rep)
	}

	rep = AuditBytes(lnxPayload, "game.lnx")
	if rep.Status != StatusHeaderless {
		t.Fatalf("headerless Lynx = %+v", rep)
	}
}

func TestAuditPCEAndN64(t *testing.T) {
	t.Parallel()
	payload := bytes.Repeat([]byte{0x24}, 8192)
	rep := AuditBytes(payload, "game.pce")
	if rep.Status != StatusHeaderless || rep.System != "pcengine" {
		t.Fatalf("headerless PCE = %+v issues=%v", rep, rep.Issues)
	}

	headered := append(bytes.Repeat([]byte{0}, 512), payload...)
	rep = AuditBytes(headered, "game.pce")
	if rep.Status != StatusClean || rep.Format != "PCE" || rep.Header.Skip != 512 {
		t.Fatalf("PCE copier = %+v issues=%v", rep, rep.Issues)
	}

	odd := append([]byte(nil), payload[:8000]...)
	rep = AuditBytes(odd, "game.pce")
	if !hasIssue(rep, IssueSizeMismatch) {
		t.Fatalf("PCE size = %+v", rep)
	}

	z64 := makeN64(0x80, 0x37, 0x12, 0x40)
	rep = AuditBytes(z64, "game.z64")
	if rep.Status != StatusClean || rep.Order != "z64" {
		t.Fatalf("z64 = %+v issues=%v", rep, rep.Issues)
	}

	v64 := makeN64(0x37, 0x80, 0x40, 0x12)
	rep = AuditBytes(v64, "game.v64")
	if !hasIssue(rep, IssueByteOrder) || rep.Order != "v64" {
		t.Fatalf("v64 = %+v", rep)
	}

	n64 := makeN64(0x40, 0x12, 0x37, 0x80)
	rep = AuditBytes(n64, "game.n64")
	if !hasIssue(rep, IssueByteOrder) || rep.Order != "n64" {
		t.Fatalf("n64 = %+v", rep)
	}

	mismatch := AuditBytes(v64, "game.z64")
	if !hasIssue(mismatch, IssueByteOrder) {
		t.Fatalf("ext mismatch = %+v", mismatch)
	}

	unknown := AuditBytes(bytes.Repeat([]byte{0x11}, 64), "game.z64")
	if !hasIssue(unknown, IssueUnknownByteOrder) {
		t.Fatalf("unknown n64 = %+v", unknown)
	}
}

func TestAuditDoesNotModifyFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "game.nes")
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	data := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(data[7:], []byte("DiskDude!"))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := AuditPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reports) != 1 || result.Reports[0].Status != StatusFlagged {
		t.Fatalf("reports = %+v", result.Reports)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("AuditPath modified the ROM")
	}
}

func TestAuditScanZipAndDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	if err := os.WriteFile(filepath.Join(root, "clean.nes"), clean, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("sidecar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden", "skip.nes"), clean, 0o644); err != nil {
		t.Fatal(err)
	}
	writeZip(t, filepath.Join(root, "pack.zip"), map[string][]byte{
		"inner.nes": clean,
		"readme":    []byte("hello"),
	})

	result, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("errors = %v", result.Errors)
	}
	if len(result.Reports) != 2 {
		t.Fatalf("reports = %+v", result.Reports)
	}
	cleanCount, _, flagged := result.Counts()
	if cleanCount != 2 || flagged != 0 {
		t.Fatalf("counts clean=%d flagged=%d reports=%+v", cleanCount, flagged, result.Reports)
	}
}

func TestAudit7zMember(t *testing.T) {
	t.Parallel()
	result, err := AuditPath(filepath.Join("..", "hash", "testdata", "sample.7z"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("errors = %v", result.Errors)
	}
	found := false
	for _, rep := range result.Reports {
		if rep.Member == "headered.nes" {
			found = true
			if rep.Format != "iNES" {
				t.Fatalf("7z headered = %+v", rep)
			}
		}
	}
	if !found {
		t.Fatalf("missing headered.nes in %+v", result.Reports)
	}
}

func TestAuditArchiveSafety(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	unsafe := filepath.Join(dir, "unsafe.zip")
	writeZip(t, unsafe, map[string][]byte{"../escape.nes": []byte("nope")})
	if _, err := AuditPath(unsafe); err != nil {
		t.Fatal(err)
	}
	result, err := AuditPath(unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) == 0 || !strings.Contains(result.Errors[0].Error(), "unsafe") {
		t.Fatalf("unsafe zip = %+v", result)
	}

	if _, err := AuditPath(filepath.Join("..", "hash", "testdata", "encrypted.7z")); err != nil {
		t.Fatal(err)
	}
	result, err = AuditPath(filepath.Join("..", "hash", "testdata", "encrypted.7z"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) == 0 || !strings.Contains(result.Errors[0].Error(), "password-protected") {
		t.Fatalf("encrypted 7z = %+v", result)
	}
}

func hasIssue(rep Report, code string) bool {
	for _, issue := range rep.Issues {
		if issue.Code == code {
			return true
		}
	}
	return false
}

func fdsSide(n int) []byte {
	side := make([]byte, fdsSideSize*n)
	side[0] = 0x01
	copy(side[1:], []byte("*NINTENDO-HVC*"))
	return side
}

func makeA78(rom []byte) []byte {
	hdr := make([]byte, 128)
	hdr[0] = 1
	copy(hdr[1:], []byte("ATARI7800"))
	binary.BigEndian.PutUint32(hdr[49:53], uint32(len(rom)))
	copy(hdr[100:], []byte(a78Footer))
	return append(hdr, rom...)
}

func makeLNX(rom []byte, page0, page1 uint16) []byte {
	hdr := make([]byte, 64)
	copy(hdr, []byte("LYNX"))
	binary.LittleEndian.PutUint16(hdr[4:6], page0)
	binary.LittleEndian.PutUint16(hdr[6:8], page1)
	binary.LittleEndian.PutUint16(hdr[8:10], 1)
	copy(hdr[10:], []byte("TEST CART"))
	return append(hdr, rom...)
}

func makeN64(b0, b1, b2, b3 byte) []byte {
	rom := make([]byte, 64)
	rom[0], rom[1], rom[2], rom[3] = b0, b1, b2, b3
	copy(rom[0x20:], []byte("TEST N64 TITLE     "))
	return rom
}

func makeSNES(mapping string, size, headerOff int, mapMode byte) []byte {
	rom := make([]byte, size)
	for i := range rom {
		rom[i] = byte(i)
	}
	copy(rom[headerOff:], []byte("YAKIPULSE TEST ROM   "))
	rom[headerOff+0x15] = mapMode
	rom[headerOff+0x16] = 0x00
	rom[headerOff+0x17] = 0x08
	rom[headerOff+0x19] = 0x01
	binary.LittleEndian.PutUint16(rom[headerOff+0x3c:], 0x8000)
	applySNESChecksum(rom, headerOff)
	_ = mapping
	return rom
}

func applySNESChecksum(rom []byte, headerOff int) {
	binary.LittleEndian.PutUint16(rom[headerOff+0x1c:], 0xffff)
	binary.LittleEndian.PutUint16(rom[headerOff+0x1e:], 0x0000)
	sum := uint16(snesMirroredSum(rom))
	binary.LittleEndian.PutUint16(rom[headerOff+0x1e:], sum)
	binary.LittleEndian.PutUint16(rom[headerOff+0x1c:], sum^0xffff)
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
		if len(data) > 0 {
			if _, err := w.Write(data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
