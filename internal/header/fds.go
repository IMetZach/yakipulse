// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import "fmt"

func auditFDS(rep *Report, data []byte) {
	rep.System = "fds"
	switch {
	case isFDSHeader(data):
		rep.Format = "fwNES"
		rep.Header = Header{Format: "FDS", Skip: fdsHeaderSize}
		if len(data) < fdsHeaderSize {
			rep.flag(IssueTruncated, "fwNES header is shorter than 16 bytes")
			return
		}
		if !zeroBytes(data[5:16]) {
			tag := printableTag(data[5:16])
			if tag != "" {
				rep.flag(IssueDirtyBytes, fmt.Sprintf("fwNES padding is not zero (%q)", tag))
			} else {
				rep.flag(IssueDirtyBytes, "fwNES padding bytes 5-15 are not zero")
			}
		}
		sides := int(data[4])
		payload := data[fdsHeaderSize:]
		if !fdsDiskMagic(payload) && len(payload) > 0 {
			rep.flag(IssueDirtyBytes, "fwNES payload does not start with an FDS disk info block")
		}
		checkFDSSides(rep, sides, len(payload))
	case fdsDiskMagic(data):
		rep.Format = ""
		rep.Header = Header{}
		rep.Status = StatusHeaderless
		if len(data)%fdsSideSize != 0 {
			rep.flag(IssueSizeMismatch, fmt.Sprintf("headerless FDS size %d is not a multiple of %d", len(data), fdsSideSize))
		}
	default:
		rep.Format = ""
		rep.Header = Header{}
		rep.flag(IssueTruncated, "FDS dump has neither an fwNES header nor a disk info block")
	}
}

func checkFDSSides(rep *Report, sides, payload int) {
	if payload%fdsSideSize != 0 {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("FDS payload %d is not a multiple of %d-byte sides", payload, fdsSideSize))
		return
	}
	got := 0
	if fdsSideSize > 0 {
		got = payload / fdsSideSize
	}
	if sides == 0 {
		if got == 0 {
			rep.flag(IssueSizeMismatch, "fwNES header reports 0 sides and the payload is empty")
		}
		return
	}
	if got != sides {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("fwNES header reports %d sides, payload has %d", sides, got))
	}
}
