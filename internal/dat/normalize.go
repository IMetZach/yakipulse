// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

func normalizeROM(rom *ROM) {
	rom.CRC32 = normalizeHash(rom.CRC32, 8)
	rom.MD5 = normalizeHash(rom.MD5, 32)
	rom.SHA1 = normalizeHash(rom.SHA1, 40)
	rom.Status = normalizeStatus(string(rom.Status))
}

func normalizeHash(value string, width int) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "-" {
		return ""
	}
	value = strings.TrimPrefix(strings.ToLower(value), "0x")
	if !isHex(value) {
		return strings.ToLower(value)
	}
	if width == 8 && len(value) < 8 {
		value = strings.Repeat("0", 8-len(value)) + value
	}
	return value
}

func canonicalHash(value string, width int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "-" {
		return "", nil
	}
	value = strings.TrimPrefix(strings.ToLower(value), "0x")
	if !isHex(value) {
		return "", fmt.Errorf("invalid hex hash %q", value)
	}
	if width == 8 {
		if len(value) == 0 || len(value) > 8 {
			return "", fmt.Errorf("CRC32 %q must be 1-8 hex digits", value)
		}
		if len(value) < 8 {
			value = strings.Repeat("0", 8-len(value)) + value
		}
		return value, nil
	}
	if len(value) != width {
		return "", fmt.Errorf("hash %q must be %d hex digits", value, width)
	}
	return value, nil
}

func normalizeStatus(value string) Status {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "good", "yes":
		return StatusGood
	case "baddump", "bad":
		return StatusBaddump
	case "nodump":
		return StatusNodump
	default:
		return Status(strings.ToLower(strings.TrimSpace(value)))
	}
}

func parseStatus(value string) (Status, error) {
	status := normalizeStatus(value)
	switch status {
	case StatusGood, StatusBaddump, StatusNodump:
		return status, nil
	default:
		if strings.TrimSpace(value) == "" {
			return StatusGood, nil
		}
		return "", fmt.Errorf("unknown ROM status %q", value)
	}
}

func parseBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "1", "y":
		return true
	default:
		return false
	}
}

func parseSize(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	base := 10
	if strings.HasPrefix(strings.ToLower(value), "0x") {
		base = 0
	}
	n, err := strconv.ParseInt(value, base, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", value)
	}
	if n < 0 {
		return 0, fmt.Errorf("invalid size %q", value)
	}
	return n, nil
}

func isHex(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !unicode.Is(unicode.ASCII_Hex_Digit, r) {
			return false
		}
	}
	return true
}

func applyROMHashes(rom *ROM, crc, md5, sha1 string) error {
	var err error
	rom.CRC32, err = canonicalHash(crc, 8)
	if err != nil {
		return err
	}
	rom.MD5, err = canonicalHash(md5, 32)
	if err != nil {
		return err
	}
	rom.SHA1, err = canonicalHash(sha1, 40)
	if err != nil {
		return err
	}
	return nil
}

func flagsStatus(flags string) Status {
	for _, part := range strings.Fields(strings.ToLower(flags)) {
		switch part {
		case "baddump", "bad":
			return StatusBaddump
		case "nodump":
			return StatusNodump
		}
	}
	return ""
}
