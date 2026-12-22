// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package disc decodes Redump disc images so their raw tracks can be hashed
// against Redump DATs. Compressed containers (.chd, .rvz, .cso, .pbp) are
// expanded to the same bytes a cue/bin, GDI, or ISO dump would hold. Cue
// sheets are read with tolerant text rules. Dreamcast GD-ROM CHDs keep GDI
// track layout; cue/bin CHDs keep CD track layout. Source files are never
// rewritten.
//
// Decoders:
//   - .chd: github.com/lcmps/chdman-go (BSD-3-Clause). CD and DVD extraction
//     use that library. GD-ROM logical frames are read through its ReaderAt
//     and split with the CHGD track table.
//   - .rvz: github.com/bodgit/rvz (BSD-3-Clause) reconstructs the ISO.
//   - .cso and .pbp: decoded in this package with the Go standard library.
package disc

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	// MaxDecodedBytes caps one decoded track or ISO.
	MaxDecodedBytes int64 = 16 << 30

	sectorRaw = 2352
	frameCHD  = 2448
)

// Kind is a disc image container.
type Kind string

const (
	KindNone Kind = ""
	KindCHD  Kind = "chd"
	KindRVZ  Kind = "rvz"
	KindCSO  Kind = "cso"
	KindPBP  Kind = "pbp"
	KindCue  Kind = "cue"
	KindGDI  Kind = "gdi"
	KindISO  Kind = "iso"
)

// Track is one hashable payload decoded from a disc image.
type Track struct {
	Name string
	Size int64
	Open func() (io.ReadCloser, error)
}

// Detect reports the disc kind from magic bytes and the file name.
// Plain .iso, .cue, and .gdi files are named so callers can group sets.
// Cartridge dumps that happen to use .bin stay KindNone.
func Detect(path string, prefix []byte) Kind {
	if isCHD(prefix) {
		return KindCHD
	}
	if isRVZ(prefix) {
		return KindRVZ
	}
	if isCSO(prefix) {
		return KindCSO
	}
	if isPBP(prefix) {
		return KindPBP
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cue":
		return KindCue
	case ".gdi":
		return KindGDI
	case ".iso":
		return KindISO
	}
	return KindNone
}

// Container reports whether path is a compressed disc image whose bytes are
// not the Redump hash payload.
func Container(kind Kind) bool {
	switch kind {
	case KindCHD, KindRVZ, KindCSO, KindPBP:
		return true
	}
	return false
}

// Expand decodes a compressed container into hashable tracks. ISO, cue, and
// GDI files are not expanded; their referenced dumps are hashed as files.
func Expand(path string) (Kind, []Track, error) {
	f, err := os.Open(path)
	if err != nil {
		return KindNone, nil, err
	}
	prefix := make([]byte, 16)
	n, readErr := io.ReadFull(f, prefix)
	_ = f.Close()
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return KindNone, nil, readErr
	}
	kind := Detect(path, prefix[:n])
	if !Container(kind) {
		return kind, nil, nil
	}
	var tracks []Track
	switch kind {
	case KindCHD:
		tracks, err = expandCHD(path)
	case KindRVZ:
		tracks, err = expandRVZ(path)
	case KindCSO:
		tracks, err = expandCSO(path)
	case KindPBP:
		tracks, err = expandPBP(path)
	}
	if err != nil {
		return kind, nil, fmt.Errorf("%s: %w", kind, err)
	}
	return kind, tracks, nil
}

func isCHD(prefix []byte) bool {
	return len(prefix) >= 8 && string(prefix[:8]) == "MComprHD"
}

func isRVZ(prefix []byte) bool {
	return len(prefix) >= 4 && prefix[0] == 'R' && prefix[1] == 'V' && prefix[2] == 'Z' && prefix[3] == 0x01
}

func isCSO(prefix []byte) bool {
	return len(prefix) >= 4 && string(prefix[:4]) == "CISO"
}

func isPBP(prefix []byte) bool {
	return len(prefix) >= 4 && prefix[0] == 0x00 && prefix[1] == 'P' && prefix[2] == 'B' && prefix[3] == 'P'
}

func readAllTrack(t Track) ([]byte, error) {
	rc, err := t.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, MaxDecodedBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxDecodedBytes {
		return nil, fmt.Errorf("decoded track exceeds %d bytes", MaxDecodedBytes)
	}
	return data, nil
}

func bytesTrack(name string, data []byte) Track {
	payload := append([]byte(nil), data...)
	return Track{
		Name: name,
		Size: int64(len(payload)),
		Open: func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(payload)), nil
		},
	}
}
