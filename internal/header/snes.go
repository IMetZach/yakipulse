// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import (
	"encoding/binary"
	"fmt"
)

const (
	snesLoROM   = 0x7fc0
	snesHiROM   = 0xffc0
	snesExHiROM = 0x40ffc0
)

type snesCandidate struct {
	mapping    string
	offset     int
	mapMode    byte
	checksum   uint16
	complement uint16
	score      int
}

func auditSNES(rep *Report, data []byte, name string) {
	rep.System = "snes"
	hdr := Detect(data[:min(len(data), PeekBytes)], int64(len(data)), name)
	payload := data
	if hdr.Skip == copierHeader && (hdr.Format == "SMC" || hdr.Format == "SWC") {
		rep.Header = hdr
		rep.Format = hdr.Format
		if len(data) < copierHeader {
			rep.flag(IssueTruncated, "SNES copier header is truncated")
			return
		}
		payload = data[copierHeader:]
	} else if int64(len(data)) > copierHeader && int64(len(data))%1024 == 512 && isSNESExt(name) {
		rep.Header = Header{Format: "SMC", Skip: copierHeader}
		rep.Format = "SMC"
		payload = data[copierHeader:]
	} else {
		rep.Header = Header{}
		rep.Format = ""
		rep.Status = StatusHeaderless
	}

	if len(payload) < snesLoROM+32 {
		rep.flag(IssueTruncated, "SNES payload is too small for a cartridge header")
		return
	}

	cand, ok := pickSNESHeader(payload)
	if !ok {
		rep.flag(IssueChecksum, "could not locate a LoROM, HiROM, or ExHiROM header")
		return
	}
	rep.Mapping = cand.mapping

	if cand.complement^cand.checksum != 0xffff {
		rep.flag(IssueChecksum, fmt.Sprintf("%s complement 0x%04x does not match checksum 0x%04x", cand.mapping, cand.complement, cand.checksum))
	}

	sum := snesChecksum(payload, cand.offset)
	if sum != cand.checksum {
		rep.flag(IssueChecksum, fmt.Sprintf("%s checksum 0x%04x does not match computed 0x%04x", cand.mapping, cand.checksum, sum))
	}

	if !mapModeMatches(cand.mapping, cand.mapMode) {
		rep.flag(IssueChecksum, fmt.Sprintf("%s map mode 0x%02x does not match the header location", cand.mapping, cand.mapMode))
	}
}

func findSNESHeader(data []byte) (string, int, bool) {
	payload := data
	if int64(len(data)) > copierHeader && int64(len(data))%1024 == 512 {
		payload = data[copierHeader:]
	}
	cand, ok := pickSNESHeader(payload)
	if !ok {
		return "", 0, false
	}
	return cand.mapping, cand.offset, cand.score >= 4
}

func pickSNESHeader(payload []byte) (snesCandidate, bool) {
	cands := []snesCandidate{
		readSNESCandidate(payload, "LoROM", snesLoROM),
		readSNESCandidate(payload, "HiROM", snesHiROM),
		readSNESCandidate(payload, "ExHiROM", snesExHiROM),
	}
	best := snesCandidate{score: -1}
	found := false
	for _, c := range cands {
		if c.score < 0 {
			continue
		}
		if !found || c.score > best.score {
			best = c
			found = true
		}
	}
	return best, found && best.score >= 2
}

func readSNESCandidate(payload []byte, mapping string, offset int) snesCandidate {
	c := snesCandidate{mapping: mapping, offset: offset, score: -1}
	if offset+32 > len(payload) {
		return c
	}
	h := payload[offset : offset+32]
	c.mapMode = h[0x15]
	c.complement = binary.LittleEndian.Uint16(h[0x1c:0x1e])
	c.checksum = binary.LittleEndian.Uint16(h[0x1e:0x20])
	score := 0
	if c.complement^c.checksum == 0xffff {
		score += 4
	}
	if mapModeMatches(mapping, c.mapMode) {
		score += 3
	}
	if asciiTitle(h[0:21]) {
		score += 1
	}
	if offset+0x3e <= len(payload) {
		reset := binary.LittleEndian.Uint16(payload[offset+0x3c : offset+0x3e])
		if reset >= 0x8000 {
			score += 1
		}
	}
	c.score = score
	return c
}

func mapModeMatches(mapping string, mode byte) bool {
	kind := mode & 0x0f
	switch mapping {
	case "LoROM":
		return kind == 0x0 || kind == 0x2 || kind == 0x3 || kind == 0xa
	case "HiROM":
		return kind == 0x1
	case "ExHiROM":
		return kind == 0x5
	}
	return false
}

func asciiTitle(title []byte) bool {
	printable := 0
	for _, b := range title {
		if b == 0 {
			continue
		}
		if b < 0x20 || b > 0x7e {
			return false
		}
		printable++
	}
	return printable >= 3
}

func snesChecksum(payload []byte, headerOff int) uint16 {
	if headerOff+0x20 > len(payload) {
		return 0
	}
	buf := make([]byte, len(payload))
	copy(buf, payload)
	binary.LittleEndian.PutUint16(buf[headerOff+0x1c:], 0xffff)
	binary.LittleEndian.PutUint16(buf[headerOff+0x1e:], 0x0000)
	return uint16(snesMirroredSum(buf))
}

func snesMirroredSum(data []byte) uint32 {
	n := len(data)
	if n == 0 {
		return 0
	}
	pow := 1
	for pow*2 <= n {
		pow *= 2
	}
	var sum uint32
	for i := 0; i < pow; i++ {
		sum += uint32(data[i])
	}
	rem := n - pow
	if rem == 0 {
		return sum
	}
	rpow := 1
	for rpow < rem {
		rpow *= 2
	}
	var rsum uint32
	for i := pow; i < n; i++ {
		rsum += uint32(data[i])
	}
	repeats := pow / rpow
	if repeats < 1 {
		repeats = 1
	}
	sum += rsum * uint32(repeats)
	return sum
}
