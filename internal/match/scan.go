// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"fmt"
	"os"
	"sort"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/header"
)

// MatchPath hashes path and matches every dump against files. Directories
// and zip/7z members are included. Files and headers are never rewritten.
func MatchPath(path string, files []*dat.Datafile, opts Options) (*Outcome, error) {
	opts = opts.withDefaults()
	if _, err := ParseSetMode(string(opts.SetMode)); err != nil {
		return nil, err
	}
	hashed, err := hash.HashPath(path)
	if err != nil {
		return nil, err
	}
	out := &Outcome{Root: hashed.Root, Options: opts, Skipped: hashed.Skipped}
	for _, herr := range hashed.Errors {
		if herr == nil {
			continue
		}
		out.Errors = append(out.Errors, &Error{Path: herr.Path, Member: herr.Member, Err: herr.Err})
	}

	audits := map[string]*header.Report{}
	if opts.AuditHeaders {
		audited, auditErr := header.AuditPath(path)
		if auditErr != nil {
			out.Errors = append(out.Errors, &Error{Path: path, Err: auditErr})
		} else if audited != nil {
			for i := range audited.Reports {
				rep := audited.Reports[i]
				copyRep := rep
				audits[rep.DisplayPath()] = &copyRep
			}
			for _, aerr := range audited.Errors {
				if aerr == nil {
					continue
				}
				out.Errors = append(out.Errors, &Error{Path: aerr.Path, Member: aerr.Member, Err: aerr.Err})
			}
		}
	}

	set := dat.NewSet(files)
	for _, item := range hashed.Items {
		out.Results = append(out.Results, matchItem(item, set, audits[item.DisplayPath()]))
	}
	finish(out, files, opts)
	sort.Slice(out.Results, func(i, j int) bool {
		return out.Results[i].DisplayPath() < out.Results[j].DisplayPath()
	})
	sort.Slice(out.Sets, func(i, j int) bool {
		an, bn := "", ""
		if out.Sets[i].Game != nil {
			an = out.Sets[i].Game.Name
		}
		if out.Sets[j].Game != nil {
			bn = out.Sets[j].Game.Name
		}
		return an < bn
	})
	return out, nil
}

// MatchDir loads DATs from datDir and matches sourcePath against them.
func MatchDir(datDir, sourcePath string, opts Options) (*Outcome, error) {
	loaded, err := dat.LoadDir(datDir)
	if err != nil {
		return nil, err
	}
	out, err := MatchPath(sourcePath, loaded.Datafiles, opts)
	if err != nil {
		return nil, err
	}
	for _, lerr := range loaded.Errors {
		if lerr == nil {
			continue
		}
		out.Errors = append(out.Errors, &Error{Path: lerr.Path, Member: lerr.Member, Err: lerr.Err})
	}
	return out, nil
}

// Unchanged reports whether path still has the given bytes. Tests use it
// to confirm matching never rewrites dumps.
func Unchanged(path string, want []byte) error {
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(got) != len(want) {
		return fmt.Errorf("%s size changed from %d to %d", path, len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			return fmt.Errorf("%s was modified at byte %d", path, i)
		}
	}
	return nil
}
