// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"bytes"
	"strings"
	"unicode"
)

// Detect reports the DAT format of data by inspecting content.
// An empty Format means the bytes are not a recognized DAT.
func Detect(data []byte) Format {
	data = stripBOM(data)
	if isZip(data) {
		return FormatZip
	}
	if len(data) > detectPeekBytes {
		data = data[:detectPeekBytes]
	}
	trimmed := bytes.TrimLeftFunc(data, unicode.IsSpace)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] == '<' {
		return detectXML(trimmed)
	}
	if looksClrMamePro(data) {
		return FormatClrMamePro
	}
	return ""
}

func isZip(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	return data[0] == 'P' && data[1] == 'K' &&
		(data[2] == 3 || data[2] == 5 || data[2] == 7) &&
		(data[3] == 4 || data[3] == 6 || data[3] == 8)
}

func detectXML(data []byte) Format {
	lower := strings.ToLower(string(data))
	if i := strings.Index(lower, "<mame"); i >= 0 {
		return FormatMAME
	}
	if i := strings.Index(lower, "<!doctype mame"); i >= 0 {
		return FormatMAME
	}
	if i := strings.Index(lower, "<datafile"); i >= 0 {
		return FormatLogiqx
	}
	if i := strings.Index(lower, "<!doctype datafile"); i >= 0 {
		return FormatLogiqx
	}
	// Some exporters omit the root name in the first peek window after a
	// long comment. Fall back to the first start tag after declarations.
	if strings.Contains(lower, "<machine") && strings.Contains(lower, "mame") {
		return FormatMAME
	}
	if strings.Contains(lower, "<game") || strings.Contains(lower, "<header") {
		return FormatLogiqx
	}
	return ""
}

func looksClrMamePro(data []byte) bool {
	tok, rest := firstCMPToken(data)
	switch strings.ToLower(tok) {
	case "clrmamepro", "game", "machine", "resource", "emulator":
		rest = bytes.TrimLeftFunc(rest, unicode.IsSpace)
		return len(rest) > 0 && rest[0] == '('
	default:
		return false
	}
}

func firstCMPToken(data []byte) (string, []byte) {
	i := 0
	for i < len(data) {
		for i < len(data) && unicode.IsSpace(rune(data[i])) {
			i++
		}
		if i >= len(data) {
			return "", nil
		}
		if i+1 < len(data) && data[i] == '/' && data[i+1] == '/' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(data) && data[i] == '/' && data[i+1] == '*' {
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			if i+1 < len(data) {
				i += 2
			}
			continue
		}
		if data[i] == '#' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			continue
		}
		start := i
		for i < len(data) && !unicode.IsSpace(rune(data[i])) && data[i] != '(' && data[i] != ')' {
			i++
		}
		return string(data[start:i]), data[i:]
	}
	return "", nil
}

func looksLikeDATName(name string) bool {
	ext := strings.ToLower(filepathExt(name))
	switch ext {
	case ".dat", ".xml", ".zip":
		return true
	default:
		return false
	}
}

func filepathExt(name string) string {
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return ""
	}
	return name[i:]
}
