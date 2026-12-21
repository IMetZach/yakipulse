// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package hash

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashFileDigests(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "plain.bin")
	data := []byte("hello")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	item, err := HashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := digestOf(data)
	if item.Digest != want {
		t.Fatalf("digest = %+v want %+v", item.Digest, want)
	}
	if item.Payload != want {
		t.Fatalf("payload = %+v", item.Payload)
	}
	if item.Header.Skip != 0 {
		t.Fatalf("header = %+v", item.Header)
	}
}

func TestHeaderlessPayloadHashes(t *testing.T) {
	t.Parallel()

	nesPayload := []byte("PRGCHRDATA123456")
	ines := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, nesPayload...)
	nes2 := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0x08, 0, 0, 0, 0, 0, 0, 0, 0}, nesPayload...)
	dirty := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0xff, 0x00, 9, 9, 9, 9, 9, 9, 9, 9}, nesPayload...)
	trainerPayload := []byte("TRAINERLESSROM!!")
	trainer := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0x04, 0, 0, 0, 0, 0, 0, 0, 0, 0}, bytes.Repeat([]byte{0x11}, 512)...)
	trainer = append(trainer, trainerPayload...)

	fdsPayload := bytes.Repeat([]byte{0x01}, 32)
	fds := append([]byte{'F', 'D', 'S', 0x1a, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, fdsPayload...)

	a78Payload := []byte("ATARI7800-ROM-BODY")
	a78 := append(append([]byte{1}, []byte("ATARI7800")...), bytes.Repeat([]byte{0}, 118)...)
	a78 = append(a78, a78Payload...)

	lnxPayload := []byte("LYNX-ROM-BODY")
	lnx := append([]byte("LYNX"), bytes.Repeat([]byte{0}, 60)...)
	lnx = append(lnx, lnxPayload...)

	snesPayload := bytes.Repeat([]byte{0x42}, 1024)
	smc := append(bytes.Repeat([]byte{0x00}, 512), snesPayload...)
	swcHeader := bytes.Repeat([]byte{0x00}, 512)
	swcHeader[8], swcHeader[9] = 0xaa, 0xbb
	swc := append(swcHeader, snesPayload...)

	pcePayload := bytes.Repeat([]byte{0x24}, 1024)
	pce := append(bytes.Repeat([]byte{0x00}, 512), pcePayload...)

	cases := []struct {
		name    string
		file    string
		data    []byte
		payload []byte
		format  string
		skip    int
	}{
		{"ines", "game.nes", ines, nesPayload, "iNES", 16},
		{"nes2", "game.nes", nes2, nesPayload, "NES 2.0", 16},
		{"dirty-ines", "game.nes", dirty, nesPayload, "iNES", 16},
		{"trainer", "game.nes", trainer, trainerPayload, "iNES", 528},
		{"headerless-nes", "game.nes", nesPayload, nesPayload, "", 0},
		{"fds", "disk.fds", fds, fdsPayload, "FDS", 16},
		{"a78", "game.a78", a78, a78Payload, "A78", 128},
		{"lnx", "game.lnx", lnx, lnxPayload, "LNX", 64},
		{"smc", "game.smc", smc, snesPayload, "SMC", 512},
		{"swc-ext", "game.swc", swc, snesPayload, "SWC", 512},
		{"swc-magic", "game.bin", swc, snesPayload, "SWC", 512},
		{"pce", "game.pce", pce, pcePayload, "PCE", 512},
		{"headerless-snes", "game.sfc", snesPayload, snesPayload, "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item := HashBytes(tc.data, tc.file)
			if item.Digest != digestOf(tc.data) {
				t.Fatalf("full digest = %+v", item.Digest)
			}
			if item.Payload != digestOf(tc.payload) {
				t.Fatalf("payload = %+v want %+v", item.Payload, digestOf(tc.payload))
			}
			if item.Header.Format != tc.format || item.Header.Skip != tc.skip {
				t.Fatalf("header = %+v want %s/%d", item.Header, tc.format, tc.skip)
			}
		})
	}
}

func TestHashDoesNotModifyFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "game.nes")
	data := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("PAYLOAD")...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := HashFile(path); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("HashFile modified the ROM")
	}
}

func TestScanDirectoryTraversal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "nes", "game.bin"), "plain-rom")
	mustWrite(t, filepath.Join(root, ".hidden", "skip.bin"), "nope")
	mustWrite(t, filepath.Join(root, ".dotfile"), "nope")
	mustWrite(t, filepath.Join(root, "notes.txt"), "sidecar")

	result, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("errors = %v", result.Errors)
	}
	got := map[string]string{}
	for _, item := range result.Items {
		got[filepath.Base(item.Path)] = item.Digest.CRC32
	}
	if _, ok := got["game.bin"]; !ok {
		t.Fatalf("missing game.bin in %+v", result.Items)
	}
	if _, ok := got["notes.txt"]; !ok {
		t.Fatalf("missing notes.txt in %+v", result.Items)
	}
	if _, ok := got["skip.bin"]; ok {
		t.Fatal("hashed file inside hidden directory")
	}
	if _, ok := got[".dotfile"]; ok {
		t.Fatal("hashed hidden file")
	}
	if len(result.Skipped) < 1 {
		t.Fatalf("expected skipped hidden paths, got %v", result.Skipped)
	}
}

func TestZipMemberHashing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	payload := []byte("PRGCHRDATA123456")
	headered := append([]byte{'N', 'E', 'S', 0x1a, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	archive := filepath.Join(dir, "set.zip")
	writeZip(t, archive, map[string][]byte{
		"game.nes":    headered,
		"docs/readme": []byte("hello"),
		"folder/":     nil,
	})

	items, err := HashArchive(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	byMember := map[string]Item{}
	for _, item := range items {
		byMember[item.Member] = item
	}
	nes := byMember["game.nes"]
	if nes.Digest != digestOf(headered) {
		t.Fatalf("zip full = %+v", nes.Digest)
	}
	if nes.Payload != digestOf(payload) {
		t.Fatalf("zip payload = %+v", nes.Payload)
	}
	if nes.Header.Format != "iNES" {
		t.Fatalf("header = %+v", nes.Header)
	}
	if byMember["docs/readme"].Digest != digestOf([]byte("hello")) {
		t.Fatalf("readme = %+v", byMember["docs/readme"])
	}
}

func Test7zMemberHashing(t *testing.T) {
	t.Parallel()
	archive := filepath.Join("testdata", "sample.7z")
	items, err := HashArchive(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	byMember := map[string]Item{}
	for _, item := range items {
		byMember[item.Member] = item
	}
	if byMember["game.nes"].Digest != digestOf([]byte("nes-payload-bytes")) {
		t.Fatalf("game.nes = %+v", byMember["game.nes"])
	}
	headered := byMember["headered.nes"]
	payload := []byte("PRGCHRDATA123456")
	if headered.Payload != digestOf(payload) {
		t.Fatalf("headered payload = %+v", headered.Payload)
	}
	if headered.Header.Format != "iNES" || headered.Header.Skip != 16 {
		t.Fatalf("header = %+v", headered.Header)
	}
	if byMember["readme.txt"].Digest != digestOf([]byte("second-member")) {
		t.Fatalf("readme = %+v", byMember["readme.txt"])
	}
}

func TestArchiveSafetyGuards(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	unsafe := filepath.Join(dir, "unsafe.zip")
	writeZip(t, unsafe, map[string][]byte{
		"../escape.nes": []byte("nope"),
	})
	if _, err := HashArchive(unsafe); err == nil {
		t.Fatal("expected unsafe zip path error")
	} else if !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("unsafe error = %v", err)
	}

	bomb := filepath.Join(dir, "bomb.zip")
	writeZip(t, bomb, map[string][]byte{
		"huge.bin": bytes.Repeat([]byte("A"), 2<<20),
	})
	if _, err := HashArchive(bomb); err == nil {
		t.Fatal("expected zip bomb rejection")
	} else if !strings.Contains(err.Error(), "compression ratio") && !strings.Contains(err.Error(), "limit") {
		t.Fatalf("bomb error = %v", err)
	}

	if _, err := HashArchive(filepath.Join("testdata", "bomb.7z")); err == nil {
		t.Fatal("expected 7z bomb rejection")
	} else if !strings.Contains(err.Error(), "compression ratio") && !strings.Contains(err.Error(), "limit") {
		t.Fatalf("7z bomb error = %v", err)
	}

	corruptZip := filepath.Join(dir, "corrupt.zip")
	if err := os.WriteFile(corruptZip, []byte("PK\x03\x04not-a-zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := HashArchive(corruptZip); err == nil {
		t.Fatal("expected corrupt zip error")
	} else if !strings.Contains(strings.ToLower(err.Error()), "corrupt") && !strings.Contains(err.Error(), "zip") {
		t.Fatalf("corrupt zip error = %v", err)
	}

	corrupt7z := filepath.Join(dir, "corrupt.7z")
	if err := os.WriteFile(corrupt7z, []byte{0x37, 0x7a, 0xbc, 0xaf, 0x27, 0x1c, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := HashArchive(corrupt7z); err == nil {
		t.Fatal("expected corrupt 7z error")
	} else if !strings.Contains(strings.ToLower(err.Error()), "corrupt") && !strings.Contains(err.Error(), "7z") {
		t.Fatalf("corrupt 7z error = %v", err)
	}

	protected := filepath.Join(dir, "secret.zip")
	writeEncryptedFlagZip(t, protected, "game.nes", []byte("secret-rom"))
	if _, err := HashArchive(protected); err == nil {
		t.Fatal("expected password-protected zip error")
	} else if !strings.Contains(err.Error(), "password-protected") {
		t.Fatalf("zip password error = %v", err)
	}

	if _, err := HashArchive(filepath.Join("testdata", "encrypted.7z")); err == nil {
		t.Fatal("expected password-protected 7z error")
	} else if !strings.Contains(err.Error(), "password-protected") {
		t.Fatalf("encrypted 7z error = %v", err)
	}

	if _, err := HashArchive(filepath.Join("testdata", "dataenc.7z")); err == nil {
		t.Fatal("expected password-protected data 7z error")
	} else if !strings.Contains(err.Error(), "password-protected") && !strings.Contains(err.Error(), "corrupt") {
		t.Fatalf("data encrypted 7z error = %v", err)
	}
}

func TestScanHashesZipAndLooseFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "loose.bin"), "loose")
	writeZip(t, filepath.Join(root, "pack.zip"), map[string][]byte{
		"inner.bin": []byte("zipped"),
	})
	result, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("errors = %v", result.Errors)
	}
	if len(result.Items) != 2 {
		t.Fatalf("items = %+v", result.Items)
	}
}

func TestSafeMemberName(t *testing.T) {
	t.Parallel()
	if _, err := safeMemberName("../escape.nes"); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := safeMemberName("/abs.nes"); err == nil {
		t.Fatal("expected absolute path rejection")
	}
	got, err := safeMemberName("folder\\game.nes")
	if err != nil || got != "folder/game.nes" {
		t.Fatalf("clean = %q err=%v", got, err)
	}
}

func digestOf(data []byte) Digest {
	sum := md5.Sum(data)
	sha := sha1.Sum(data)
	return Digest{
		Size:  int64(len(data)),
		CRC32: fmt.Sprintf("%08x", crc32.ChecksumIEEE(data)),
		MD5:   hex.EncodeToString(sum[:]),
		SHA1:  hex.EncodeToString(sha[:]),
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

func writeEncryptedFlagZip(t *testing.T, path, name string, data []byte) {
	t.Helper()
	writeZip(t, path, map[string][]byte{name: data})
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Set the encryption bit on the first local and central headers.
	if len(raw) < 10 || string(raw[:4]) != "PK\x03\x04" {
		t.Fatal("expected local zip header")
	}
	raw[6] |= 0x1
	idx := bytes.Index(raw, []byte("PK\x01\x02"))
	if idx < 0 || idx+10 > len(raw) {
		t.Fatal("expected central zip header")
	}
	raw[idx+8] |= 0x1
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}
