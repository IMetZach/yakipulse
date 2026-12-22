// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package hash

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/IMetZach/yakipulse/internal/disc"
)

// Result is the outcome of hashing a file, archive, or directory tree.
type Result struct {
	Root    string
	Items   []Item
	Errors  []*Error
	Skipped []string
}

// HashPath hashes a regular file, the members of a zip or 7z archive,
// decoded tracks from a disc image, or every regular file and archive
// member under a directory.
func HashPath(path string) (*Result, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return Scan(path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file or directory", path)
	}
	result := &Result{Root: path}
	if err := ingestPath(result, path); err != nil {
		return nil, err
	}
	sortResult(result)
	return result, nil
}

// Scan walks dir and hashes regular files. Zip and 7z archives are opened
// and their members hashed. Compressed disc images are decoded to raw
// tracks. Cue and GDI sheets are skipped so the referenced dumps are hashed
// as files. Hidden names, non-regular files, and nested archives inside
// archives are skipped or hashed as opaque files.
func Scan(dir string) (*Result, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	result := &Result{Root: dir}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			result.Errors = append(result.Errors, &Error{Path: path, Err: walkErr})
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() && path != dir {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				result.Skipped = append(result.Skipped, path)
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			result.Skipped = append(result.Skipped, path)
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".cue" || ext == ".gdi" {
			// Cue and GDI sheets are metadata. Directory scans hash the
			// referenced dumps as ordinary files; HashPath of the sheet
			// itself expands those members.
			result.Skipped = append(result.Skipped, path)
			return nil
		}
		return ingestPath(result, path)
	})
	if err != nil {
		return nil, err
	}
	sortResult(result)
	return result, nil
}

func ingestPath(result *Result, path string) error {
	f, err := os.Open(path)
	if err != nil {
		result.Errors = append(result.Errors, &Error{Path: path, Err: err})
		return nil
	}
	prefix := make([]byte, 8)
	n, readErr := io.ReadFull(f, prefix)
	closeErr := f.Close()
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		result.Errors = append(result.Errors, &Error{Path: path, Err: readErr})
		return nil
	}
	if closeErr != nil {
		result.Errors = append(result.Errors, &Error{Path: path, Err: closeErr})
		return nil
	}
	prefix = prefix[:n]
	if format := DetectArchive(prefix); format != "" {
		items, err := HashArchive(path)
		if err != nil {
			if e, ok := err.(*Error); ok {
				result.Errors = append(result.Errors, e)
			} else {
				result.Errors = append(result.Errors, &Error{Path: path, Err: err})
			}
			return nil
		}
		result.Items = append(result.Items, items...)
		return nil
	}
	if kind := disc.Detect(path, prefix); disc.Container(kind) {
		items, err := hashDisc(path)
		if err != nil {
			result.Errors = append(result.Errors, &Error{Path: path, Err: err})
			return nil
		}
		result.Items = append(result.Items, items...)
		return nil
	}
	if kind := disc.Detect(path, prefix); kind == disc.KindCue || kind == disc.KindGDI {
		items, err := hashDiscSheet(path, kind)
		if err != nil {
			result.Errors = append(result.Errors, &Error{Path: path, Err: err})
			return nil
		}
		result.Items = append(result.Items, items...)
		return nil
	}
	item, err := HashFile(path)
	if err != nil {
		if e, ok := err.(*Error); ok {
			result.Errors = append(result.Errors, e)
		} else {
			result.Errors = append(result.Errors, &Error{Path: path, Err: err})
		}
		return nil
	}
	result.Items = append(result.Items, item)
	return nil
}

func hashDisc(path string) ([]Item, error) {
	_, tracks, err := disc.Expand(path)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(tracks))
	for _, track := range tracks {
		rc, err := track.Open()
		if err != nil {
			return nil, err
		}
		item, err := HashReader(rc, track.Name, track.Size)
		closeErr := rc.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		item.Path = path
		item.Member = track.Name
		items = append(items, item)
	}
	return items, nil
}

func hashDiscSheet(path string, kind disc.Kind) ([]Item, error) {
	var members []string
	switch kind {
	case disc.KindCue:
		cue, err := disc.ParseCue(path)
		if err != nil {
			return nil, err
		}
		members, err = cue.Members()
		if err != nil {
			return nil, err
		}
	case disc.KindGDI:
		gdi, err := disc.ParseGDI(path)
		if err != nil {
			return nil, err
		}
		members, err = gdi.Members()
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("not a disc sheet")
	}
	items := make([]Item, 0, len(members))
	for _, member := range members {
		if strings.EqualFold(filepath.Ext(member), ".cue") || strings.EqualFold(filepath.Ext(member), ".gdi") {
			continue
		}
		item, err := HashFile(member)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s has no referenced dumps", path)
	}
	return items, nil
}

func sortResult(result *Result) {
	sort.Slice(result.Items, func(i, j int) bool {
		return result.Items[i].DisplayPath() < result.Items[j].DisplayPath()
	})
	sort.Strings(result.Skipped)
}
