// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import (
	"encoding/binary"
	"fmt"
)

const a78Footer = "ACTUAL CART DATA STARTS HERE"

func auditA78(rep *Report, data []byte, name string) {
	rep.System = "atari7800"
	if !isA78(data) {
		rep.Format = ""
		rep.Header = Header{}
		rep.Status = StatusHeaderless
		if fileExt(name) == ".a78" && len(data) == 0 {
			rep.flag(IssueTruncated, "empty Atari 7800 dump")
		}
		return
	}
	rep.Format = "A78"
	rep.Header = Header{Format: "A78", Skip: a78HeaderSize}
	if len(data) < a78HeaderSize {
		rep.flag(IssueTruncated, "A78 header is shorter than 128 bytes")
		return
	}
	if len(data) == a78HeaderSize {
		rep.flag(IssueTruncated, "A78 header is present without ROM data")
		return
	}
	if data[0] == 0 || data[0] > 4 {
		rep.flag(IssueDirtyBytes, fmt.Sprintf("A78 header version %d is outside 1-4", data[0]))
	}
	declared := int64(binary.BigEndian.Uint32(data[49:53]))
	payload := int64(len(data) - a78HeaderSize)
	if declared != 0 && declared != payload {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("A78 header declares %d ROM bytes, payload is %d", declared, payload))
	}
	footer := data[100:128]
	if !zeroBytes(footer) && string(footer) != a78Footer {
		tag := printableTag(footer)
		if tag != "" {
			rep.flag(IssueDirtyBytes, fmt.Sprintf("A78 footer is not %q (%q)", a78Footer, tag))
		} else {
			rep.flag(IssueDirtyBytes, "A78 footer bytes are neither empty nor the standard cart-data marker")
		}
	}
}

func auditLynx(rep *Report, data []byte, name string) {
	rep.System = "lynx"
	if !isLynx(data) {
		rep.Format = ""
		rep.Header = Header{}
		rep.Status = StatusHeaderless
		if (fileExt(name) == ".lnx" || fileExt(name) == ".lyx") && len(data) == 0 {
			rep.flag(IssueTruncated, "empty Atari Lynx dump")
		}
		return
	}
	rep.Format = "LNX"
	rep.Header = Header{Format: "LNX", Skip: lynxHeaderSize}
	if len(data) < lynxHeaderSize {
		rep.flag(IssueTruncated, "LYNX header is shorter than 64 bytes")
		return
	}
	if len(data) == lynxHeaderSize {
		rep.flag(IssueTruncated, "LYNX header is present without ROM data")
		return
	}
	version := binary.LittleEndian.Uint16(data[8:10])
	if version != 1 {
		rep.flag(IssueDirtyBytes, fmt.Sprintf("LYNX header version %d is not 1", version))
	}
	if !zeroBytes(data[0x3b:0x40]) {
		rep.flag(IssueDirtyBytes, "LYNX spare bytes 0x3B-0x3F are not zero")
	}
	page0 := binary.LittleEndian.Uint16(data[4:6])
	page1 := binary.LittleEndian.Uint16(data[6:8])
	if !validLynxPage(page0) || !validLynxPage(page1) {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("LYNX page size bank0=%d bank1=%d is not a supported size", page0, page1))
	}
	declared := int64(page0)*256 + int64(page1)*256
	payload := int64(len(data) - lynxHeaderSize)
	if declared > 0 && declared != payload {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("LYNX header declares %d ROM bytes, payload is %d", declared, payload))
	}
	rot := data[0x3a]
	if rot > 2 {
		rep.flag(IssueDirtyBytes, fmt.Sprintf("LYNX rotation %d is not 0, 1, or 2", rot))
	}
}

func validLynxPage(size uint16) bool {
	switch size {
	case 0, 0x100, 0x200, 0x400, 0x800:
		return true
	}
	return false
}
