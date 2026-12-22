// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Disc tags used by Redump and common dump sets: (Disc 1), [Disc 2],
// (Disc 1 of 2), (Disk 1), (CD 1), and the same forms without brackets.
var discTag = regexp.MustCompile(`(?i)(?:[\(\[]\s*(?:disc|disk|cd)\s*[-_]?\s*(\d+)(?:\s*(?:of|/)\s*\d+)?\s*[\)\]])|(?:(?:^|[\s._-])(?:disc|disk|cd)\s*[-_]?\s*(\d+)(?:\s*(?:of|/)\s*\d+)?)`)

// Marker is a disc number parsed from a dump or DAT game name.
type Marker struct {
	Number int
	Title  string
}

// ParseMarker returns the disc number and the title with that tag removed.
// Names without a disc tag return ok=false.
func ParseMarker(name string) (Marker, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Marker{}, false
	}
	base := name
	ext := filepath.Ext(base)
	if ext != "" && !strings.Contains(strings.TrimPrefix(ext, "."), " ") {
		base = strings.TrimSuffix(base, ext)
	}
	loc := discTag.FindStringSubmatchIndex(base)
	if loc == nil {
		return Marker{}, false
	}
	numStr := ""
	if loc[2] >= 0 {
		numStr = base[loc[2]:loc[3]]
	} else if loc[4] >= 0 {
		numStr = base[loc[4]:loc[5]]
	}
	n, err := strconv.Atoi(numStr)
	if err != nil || n <= 0 {
		return Marker{}, false
	}
	title := strings.TrimSpace(base[:loc[0]] + base[loc[1]:])
	title = collapseSpace(title)
	title = strings.Trim(title, " -_.")
	if title == "" {
		return Marker{}, false
	}
	return Marker{Number: n, Title: title}, true
}

// GroupKey is the case-insensitive title used to collect discs of one game.
func GroupKey(title string) string {
	return strings.ToLower(collapseSpace(title))
}

// ImageExt reports whether ext is a single-file disc image this phase
// groups into playlists.
func ImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".iso", ".chd", ".rvz", ".cso", ".pbp":
		return true
	default:
		return false
	}
}

// EntryExt reports whether ext is a playlist entry: a single-file image
// or a cue/GDI sheet. Track dumps (.bin) are listed through their sheet.
func EntryExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".iso", ".chd", ".rvz", ".cso", ".pbp", ".cue", ".gdi", ".zip", ".7z":
		return true
	default:
		return false
	}
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
