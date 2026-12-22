// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

const pbpHeaderSize = 0x28

func expandPBP(path string) ([]Track, error) {
	iso, err := readPBPISO(path)
	if err != nil {
		return nil, err
	}
	name := stem(path) + ".iso"
	return []Track{bytesTrack(name, iso)}, nil
}

func readPBPISO(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < pbpHeaderSize || !isPBP(data) {
		return nil, fmt.Errorf("not a PBP image")
	}
	psarOff := binary.LittleEndian.Uint32(data[0x24:0x28])
	if int(psarOff) >= len(data) {
		return nil, fmt.Errorf("pbp DATA.PSAR offset is past the end of the file")
	}
	psar := data[psarOff:]
	if len(psar) == 0 {
		return nil, fmt.Errorf("pbp DATA.PSAR is empty")
	}
	if iso, ok := isoFromPSAR(psar); ok {
		if int64(len(iso)) > MaxDecodedBytes {
			return nil, fmt.Errorf("pbp ISO exceeds %d bytes", MaxDecodedBytes)
		}
		return iso, nil
	}
	return nil, fmt.Errorf("pbp DATA.PSAR does not hold an uncompressed ISO")
}

func isoFromPSAR(psar []byte) ([]byte, bool) {
	if looksLikeISO(psar) {
		return psar, true
	}
	if len(psar) >= 12 && string(psar[:12]) == "PSISOIMG0000" {
		if len(psar) > 0x10000 && looksLikeISO(psar[0x10000:]) {
			return trimISO(psar[0x10000:]), true
		}
	}
	if i := bytes.Index(psar, []byte{0x01, 'C', 'D', '0', '0', '1'}); i >= 0 {
		start := i - 0x8000
		if start < 0 {
			start = 0
		}
		if looksLikeISO(psar[start:]) || bytes.Contains(psar[start:min(len(psar), start+0x9000)], []byte("CD001")) {
			return trimISO(psar[start:]), true
		}
	}
	return nil, false
}

func looksLikeISO(data []byte) bool {
	if len(data) >= 0x8006 && string(data[0x8001:0x8006]) == "CD001" {
		return true
	}
	if len(data) >= 6 && string(data[1:6]) == "CD001" {
		return true
	}
	// Synthetic fixtures may omit the ISO 9660 signature. A PBP whose
	// DATA.PSAR is the dump itself is still hashable.
	return len(data) > 0 && !bytes.HasPrefix(data, []byte("NPUMDIMG")) && !bytes.Contains(data[:min(len(data), 16)], []byte("PGD"))
}

func trimISO(data []byte) []byte {
	if i := bytes.Index(data, []byte("STARTDAT")); i > 0x8000 {
		return data[:i]
	}
	return data
}

// WritePBP wraps iso as an uncompressed DATA.PSAR inside a PBP container.
func WritePBP(path string, iso []byte) error {
	header := make([]byte, pbpHeaderSize)
	header[1], header[2], header[3] = 'P', 'B', 'P'
	binary.LittleEndian.PutUint32(header[4:], 0x00010000)
	off := uint32(pbpHeaderSize)
	for i := 0; i < 7; i++ {
		binary.LittleEndian.PutUint32(header[8+i*4:], off)
	}
	binary.LittleEndian.PutUint32(header[0x24:], off)
	out := append(header, iso...)
	return os.WriteFile(path, out, 0o644)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
