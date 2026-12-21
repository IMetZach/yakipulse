// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import "fmt"

func auditN64(rep *Report, data []byte, name string) {
	rep.System = "n64"
	rep.Header = Header{}
	order := n64Order(data)
	rep.Order = order
	rep.Format = order
	if len(data) < 4 {
		rep.flag(IssueTruncated, "N64 dump is shorter than the 4-byte byte-order magic")
		return
	}
	if order == "" {
		rep.flag(IssueUnknownByteOrder, "first four bytes are not a recognized N64 byte order")
		return
	}
	if len(data)%4 != 0 {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("N64 size %d is not a multiple of 4", len(data)))
	}
	if len(data) < n64HeaderSize {
		rep.flag(IssueTruncated, "N64 dump is shorter than the 64-byte cartridge header")
	}
	ext := fileExt(name)
	wantExt := map[string]string{"z64": ".z64", "v64": ".v64", "n64": ".n64"}[order]
	if isN64Ext(name) && ext != wantExt && !(ext == ".n64" && order == "z64") {
		// .n64 historically stored either native or byteswapped dumps; magic wins.
		if !(ext == ".n64") {
			rep.flag(IssueByteOrder, fmt.Sprintf("extension %s does not match %s magic", ext, order))
		}
	}
	switch order {
	case "z64":
		rep.Status = StatusClean
	case "v64":
		rep.flag(IssueByteOrder, "non-canonical N64 byte order v64 (byteswapped); canonical order is z64")
	case "n64":
		rep.flag(IssueByteOrder, "non-canonical N64 byte order n64 (little-endian); canonical order is z64")
	}
}
