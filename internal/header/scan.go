// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Result is the outcome of auditing a file, archive, or directory tree.
type Result struct {
	Root    string
	Reports []Report
	Errors  []*Error
	Skipped []string
}

// AuditPath audits a regular file, the members of a zip or 7z archive, or
// every recognized dump under a directory. Files are never modified.
func AuditPath(path string) (*Result, error) {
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

// Scan walks dir and audits recognized dumps. Zip and 7z archives are
// opened and their members audited. Hidden names and non-regular files
// are skipped.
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
	if format := detectArchive(prefix); format != "" {
		reports, err := auditArchive(path)
		if err != nil {
			if e, ok := err.(*Error); ok {
				result.Errors = append(result.Errors, e)
			} else {
				result.Errors = append(result.Errors, &Error{Path: path, Err: err})
			}
			return nil
		}
		result.Reports = append(result.Reports, reports...)
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		result.Errors = append(result.Errors, &Error{Path: path, Err: err})
		return nil
	}
	if !knownSystemFile(path, peek(data), int64(len(data))) && !looksLikeSNES(data) {
		result.Skipped = append(result.Skipped, path)
		return nil
	}
	rep := AuditBytes(data, path)
	rep.Path = path
	result.Reports = append(result.Reports, rep)
	return nil
}

func peek(data []byte) []byte {
	if len(data) > PeekBytes {
		return data[:PeekBytes]
	}
	return data
}

func sortResult(result *Result) {
	sort.Slice(result.Reports, func(i, j int) bool {
		return result.Reports[i].DisplayPath() < result.Reports[j].DisplayPath()
	})
	sort.Strings(result.Skipped)
}

// Counts tallies clean, headerless, and flagged reports.
func (r *Result) Counts() (clean, headerless, flagged int) {
	if r == nil {
		return 0, 0, 0
	}
	for _, rep := range r.Reports {
		switch rep.Status {
		case StatusClean:
			clean++
		case StatusHeaderless:
			headerless++
		case StatusFlagged:
			flagged++
		}
	}
	return clean, headerless, flagged
}
