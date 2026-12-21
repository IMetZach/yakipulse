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
)

// Result is the outcome of hashing a file, archive, or directory tree.
type Result struct {
	Root    string
	Items   []Item
	Errors  []*Error
	Skipped []string
}

// HashPath hashes a regular file, the members of a zip or 7z archive, or
// every regular file and archive member under a directory.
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
// and their members hashed. Hidden names, non-regular files, and nested
// archives inside archives are skipped or hashed as opaque files.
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

func sortResult(result *Result) {
	sort.Slice(result.Items, func(i, j int) bool {
		return result.Items[i].DisplayPath() < result.Items[j].DisplayPath()
	})
	sort.Strings(result.Skipped)
}
