// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import (
	"bytes"
	"fmt"
)

func auditNES(rep *Report, data []byte) {
	rep.System = "nes"
	if len(data) < inesHeaderSize {
		rep.Format = "iNES"
		rep.flag(IssueTruncated, "iNES header is shorter than 16 bytes")
		return
	}
	nes20 := data[7]&0x0c == 0x08
	if nes20 {
		rep.Format = "NES 2.0"
	} else {
		rep.Format = "iNES"
	}
	rep.Header = Detect(data[:min(len(data), PeekBytes)], int64(len(data)), rep.Path)

	trainer := 0
	if data[6]&0x04 != 0 {
		trainer = inesTrainer
	}
	if !nes20 {
		auditINESDirty(rep, data)
	}

	prg, chr, ok := nesROMSizes(data, nes20)
	if !ok {
		rep.flag(IssueSizeMismatch, "NES 2.0 PRG/CHR size encoding is invalid")
		return
	}
	need := int64(inesHeaderSize + trainer)
	payload := int64(len(data)) - need
	if payload < 0 {
		rep.flag(IssueTruncated, "file is shorter than the iNES header and trainer")
		return
	}
	declared := prg + chr
	if nes20 && data[14]&0x03 != 0 {
		if payload < declared {
			rep.flag(IssueSizeMismatch, sizeMismatch(declared, payload))
		}
		return
	}
	if payload != declared {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("PRG/CHR declare %d bytes, payload is %d", declared, payload))
	}
}

func auditINESDirty(rep *Report, data []byte) {
	tail := data[7:16]
	if zeroBytes(tail) {
		return
	}
	tag := printableTag(data[7:16])
	if bytes.Contains(data[7:16], []byte("DiskDude")) {
		rep.flag(IssueDirtyBytes, "iNES padding contains DiskDude!")
		return
	}
	if tag != "" {
		rep.flag(IssueDirtyBytes, fmt.Sprintf("iNES bytes 7-15 are not zero (%q)", tag))
		return
	}
	rep.flag(IssueDirtyBytes, "iNES bytes 7-15 are not zero")
}

func nesROMSizes(data []byte, nes20 bool) (prg, chr int64, ok bool) {
	if !nes20 {
		return int64(data[4]) * 16384, int64(data[5]) * 8192, true
	}
	prg, ok = nes20Size(data[4], data[9]&0x0f, 16384)
	if !ok {
		return 0, 0, false
	}
	chr, ok = nes20Size(data[5], data[9]>>4, 8192)
	return prg, chr, ok
}

func nes20Size(lsb, msb byte, unit int64) (int64, bool) {
	if msb != 0x0f {
		count := int64(msb)<<8 | int64(lsb)
		return count * unit, true
	}
	exponent := int((lsb >> 2) & 0x3f)
	multiplier := int64(lsb&0x03)*2 + 1
	if exponent >= 63 {
		return 0, false
	}
	return (int64(1) << exponent) * multiplier, true
}

func auditHeaderlessNES(rep *Report, data []byte, name string) {
	if fileExt(name) != ".nes" && fileExt(name) != ".unf" && fileExt(name) != ".unif" {
		return
	}
	rep.System = "nes"
	rep.Format = ""
	rep.Status = StatusHeaderless
	if len(data) == 0 {
		rep.flag(IssueTruncated, "empty NES dump")
	}
}
