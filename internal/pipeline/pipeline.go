// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package pipeline runs the source, DAT, match, sort, and playlist steps
// for an interactive sort or a headless Replay. Dry-run plans every
// action and writes nothing. Headers are never stripped or rewritten.
package pipeline

import (
	"fmt"
	"strings"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/playlist"
	romsort "github.com/IMetZach/yakipulse/internal/sort"
)

// Options control one pipeline run.
type Options struct {
	Config    config.File
	Source    string
	DATDir    string
	OutputDir string
	Action    string
	DryRun    bool
}

// Result is the sort plan plus the playlists built from matched dumps.
type Result struct {
	Plan      *romsort.Plan
	Playlists []playlist.Result
	M3Us      []playlist.M3U
}

// Run matches, sorts, and builds playlists. Unless DryRun is set, sorted
// files and playlists are written. Dump bytes stay unchanged.
func Run(opts Options) (*Result, error) {
	cfg := opts.Config
	source := strings.TrimSpace(opts.Source)
	if source == "" {
		resolved, err := cfg.ResolvedSource()
		if err != nil {
			return nil, err
		}
		source = resolved
	}
	if source == "" {
		return nil, fmt.Errorf("source path is empty")
	}

	plan, err := romsort.Run(romsort.Options{
		Config:    cfg,
		Source:    source,
		DATDir:    opts.DATDir,
		OutputDir: opts.OutputDir,
		Action:    opts.Action,
		DryRun:    opts.DryRun,
	})
	if err != nil {
		return &Result{Plan: plan}, err
	}

	m3us, err := playlist.M3UFromPlan(plan)
	if err != nil {
		return &Result{Plan: plan}, err
	}
	lists, err := playlist.FromPlan(plan)
	if err != nil {
		return &Result{Plan: plan, M3Us: m3us}, err
	}
	if !opts.DryRun {
		if err := playlist.WriteM3Us(m3us); err != nil {
			return &Result{Plan: plan, Playlists: lists, M3Us: m3us}, err
		}
		if err := playlist.WriteAll(lists); err != nil {
			return &Result{Plan: plan, Playlists: lists, M3Us: m3us}, err
		}
	}
	return &Result{Plan: plan, Playlists: lists, M3Us: m3us}, nil
}
