// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package hash

import "github.com/IMetZach/yakipulse/internal/header"

const headerPeekBytes = header.PeekBytes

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
	h := header.Detect(prefix, size, name)
	return Header{Format: h.Format, Skip: h.Skip}
}
