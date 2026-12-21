// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package header detects cartridge dump headers and audits them without
// stripping, rewriting, or otherwise modifying files. Hashing reuses Detect
// so headerless payload hashes and audit reports agree on the same skip.
package header

import (
	"fmt"
	"strings"
)

// Status is the overall outcome of one header audit.
type Status string

const (
	// StatusClean means a recognized header is present and checks passed.
	StatusClean Status = "clean"
	// StatusHeaderless means the dump has no copier or emulator header.
	StatusHeaderless Status = "headerless"
	// StatusFlagged means one or more issues were found.
	StatusFlagged Status = "flagged"
)

// Issue codes reported by AuditBytes.
const (
	IssueDirtyBytes       = "dirty_bytes"
	IssueSizeMismatch     = "size_mismatch"
	IssueChecksum         = "checksum"
	IssueByteOrder        = "byte_order"
	IssueTruncated        = "truncated"
	IssueUnknownByteOrder = "unknown_byte_order"
)

// Issue is one flagged header problem.
type Issue struct {
	Code    string
	Message string
}

func (i Issue) String() string {
	if i.Message == "" {
		return i.Code
	}
	return i.Code + ": " + i.Message
}

// Report is the structured audit of one dump. Audit never writes files.
type Report struct {
	Path    string
	Member  string
	System  string
	Format  string
	Status  Status
	Header  Header
	Mapping string
	Order   string
	Issues  []Issue
}

// DisplayPath is the filesystem path, plus the archive member when present.
func (r Report) DisplayPath() string {
	if r.Member == "" {
		return r.Path
	}
	return r.Path + "!" + r.Member
}

// Flagged reports whether any issue was recorded.
func (r Report) Flagged() bool {
	return len(r.Issues) > 0 || r.Status == StatusFlagged
}

func (r *Report) flag(code, message string) {
	r.Issues = append(r.Issues, Issue{Code: code, Message: message})
	r.Status = StatusFlagged
}

func (r *Report) finish() {
	if len(r.Issues) > 0 {
		r.Status = StatusFlagged
		return
	}
	if r.Header.Skip > 0 || r.Order != "" {
		if r.Status != StatusFlagged {
			r.Status = StatusClean
		}
		return
	}
	if r.Status == "" {
		r.Status = StatusHeaderless
	}
}

// AuditBytes inspects data as a named dump. name is used for extension
// hints. The returned report never implies that data was rewritten.
func AuditBytes(data []byte, name string) Report {
	rep := Report{Path: name}
	if len(data) == 0 {
		rep.Status = StatusHeaderless
		return rep
	}
	prefix := data
	if len(prefix) > PeekBytes {
		prefix = prefix[:PeekBytes]
	}
	size := int64(len(data))
	hdr := Detect(prefix, size, name)
	rep.Header = hdr

	switch {
	case isINES(data):
		auditNES(&rep, data)
	case fileExt(name) == ".nes" || fileExt(name) == ".unf" || fileExt(name) == ".unif":
		auditHeaderlessNES(&rep, data, name)
	case isFDSHeader(data) || fdsDiskMagic(data) || fileExt(name) == ".fds":
		auditFDS(&rep, data)
	case isA78(data) || fileExt(name) == ".a78":
		auditA78(&rep, data, name)
	case isLynx(data) || fileExt(name) == ".lnx" || fileExt(name) == ".lyx":
		auditLynx(&rep, data, name)
	case n64Order(data) != "" || isN64Ext(name):
		auditN64(&rep, data, name)
	case hdr.Format == "PCE" || hdr.Format == "MSG" || fileExt(name) == ".pce" || fileExt(name) == ".sgx":
		auditPCE(&rep, data, name)
	case hdr.Format == "SMC" || hdr.Format == "SWC" || isSNESExt(name) || looksLikeSNES(data):
		auditSNES(&rep, data, name)
	default:
		rep.Status = StatusHeaderless
		return rep
	}
	rep.finish()
	return rep
}

func isINES(data []byte) bool {
	return len(data) >= 4 && data[0] == 'N' && data[1] == 'E' && data[2] == 'S' && data[3] == 0x1a
}

func isFDSHeader(data []byte) bool {
	return len(data) >= 4 && data[0] == 'F' && data[1] == 'D' && data[2] == 'S' && data[3] == 0x1a
}

func isA78(data []byte) bool {
	return len(data) >= 10 && string(data[1:10]) == "ATARI7800"
}

func isLynx(data []byte) bool {
	return len(data) >= 4 && string(data[0:4]) == "LYNX"
}

func isN64Ext(name string) bool {
	switch fileExt(name) {
	case ".z64", ".v64", ".n64":
		return true
	}
	return false
}

func isSNESExt(name string) bool {
	switch fileExt(name) {
	case ".smc", ".sfc", ".swc", ".fig":
		return true
	}
	return false
}

func looksLikeSNES(data []byte) bool {
	_, _, ok := findSNESHeader(data)
	return ok
}

func knownSystemFile(name string, prefix []byte, size int64) bool {
	if isINES(prefix) || isFDSHeader(prefix) || isA78(prefix) || isLynx(prefix) || n64Order(prefix) != "" || fdsDiskMagic(prefix) {
		return true
	}
	switch fileExt(name) {
	case ".nes", ".fds", ".smc", ".sfc", ".swc", ".fig", ".a78", ".lnx", ".lyx", ".pce", ".sgx", ".z64", ".v64", ".n64":
		return true
	}
	hdr := Detect(prefix, size, name)
	return hdr.Skip > 0
}

func zeroBytes(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func printableTag(b []byte) string {
	var buf strings.Builder
	for _, v := range b {
		if v >= 32 && v < 127 {
			buf.WriteByte(v)
		}
	}
	return buf.String()
}

func sizeMismatch(declared, actual int64) string {
	return fmt.Sprintf("header describes %d payload bytes, file has %d", declared, actual)
}
