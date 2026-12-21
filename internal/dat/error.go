// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"fmt"
)

// Error is a structured DAT load or parse failure.
type Error struct {
	Path   string
	Member string
	Format Format
	Err    error
}

func (e *Error) Error() string {
	if e == nil {
		return "dat: <nil>"
	}
	loc := e.Path
	if e.Member != "" {
		if loc == "" {
			loc = e.Member
		} else {
			loc = loc + "!" + e.Member
		}
	}
	switch {
	case loc != "" && e.Err != nil:
		return fmt.Sprintf("%s: %v", loc, e.Err)
	case e.Err != nil:
		return e.Err.Error()
	case loc != "":
		return loc
	default:
		return "dat error"
	}
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func wrapPath(path, member string, err error) error {
	if err == nil {
		return nil
	}
	if existing, ok := err.(*Error); ok {
		if existing.Path == "" {
			existing.Path = path
		}
		if existing.Member == "" {
			existing.Member = member
		}
		return existing
	}
	return &Error{Path: path, Member: member, Err: err}
}
