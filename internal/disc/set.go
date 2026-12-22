// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"os"
	"path/filepath"
	"strings"
)

// Set is a multi-file disc dump that must stay together when sorted.
type Set struct {
	Sheet   string
	Members []string
}

// FindSets walks root and returns cue and GDI sets. Missing referenced
// files are skipped so a partial dump does not fail the scan.
func FindSets(root string) ([]Set, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	var sheets []string
	if info.IsDir() {
		err = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && path != root {
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".cue" || ext == ".gdi" {
				sheets = append(sheets, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		ext := strings.ToLower(filepath.Ext(root))
		if ext == ".cue" || ext == ".gdi" {
			sheets = append(sheets, root)
		} else {
			// A lone bin may still belong to a sibling cue.
			dir := filepath.Dir(root)
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				return nil, readErr
			}
			stemName := strings.TrimSuffix(filepath.Base(root), filepath.Ext(root))
			for _, ent := range entries {
				ext := strings.ToLower(filepath.Ext(ent.Name()))
				if ext != ".cue" && ext != ".gdi" {
					continue
				}
				sheets = append(sheets, filepath.Join(dir, ent.Name()))
			}
			_ = stemName
		}
	}
	var sets []Set
	seen := map[string]bool{}
	for _, sheet := range sheets {
		if seen[sheet] {
			continue
		}
		set, err := loadSet(sheet)
		if err != nil {
			continue
		}
		seen[sheet] = true
		sets = append(sets, set)
	}
	return sets, nil
}

func loadSet(sheet string) (Set, error) {
	ext := strings.ToLower(filepath.Ext(sheet))
	var members []string
	var err error
	switch ext {
	case ".cue":
		cue, perr := ParseCue(sheet)
		if perr != nil {
			return Set{}, perr
		}
		members, err = cue.Members()
	case ".gdi":
		gdi, perr := ParseGDI(sheet)
		if perr != nil {
			return Set{}, perr
		}
		members, err = gdi.Members()
	default:
		return Set{}, os.ErrInvalid
	}
	if err != nil {
		return Set{}, err
	}
	return Set{Sheet: sheet, Members: members}, nil
}

// SetFor returns the cue or GDI set that contains path, if any.
func SetFor(sets []Set, path string) (Set, bool) {
	want, err := filepath.Abs(path)
	if err != nil {
		want = path
	}
	for _, set := range sets {
		for _, member := range set.Members {
			got, err := filepath.Abs(member)
			if err != nil {
				got = member
			}
			if got == want {
				return set, true
			}
		}
	}
	return Set{}, false
}
