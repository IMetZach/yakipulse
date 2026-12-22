// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"fmt"

	"github.com/IMetZach/LibNuri/filebrowser"

	"github.com/IMetZach/yakipulse/internal/command"
	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/header"
	"github.com/IMetZach/yakipulse/internal/pipeline"
	"github.com/IMetZach/yakipulse/internal/repair"
	"github.com/IMetZach/yakipulse/internal/ui"
)

func (m *Model) register() {
	add := func(id, title, desc, category string, handler func(context.Context) error) {
		m.reg.Register(command.Command{
			ID: id, Title: title, Description: desc, Category: category, Handler: handler,
		})
	}
	add("home", "Home", "Show source, DAT, and output directories", "view", func(context.Context) error {
		m.openView(ViewHome)
		return nil
	})
	add("audit", "Audit headers", "Scan the source directory without rewriting dumps", "audit", func(context.Context) error {
		m.openView(ViewAudit)
		return nil
	})
	add("repair-plan", "Plan header repair", "Show before/after header diffs; write nothing", "repair", func(context.Context) error {
		m.openView(ViewRepair)
		return nil
	})
	add("repair-apply", "Apply header repair", "Write backups and new files after confirm; never clobber originals", "repair", func(context.Context) error {
		m.openView(ViewRepair)
		m.beginRepairConfirm()
		return nil
	})
	add("sort-plan", "Plan sort", "Dry-run the sort, including multi-disc .m3u playlists, into the output directory", "sort", func(context.Context) error {
		m.openView(ViewSort)
		return nil
	})
	add("pick-source", "Pick source directory", "Open the file browser for source", "paths", func(context.Context) error {
		m.openPicker(pickSource)
		return nil
	})
	add("pick-dat", "Pick DAT directory", "Open the file browser for DAT files", "paths", func(context.Context) error {
		m.openPicker(pickDAT)
		return nil
	})
	add("pick-output", "Pick output directory", "Open the file browser for the output directory", "paths", func(context.Context) error {
		m.openPicker(pickOutput)
		return nil
	})
	add("theme", "Cycle theme", "Switch tokyo-night, storm, and light", "view", func(context.Context) error {
		m.cycleTheme()
		return nil
	})
	add("replay", "Replays", "List saved Replays", "replay", func(context.Context) error {
		m.openView(ViewReplay)
		return nil
	})
	add("about", "About", "Version, commit, build date, source, suite, and license", "view", func(context.Context) error {
		m.openView(ViewAbout)
		return nil
	})
	add("quit", "Quit", "Leave the terminal UI", "view", func(context.Context) error {
		m.quit = true
		return nil
	})
}

func (m *Model) cycleTheme() {
	next := ui.Next(m.cfg.Theme)
	th, err := ui.Load(next, config.ThemeSearchPaths())
	if err != nil {
		th = ui.TokyoNight()
	}
	m.cfg.Theme = next
	m.theme = th
	m.styles = th.Styles()
	if m.scr != nil {
		m.palette = nil
		m.switcher = nil
		// Recreate overlays so they pick up the new theme.
		m.rebuildOverlays()
	}
	m.persist()
	m.status = "theme " + next
}

func (m *Model) rebuildOverlays() {
	if m.scr == nil {
		return
	}
	m.palette = paletteNew(m)
	m.switcher = switcherNew(m)
	m.refreshSwitcher()
}

func (m *Model) openPicker(which string) {
	if m.scr == nil {
		m.pick = which
		m.status = "file browser needs a screen"
		return
	}
	root := ""
	title := "Directory"
	switch which {
	case pickSource:
		root = m.sourcePath()
		title = "Source directory"
	case pickDAT:
		root = m.datPath()
		title = "DAT directory"
	case pickOutput:
		root = m.outputPath()
		title = "Output directory"
	}
	opts := filebrowser.Dirs()
	opts.Theme = m.theme
	opts.Title = title
	opts.Root = root
	opts.App = config.App
	opts.Context = which
	m.browser = filebrowser.NewOverlay(m.scr, opts)
	m.pick = which
	m.browser.Open()
	m.status = title
}

func (m *Model) finishPick() {
	if m.browser == nil {
		return
	}
	path, confirmed, done := m.browser.Result()
	if !done {
		return
	}
	which := m.pick
	m.pick = pickNone
	m.browser = nil
	if !confirmed || path == "" {
		m.status = "directory pick cancelled"
		return
	}
	switch which {
	case pickSource:
		m.cfg.Source = path
	case pickDAT:
		m.cfg.DATDir = path
	case pickOutput:
		m.cfg.OutputDir = path
	}
	m.persist()
	m.status = which + " = " + path
}

func (m *Model) loadAudit() {
	src := m.sourcePath()
	if src == "" || !fileExists(src) {
		m.audit = nil
		m.status = "source directory is not configured"
		return
	}
	result, err := header.AuditPath(src)
	if err != nil {
		m.audit = nil
		m.status = err.Error()
		return
	}
	m.audit = result.Reports
	clean, headerless, flagged := result.Counts()
	m.status = fmt.Sprintf("%d dumps  %d clean  %d headerless  %d flagged", len(m.audit), clean, headerless, flagged)
}

func (m *Model) loadRepair() {
	src := m.sourcePath()
	if src == "" || !fileExists(src) {
		m.plans = nil
		m.status = "source directory is not configured"
		return
	}
	plans, err := repair.PlanPath(src)
	if err != nil {
		m.plans = nil
		m.status = err.Error()
		return
	}
	m.plans = plans
	n := 0
	for _, plan := range plans {
		if plan.Repairable {
			n++
		}
	}
	m.status = fmt.Sprintf("%d dumps  %d repairable  originals stay unchanged until confirm", len(plans), n)
}

func (m *Model) beginRepairConfirm() {
	if m.view != ViewRepair {
		m.openView(ViewRepair)
	}
	n := 0
	for _, plan := range m.plans {
		if plan.Repairable {
			n++
		}
	}
	if n == 0 {
		m.status = "nothing to repair"
		return
	}
	m.confirm = true
	m.confirmYes = true
	m.confirmMsg = fmt.Sprintf("Write backups and new repaired files for %d dumps? Originals stay in place.", n)
	m.status = m.confirmMsg
	m.mountConfirm()
}

func (m *Model) applyRepair() {
	opts := repair.DefaultOptions()
	opts.Confirm = true
	results, err := repair.ApplyAll(m.plans, opts)
	if err != nil {
		m.status = err.Error()
		return
	}
	wrote := 0
	for _, res := range results {
		if res.Wrote {
			wrote++
		}
	}
	m.status = fmt.Sprintf("wrote %d repaired files; originals unchanged", wrote)
	m.loadRepair()
}

func (m *Model) loadSortPlan() {
	src := m.sourcePath()
	datDir := m.datPath()
	outDir := m.outputPath()
	if src == "" || datDir == "" || outDir == "" {
		m.sortLines = []string{"set source, dat_dir, and output_dir first"}
		m.status = "sort plan needs source, DAT, and output directories"
		return
	}
	result, err := pipeline.Run(pipeline.Options{
		Config:    m.cfg,
		Source:    src,
		DATDir:    datDir,
		OutputDir: outDir,
		Action:    m.cfg.Action,
		DryRun:    true,
	})
	if err != nil {
		m.sortLines = []string{err.Error()}
		m.status = err.Error()
		return
	}
	var lines []string
	lines = append(lines, "dry-run: no files written")
	if result.Plan != nil {
		for _, step := range result.Plan.Steps {
			dest := step.Dest
			if dest == "" {
				dest = "-"
			}
			lines = append(lines, fmt.Sprintf("%s %s -> %s", step.Kind, step.DisplaySource(), dest))
		}
	}
	for _, list := range result.M3Us {
		lines = append(lines, fmt.Sprintf("m3u-plan %s  (%d discs)", list.Path, len(list.Entries)))
	}
	for _, list := range result.Playlists {
		lines = append(lines, fmt.Sprintf("playlist-plan %s  (%d items)", list.Path, len(list.File.Items)))
	}
	m.sortLines = lines
	m.status = fmt.Sprintf("sort dry-run  %d steps", len(lines)-1)
}

func (m *Model) loadReplays() {
	names, err := config.ListReplays()
	if err != nil {
		m.replays = nil
		m.status = err.Error()
		return
	}
	m.replays = names
	m.refreshSwitcher()
	m.status = fmt.Sprintf("%d saved Replays  enter dry-runs the selection", len(names))
}

func (m *Model) runReplay(name string, dryRun bool) {
	replay, err := config.LoadReplay(name)
	if err != nil {
		m.status = err.Error()
		return
	}
	src, _ := replay.File.ResolvedSource()
	datDir, _ := replay.File.ResolvedDATDir()
	outDir, _ := replay.File.ResolvedOutputDir()
	result, err := pipeline.Run(pipeline.Options{
		Config:    replay.File,
		Source:    src,
		DATDir:    datDir,
		OutputDir: outDir,
		Action:    replay.File.Action,
		DryRun:    dryRun,
	})
	if err != nil {
		m.status = err.Error()
		return
	}
	mode := "replay"
	if dryRun {
		mode = "replay dry-run"
	}
	matched := 0
	if result.Plan != nil {
		matched = result.Plan.Matched
	}
	m.status = fmt.Sprintf("%s %s: %d matched", mode, name, matched)
	m.view = ViewReplay
}
