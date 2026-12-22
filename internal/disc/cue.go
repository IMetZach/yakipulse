// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// CueFile is one FILE entry and the tracks that belong to it.
type CueFile struct {
	Name   string
	Tracks []CueTrack
}

// CueTrack is one TRACK line.
type CueTrack struct {
	Number int
	Type   string
}

// Cue is a parsed cue sheet. Text differences that do not change the track
// list are ignored: CRLF or LF, extra whitespace, and filename case.
type Cue struct {
	Path  string
	Files []CueFile
}

// ParseCue reads a cue sheet. A UTF-8 BOM, \r\n line endings, blank lines,
// and mixed keyword case are accepted.
func ParseCue(path string) (*Cue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseCueBytes(path, data)
}

// ParseCueBytes parses cue text already loaded from disk.
func ParseCueBytes(path string, data []byte) (*Cue, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	cue := &Cue{Path: path}
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	var current *CueFile
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		fields := splitCue(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "FILE":
			if len(fields) < 2 {
				return nil, fmt.Errorf("cue FILE line is missing a name")
			}
			cue.Files = append(cue.Files, CueFile{Name: fields[1]})
			current = &cue.Files[len(cue.Files)-1]
		case "TRACK":
			if current == nil {
				return nil, fmt.Errorf("cue TRACK appears before FILE")
			}
			tr := CueTrack{}
			if len(fields) >= 2 {
				fmt.Sscanf(fields[1], "%d", &tr.Number)
			}
			if len(fields) >= 3 {
				tr.Type = strings.ToUpper(fields[2])
			}
			current.Tracks = append(current.Tracks, tr)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(cue.Files) == 0 {
		return nil, fmt.Errorf("cue sheet has no FILE entries")
	}
	return cue, nil
}

func splitCue(line string) []string {
	var fields []string
	var b strings.Builder
	quote := rune(0)
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
				fields = append(fields, b.String())
				b.Reset()
				continue
			}
			b.WriteRune(r)
		case r == '"' || r == '\'':
			if b.Len() > 0 {
				fields = append(fields, b.String())
				b.Reset()
			}
			quote = r
		case unicode.IsSpace(r):
			if b.Len() > 0 {
				fields = append(fields, b.String())
				b.Reset()
			}
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		fields = append(fields, b.String())
	}
	return fields
}

// Resolve returns the on-disk path of a cue FILE name. Lookup is relative to
// the cue directory and ignores filename case. The returned path uses the
// directory entry's real name so case-insensitive filesystems do not keep
// the cue sheet's spelling.
func (c *Cue) Resolve(name string) (string, error) {
	if c == nil {
		return "", fmt.Errorf("missing cue")
	}
	return resolveBeside(c.Path, name)
}

// resolveBeside finds name next to sheet. An exact directory entry wins;
// otherwise a case-insensitive match returns that entry's real name.
func resolveBeside(sheet, name string) (string, error) {
	rel := filepath.FromSlash(strings.ReplaceAll(name, "\\", "/"))
	dir := filepath.Dir(sheet)
	if parent := filepath.Dir(rel); parent != "." && parent != "" {
		dir = filepath.Join(dir, parent)
	}
	want := filepath.Base(rel)
	entries, err := os.ReadDir(dir)
	if err != nil {
		direct := filepath.Join(filepath.Dir(sheet), rel)
		if _, statErr := os.Stat(direct); statErr == nil {
			return direct, nil
		}
		return "", err
	}
	var fold string
	for _, ent := range entries {
		if ent.Name() == want {
			return filepath.Join(dir, ent.Name()), nil
		}
		if fold == "" && strings.EqualFold(ent.Name(), want) {
			fold = ent.Name()
		}
	}
	if fold != "" {
		return filepath.Join(dir, fold), nil
	}
	return "", fmt.Errorf("cue references missing file %s", name)
}

// Members lists the cue sheet and every referenced dump that exists.
func (c *Cue) Members() ([]string, error) {
	if c == nil {
		return nil, fmt.Errorf("missing cue")
	}
	out := []string{c.Path}
	seen := map[string]bool{c.Path: true}
	for _, file := range c.Files {
		path, err := c.Resolve(file.Name)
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
