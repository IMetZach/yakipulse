// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DirResult is the outcome of scanning a DAT directory.
type DirResult struct {
	Dir       string
	Datafiles []*Datafile
	Errors    []*Error
	Skipped   []string
}

// LoadDir scans dir for DAT files. Format is detected from content.
// Unsupported files are skipped. Files that look like DATs but fail to
// parse are reported in Errors; scanning continues.
func LoadDir(dir string) (*DirResult, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	result := &DirResult{Dir: dir}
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
		if err := ingestDirFile(result, path); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(result.Datafiles, func(i, j int) bool {
		return result.Datafiles[i].DisplayPath() < result.Datafiles[j].DisplayPath()
	})
	sort.Strings(result.Skipped)
	return result, nil
}

func ingestDirFile(result *DirResult, path string) error {
	f, err := os.Open(path)
	if err != nil {
		result.Errors = append(result.Errors, &Error{Path: path, Err: err})
		return nil
	}
	defer f.Close()

	peek := make([]byte, detectPeekBytes)
	n, err := f.Read(peek)
	if err != nil && n == 0 {
		result.Errors = append(result.Errors, &Error{Path: path, Err: err})
		return nil
	}
	peek = peek[:n]
	format := Detect(peek)
	if format == "" {
		if looksLikeDATName(path) {
			result.Errors = append(result.Errors, &Error{Path: path, Err: fmt.Errorf("unrecognized DAT format")})
		} else {
			result.Skipped = append(result.Skipped, path)
		}
		return nil
	}
	files, err := Load(path)
	if err != nil {
		if e, ok := err.(*Error); ok {
			result.Errors = append(result.Errors, e)
		} else {
			result.Errors = append(result.Errors, &Error{Path: path, Format: format, Err: err})
		}
		return nil
	}
	result.Datafiles = append(result.Datafiles, files...)
	return nil
}
