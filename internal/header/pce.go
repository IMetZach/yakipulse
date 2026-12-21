// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import "fmt"

func auditPCE(rep *Report, data []byte, name string) {
	rep.System = "pcengine"
	if fileExt(name) == ".sgx" {
		rep.System = "supergrafx"
	}
	hdr := Detect(data[:min(len(data), PeekBytes)], int64(len(data)), name)
	payload := data
	if hdr.Skip == copierHeader && (hdr.Format == "PCE" || hdr.Format == "MSG") {
		rep.Header = hdr
		rep.Format = hdr.Format
		payload = data[copierHeader:]
	} else if len(data) > copierHeader && len(data)%8192 == 512 && (fileExt(name) == ".pce" || fileExt(name) == ".sgx") {
		rep.Header = Header{Format: "PCE", Skip: copierHeader}
		rep.Format = "PCE"
		payload = data[copierHeader:]
	} else {
		rep.Header = Header{}
		rep.Format = ""
		rep.Status = StatusHeaderless
	}
	if len(payload) == 0 {
		rep.flag(IssueTruncated, "PC Engine dump has no ROM payload")
		return
	}
	if len(payload)%8192 != 0 {
		rep.flag(IssueSizeMismatch, fmt.Sprintf("PC Engine payload %d is not a multiple of 8192-byte banks", len(payload)))
	}
}
