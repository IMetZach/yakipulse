// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GDITrack is one Dreamcast GDI track line.
type GDITrack struct {
	Number     int
	LBA        int
	Type       int
	SectorSize int
	Name       string
	Offset     int
}

// GDI is a parsed Dreamcast track sheet.
type GDI struct {
	Path   string
	Tracks []GDITrack
}

// ParseGDI reads a .gdi sheet. CRLF, extra whitespace, and filename case
// differences are accepted.
func ParseGDI(path string) (*GDI, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseGDIBytes(path, data)
}

// ParseGDIBytes parses GDI text.
func ParseGDIBytes(path string, data []byte) (*GDI, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	gdi := &GDI{Path: path}
	sc := bufio.NewScanner(strings.NewReader(text))
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := splitCue(line)
		if first {
			first = false
			if len(fields) == 1 {
				if _, err := strconv.Atoi(fields[0]); err == nil {
					continue
				}
			}
		}
		if len(fields) < 5 {
			return nil, fmt.Errorf("gdi track line is short: %s", line)
		}
		tr := GDITrack{Name: fields[4]}
		tr.Number, _ = strconv.Atoi(fields[0])
		tr.LBA, _ = strconv.Atoi(fields[1])
		tr.Type, _ = strconv.Atoi(fields[2])
		tr.SectorSize, _ = strconv.Atoi(fields[3])
		if len(fields) >= 6 {
			tr.Offset, _ = strconv.Atoi(fields[5])
		}
		gdi.Tracks = append(gdi.Tracks, tr)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(gdi.Tracks) == 0 {
		return nil, fmt.Errorf("gdi sheet has no tracks")
	}
	return gdi, nil
}

// Resolve finds a GDI track file beside the sheet, ignoring filename case.
func (g *GDI) Resolve(name string) (string, error) {
	cue := &Cue{Path: g.Path}
	return cue.Resolve(name)
}

// Members lists the GDI sheet and every referenced track file.
func (g *GDI) Members() ([]string, error) {
	if g == nil {
		return nil, fmt.Errorf("missing gdi")
	}
	out := []string{g.Path}
	seen := map[string]bool{g.Path: true}
	for _, tr := range g.Tracks {
		path, err := g.Resolve(tr.Name)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out, nil
}

// WriteGDI writes a simple GDI sheet for tests and GD-ROM CHD reconstruction.
func WriteGDI(path string, tracks []GDITrack) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%d\n", len(tracks))
	for _, tr := range tracks {
		fmt.Fprintf(&b, "%d %d %d %d %s %d\n", tr.Number, tr.LBA, tr.Type, tr.SectorSize, tr.Name, tr.Offset)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func gdiName(dir, base string, track int) string {
	return filepath.Join(dir, fmt.Sprintf("%s-track%02d.bin", base, track))
}
