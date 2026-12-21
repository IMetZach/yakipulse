// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package hash

import (
	"path"
	"strings"
)

const (
	headerPeekBytes = 512

	inesHeaderSize = 16
	inesTrainer    = 512
	fdsHeaderSize  = 16
	a78HeaderSize  = 128
	lynxHeaderSize = 64
	copierHeader   = 512
)

// Header describes a copier or emulator header that is skipped only while
// hashing. The file on disk is never modified.
type Header struct {
	Format string
	Skip   int
}

// DetectHeader reports a headerless-hash skip for common cartridge dumps.
// Detection uses magic bytes and, for copier headers without magic, the
// file size and extension. A missing header returns a zero Header.
func DetectHeader(prefix []byte, size int64, name string) Header {
	if h := detectMagicHeader(prefix, size); h.Skip > 0 {
		return h
	}
	return detectCopierHeader(prefix, size, name)
}

func detectMagicHeader(prefix []byte, size int64) Header {
	if size >= inesHeaderSize && len(prefix) >= 4 && prefix[0] == 'N' && prefix[1] == 'E' && prefix[2] == 'S' && prefix[3] == 0x1a {
		skip := inesHeaderSize
		format := "iNES"
		if len(prefix) >= 8 && prefix[7]&0x0c == 0x08 {
			format = "NES 2.0"
		}
		if len(prefix) >= 7 && prefix[6]&0x04 != 0 && size >= int64(inesHeaderSize+inesTrainer) {
			skip += inesTrainer
		}
		if size > int64(skip) {
			return Header{Format: format, Skip: skip}
		}
		return Header{}
	}
	if size >= fdsHeaderSize && len(prefix) >= 4 && prefix[0] == 'F' && prefix[1] == 'D' && prefix[2] == 'S' && prefix[3] == 0x1a {
		if size > fdsHeaderSize {
			return Header{Format: "FDS", Skip: fdsHeaderSize}
		}
		return Header{}
	}
	if size >= a78HeaderSize && len(prefix) >= 10 && string(prefix[1:10]) == "ATARI7800" {
		if size > a78HeaderSize {
			return Header{Format: "A78", Skip: a78HeaderSize}
		}
		return Header{}
	}
	if size >= lynxHeaderSize && len(prefix) >= 4 && string(prefix[0:4]) == "LYNX" {
		if size > lynxHeaderSize {
			return Header{Format: "LNX", Skip: lynxHeaderSize}
		}
		return Header{}
	}
	return Header{}
}

func detectCopierHeader(prefix []byte, size int64, name string) Header {
	if size <= copierHeader || size%1024 != 512 {
		return Header{}
	}
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(name, "\\", "/")))
	switch ext {
	case ".smc", ".sfc", ".fig":
		return Header{Format: "SMC", Skip: copierHeader}
	case ".swc":
		return Header{Format: "SWC", Skip: copierHeader}
	case ".pce", ".sgx":
		return Header{Format: "PCE", Skip: copierHeader}
	case ".msg":
		return Header{Format: "MSG", Skip: copierHeader}
	}
	if len(prefix) >= 10 && prefix[8] == 0xaa && prefix[9] == 0xbb {
		return Header{Format: "SWC", Skip: copierHeader}
	}
	return Header{}
}
