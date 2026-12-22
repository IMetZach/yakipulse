// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package sort copies or moves matched ROM dumps into an output directory
// using the selected folder standard. Headers are never stripped or
// rewritten; dumps are copied byte-for-byte. Dry-run plans every action
// before any destructive write.
package sort

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/header"
	"github.com/IMetZach/yakipulse/internal/match"
)

const (
	KindCopy    = "copy"
	KindMove    = "move"
	KindExtract = "extract"
	KindArchive = "archive"
	KindDelete  = "delete"
	KindLeave   = "leave"
	KindSkip    = "skip"
)

// Options control one sort run.
type Options struct {
	Config    config.File
	Source    string
	DATDir    string
	OutputDir string
	Action    string
	DryRun    bool
}

// Step is one planned filesystem action. Dump bytes stay unchanged.
type Step struct {
	Kind         string
	Source       string
	Member       string
	Dest         string
	Reason       string
	System       string
	Format       string
	Header       hash.Header
	Audit        *header.Report
	Members      []string
	PreserveDump bool
}

// DisplaySource is the source path, plus the archive member when present.
func (s Step) DisplaySource() string {
	if s.Member == "" {
		return s.Source
	}
	return s.Source + "!" + s.Member
}

// Plan is the full set of actions for a sort, including match results.
type Plan struct {
	DryRun     bool
	Action     string
	Source     string
	Output     string
	DATDir     string
	Steps      []Step
	Match      *match.Outcome
	Errors     []*Error
	Matched    int
	Unmatched  int
	Duplicates int
	Filtered   int
}

type dump struct {
	result   match.Result
	system   string
	archived bool
	digest   string
}

type group struct {
	key    string
	dumps  []dump
	winner dump
	losers []dump
}

// Run plans the sort and, unless DryRun is set, applies the plan.
func Run(opts Options) (*Plan, error) {
	plan, err := Build(opts)
	if err != nil {
		return plan, err
	}
	if opts.DryRun {
		return plan, nil
	}
	if err := Apply(plan); err != nil {
		return plan, err
	}
	return plan, nil
}

// Build hashes, matches, and plans every copy, move, archive, and
// leftover action. It never writes output files.
func Build(opts Options) (*Plan, error) {
	cfg := opts.Config
	cfgDefaults := config.Default()
	if cfg.FolderStandard == "" {
		cfg = cfgDefaults
		cfg.OutputDir = opts.Config.OutputDir
		cfg.DATDir = opts.Config.DATDir
		cfg.Folders = opts.Config.Folders
		cfg.Archives = opts.Config.Archives
		if opts.Config.SourcePriority != "" {
			cfg.SourcePriority = opts.Config.SourcePriority
		}
		if opts.Config.UniformArchive != "" {
			cfg.UniformArchive = opts.Config.UniformArchive
		}
		if opts.Config.DuplicatePolicy != "" {
			cfg.DuplicatePolicy = opts.Config.DuplicatePolicy
		}
		if opts.Config.MultiDuplicatePolicy != "" {
			cfg.MultiDuplicatePolicy = opts.Config.MultiDuplicatePolicy
		}
		if opts.Config.UnmatchedPolicy != "" {
			cfg.UnmatchedPolicy = opts.Config.UnmatchedPolicy
		}
		if opts.Config.Action != "" {
			cfg.Action = opts.Config.Action
		}
		if opts.Config.SetMode != "" {
			cfg.SetMode = opts.Config.SetMode
		}
		cfg.M3USubfolder = opts.Config.M3USubfolder
		if opts.Config.FolderStandard != "" {
			cfg.FolderStandard = opts.Config.FolderStandard
		}
		if len(opts.Config.RegionPriority) > 0 {
			cfg.RegionPriority = opts.Config.RegionPriority
		}
		cfg.OneGameOneROM = opts.Config.OneGameOneROM
		cfg.Headers = opts.Config.Headers
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	action := strings.TrimSpace(opts.Action)
	if action == "" {
		action = cfg.Action
	}
	if action != "copy" && action != "move" {
		return nil, fmt.Errorf("action %q is invalid (want copy, move)", action)
	}

	source := strings.TrimSpace(opts.Source)
	if source == "" {
		return nil, fmt.Errorf("source path is empty")
	}
	outDir := strings.TrimSpace(opts.OutputDir)
	if outDir == "" {
		resolved, err := cfg.ResolvedOutputDir()
		if err != nil {
			return nil, err
		}
		outDir = resolved
	}
	if outDir == "" {
		return nil, fmt.Errorf("output directory is not configured; set output_dir or pass --out")
	}
	datDir := strings.TrimSpace(opts.DATDir)
	if datDir == "" {
		resolved, err := cfg.ResolvedDATDir()
		if err != nil {
			return nil, err
		}
		datDir = resolved
	}
	if datDir == "" {
		return nil, fmt.Errorf("dat directory is not configured; set dat_dir or pass --dir")
	}

	matchOpts := match.DefaultOptions()
	matchOpts.OneG1R = cfg.UseOneG1R()
	matchOpts.AuditHeaders = cfg.AuditHeaders()
	if mode, err := match.ParseSetMode(cfg.SetMode); err == nil {
		matchOpts.SetMode = mode
	}
	if len(cfg.RegionPriority) > 0 {
		matchOpts.Regions = cfg.RegionPriority
	}

	outcome, err := match.MatchDir(datDir, source, matchOpts)
	if err != nil {
		return nil, err
	}

	plan := &Plan{
		DryRun:    opts.DryRun,
		Action:    action,
		Source:    source,
		Output:    outDir,
		DATDir:    datDir,
		Match:     outcome,
		Matched:   outcome.Matched,
		Unmatched: outcome.Unmatched,
		Filtered:  outcome.Filtered,
	}
	for _, merr := range outcome.Errors {
		if merr == nil {
			continue
		}
		plan.Errors = append(plan.Errors, &Error{Path: merr.Path, Member: merr.Member, Err: merr.Err})
	}

	dumps := make([]dump, 0, len(outcome.Results))
	for _, res := range outcome.Results {
		d := dump{
			result:   res,
			archived: res.Member != "",
			digest:   dumpDigest(res),
		}
		var df *dat.Datafile
		if res.Selected != nil {
			df = res.Selected.Datafile
		}
		name := res.Member
		if name == "" {
			name = res.Path
		}
		d.system = resolveSystem(df, res.Audit, name, res.Path, cfg.Folders, cfg.FolderStandard)
		dumps = append(dumps, d)
	}

	claimed := map[string]string{}
	handled := map[string]bool{}
	archiveMembers := map[string][]dump{}
	for _, d := range dumps {
		if d.archived {
			archiveMembers[d.result.Path] = append(archiveMembers[d.result.Path], d)
		}
	}

	matchedGroups := groupMatched(dumps, cfg.SourcePriority)
	usedArchive := map[string]bool{}

	for _, g := range matchedGroups {
		winner := g.winner
		if winner.archived && !usedArchive[winner.result.Path] {
			members := archiveMembers[winner.result.Path]
			if canPlaceWholeArchive(members, winner.system) {
				steps, err := planWholeArchive(cfg, action, outDir, winner, members, claimed)
				if err != nil {
					plan.Errors = append(plan.Errors, asSortError(err, winner.result.Path, winner.result.Member))
					continue
				}
				plan.Steps = append(plan.Steps, steps...)
				usedArchive[winner.result.Path] = true
				for _, member := range members {
					handled[member.result.DisplayPath()] = true
				}
				for _, loser := range g.losers {
					if handled[loser.result.DisplayPath()] {
						continue
					}
					dupSteps, err := planDuplicate(cfg, action, outDir, loser, claimed)
					if err != nil {
						plan.Errors = append(plan.Errors, asSortError(err, loser.result.Path, loser.result.Member))
						continue
					}
					plan.Steps = append(plan.Steps, dupSteps...)
					handled[loser.result.DisplayPath()] = true
					plan.Duplicates++
				}
				continue
			}
		}
		if handled[winner.result.DisplayPath()] {
			continue
		}
		steps, err := planWinner(cfg, action, outDir, winner, claimed)
		if err != nil {
			plan.Errors = append(plan.Errors, asSortError(err, winner.result.Path, winner.result.Member))
			continue
		}
		plan.Steps = append(plan.Steps, steps...)
		handled[winner.result.DisplayPath()] = true
		for _, loser := range g.losers {
			if handled[loser.result.DisplayPath()] {
				continue
			}
			dupSteps, err := planDuplicate(cfg, action, outDir, loser, claimed)
			if err != nil {
				plan.Errors = append(plan.Errors, asSortError(err, loser.result.Path, loser.result.Member))
				continue
			}
			plan.Steps = append(plan.Steps, dupSteps...)
			handled[loser.result.DisplayPath()] = true
			plan.Duplicates++
		}
	}

	for _, d := range dumps {
		if handled[d.result.DisplayPath()] {
			continue
		}
		switch d.result.Status {
		case match.StatusFiltered:
			plan.Steps = append(plan.Steps, leaveStep(d, d.result.FilterReason))
			handled[d.result.DisplayPath()] = true
		default:
			steps, err := planUnmatched(cfg, action, outDir, d, claimed)
			if err != nil {
				plan.Errors = append(plan.Errors, asSortError(err, d.result.Path, d.result.Member))
				continue
			}
			plan.Steps = append(plan.Steps, steps...)
			handled[d.result.DisplayPath()] = true
		}
	}

	if action == "move" {
		plan.Steps = append(plan.Steps, leftoverMoves(dumps, plan.Steps, handled)...)
	}

	plan.Steps = preserveDiscSets(plan, dumps, action, cfg, outDir, claimed)
	applyMultiDiscLayout(plan, cfg)

	sort.SliceStable(plan.Steps, func(i, j int) bool {
		if plan.Steps[i].Dest != plan.Steps[j].Dest {
			return plan.Steps[i].Dest < plan.Steps[j].Dest
		}
		return plan.Steps[i].DisplaySource() < plan.Steps[j].DisplaySource()
	})
	return plan, nil
}

func dumpDigest(res match.Result) string {
	if res.Selected != nil && res.Selected.Digest.SHA1 != "" {
		return res.Selected.Digest.SHA1
	}
	if res.Payload.SHA1 != "" && res.Header.Skip > 0 {
		return res.Payload.SHA1
	}
	return res.Digest.SHA1
}

func matchKey(res match.Result) string {
	if res.Selected == nil || res.Selected.Game == nil || res.Selected.ROM == nil {
		return ""
	}
	df := ""
	if res.Selected.Datafile != nil {
		df = res.Selected.Datafile.DisplayPath()
	}
	return df + "\x00" + res.Selected.Game.Name + "\x00" + res.Selected.ROM.Name + "\x00" + dumpDigest(res)
}

func groupMatched(dumps []dump, priority string) []group {
	index := map[string]int{}
	var groups []group
	for _, d := range dumps {
		if d.result.Status != match.StatusMatched {
			continue
		}
		key := matchKey(d.result)
		if key == "" {
			key = d.result.DisplayPath()
		}
		if i, ok := index[key]; ok {
			groups[i].dumps = append(groups[i].dumps, d)
			continue
		}
		index[key] = len(groups)
		groups = append(groups, group{key: key, dumps: []dump{d}})
	}
	for i := range groups {
		groups[i].winner = pickWinner(groups[i].dumps, priority)
		for _, d := range groups[i].dumps {
			if d.result.DisplayPath() != groups[i].winner.result.DisplayPath() {
				groups[i].losers = append(groups[i].losers, d)
			}
		}
	}
	return groups
}

func pickWinner(dumps []dump, priority string) dump {
	best := dumps[0]
	for _, d := range dumps[1:] {
		if winnerBetter(d, best, priority) {
			best = d
		}
	}
	return best
}

func winnerBetter(a, b dump, priority string) bool {
	if priority == "" {
		priority = "archived"
	}
	aPref := preferredSource(a, priority)
	bPref := preferredSource(b, priority)
	if aPref != bPref {
		return aPref
	}
	return a.result.DisplayPath() < b.result.DisplayPath()
}

func preferredSource(d dump, priority string) bool {
	if priority == "extracted" {
		return !d.archived
	}
	return d.archived
}

func canPlaceWholeArchive(members []dump, system string) bool {
	if len(members) == 0 {
		return false
	}
	if discContainer(members[0].result.Path) {
		matched := false
		for _, member := range members {
			if member.result.Status == match.StatusMatched {
				matched = true
			}
			if member.system != "" && system != "" && member.system != system {
				return false
			}
		}
		return matched
	}
	for _, member := range members {
		if member.result.Status != match.StatusMatched {
			return false
		}
		if member.system != "" && system != "" && member.system != system {
			return false
		}
	}
	return true
}

func planWholeArchive(cfg config.File, action, outDir string, winner dump, members []dump, claimed map[string]string) ([]Step, error) {
	if discContainer(winner.result.Path) {
		return planDiscContainer(cfg, action, outDir, winner, claimed)
	}
	format, err := cfg.ArchiveFormat(winner.system)
	if err != nil {
		return nil, err
	}
	srcFormat := archiveFormatOf(winner.result.Path)
	keepWhole := format == "none" || format == srcFormat
	if keepWhole {
		folder, err := destFolder(cfg, outDir, winner.system, false)
		if err != nil {
			return nil, err
		}
		name := safeBase(winner.result.Path)
		if format != "none" && format != "" && format != srcFormat {
			name = stemName(name) + "." + format
		}
		fileDigest, _ := fileSHA1(winner.result.Path)
		dest, err := uniqueDest(folder, name, claimed, fileDigest)
		if err != nil {
			return nil, err
		}
		if err := insideDir(outDir, dest); err != nil {
			return nil, err
		}
		kind := KindCopy
		if action == "move" {
			kind = KindMove
		}
		if samePath(winner.result.Path, dest) {
			kind = KindSkip
		}
		return []Step{archiveStep(kind, winner, dest, formatOr(srcFormat, format), "matched archive")}, nil
	}
	var steps []Step
	for _, member := range members {
		part, err := planWinner(cfg, action, outDir, member, claimed)
		if err != nil {
			return nil, err
		}
		steps = append(steps, part...)
	}
	return steps, nil
}

func planWinner(cfg config.File, action, outDir string, winner dump, claimed map[string]string) ([]Step, error) {
	format, err := cfg.ArchiveFormat(winner.system)
	if err != nil {
		return nil, err
	}
	folder, err := destFolder(cfg, outDir, winner.system, false)
	if err != nil {
		return nil, err
	}
	romName := destROMName(winner)
	var destName string
	kind := KindCopy
	switch format {
	case "zip", "7z":
		destName = stemName(romName) + "." + format
		kind = KindArchive
	case "raw":
		destName = romName
		if winner.archived {
			kind = KindExtract
		}
	default: // none
		if winner.archived {
			destName = romName
			kind = KindExtract
		} else {
			destName = romName
			kind = KindCopy
		}
	}
	if action == "move" && kind == KindCopy && !winner.archived {
		kind = KindMove
	}
	dest, err := uniqueDest(folder, destName, claimed, winner.result.Digest.SHA1)
	if err != nil {
		return nil, err
	}
	if err := insideDir(outDir, dest); err != nil {
		return nil, err
	}
	if !winner.archived && samePath(winner.result.Path, dest) {
		kind = KindSkip
	}
	step := Step{
		Kind:         kind,
		Source:       winner.result.Path,
		Member:       winner.result.Member,
		Dest:         dest,
		Reason:       "matched",
		System:       winner.system,
		Format:       format,
		Header:       winner.result.Header,
		Audit:        winner.result.Audit,
		PreserveDump: true,
	}
	if kind == KindArchive {
		step.Members = []string{romName}
	}
	steps := []Step{step}
	if action == "move" && kind == KindArchive && !winner.archived {
		steps = append(steps, Step{
			Kind:         KindDelete,
			Source:       winner.result.Path,
			Reason:       "source removed after archive move",
			System:       winner.system,
			Header:       winner.result.Header,
			Audit:        winner.result.Audit,
			PreserveDump: true,
		})
	}
	return steps, nil
}

func planDuplicate(cfg config.File, action, outDir string, loser dump, claimed map[string]string) ([]Step, error) {
	switch cfg.DuplicatePolicy {
	case "leave":
		return []Step{leaveStep(loser, "duplicate left in place")}, nil
	case "delete":
		if loser.archived {
			return []Step{{
				Kind:         KindLeave,
				Source:       loser.result.Path,
				Member:       loser.result.Member,
				Reason:       "duplicate archive member left in source archive",
				System:       loser.system,
				Header:       loser.result.Header,
				Audit:        loser.result.Audit,
				PreserveDump: true,
			}}, nil
		}
		return []Step{{
			Kind:         KindDelete,
			Source:       loser.result.Path,
			Reason:       "duplicate deleted",
			System:       loser.system,
			Header:       loser.result.Header,
			Audit:        loser.result.Audit,
			PreserveDump: true,
		}}, nil
	default: // move
		dir := filepath.Join(outDir, "duplicates")
		if loser.system != "" {
			if folder, err := cfg.Folder(loser.system); err == nil && folder != "" {
				dir = filepath.Join(dir, folder)
			}
		}
		name := destROMName(loser)
		if loser.archived && loser.result.Member == "" {
			name = safeBase(loser.result.Path)
		}
		var dest string
		var err error
		if cfg.MultiDuplicatePolicy == "delete_extras" {
			dest = filepath.Join(dir, name)
			if owner, ok := claimed[dest]; ok && owner != loser.digest {
				if loser.archived {
					return []Step{leaveStep(loser, "extra duplicate archive member left in place")}, nil
				}
				return []Step{{
					Kind:         KindDelete,
					Source:       loser.result.Path,
					Reason:       "extra duplicate deleted",
					System:       loser.system,
					Header:       loser.result.Header,
					Audit:        loser.result.Audit,
					PreserveDump: true,
				}}, nil
			}
			if _, statErr := os.Stat(dest); statErr == nil {
				if loser.archived {
					return []Step{leaveStep(loser, "extra duplicate archive member left in place")}, nil
				}
				return []Step{{
					Kind:         KindDelete,
					Source:       loser.result.Path,
					Reason:       "extra duplicate deleted",
					System:       loser.system,
					PreserveDump: true,
				}}, nil
			}
			claimed[dest] = loser.digest
		} else {
			dest, err = uniqueDest(dir, name, claimed, loser.digest+"#dup#"+loser.result.DisplayPath())
			if err != nil {
				return nil, err
			}
		}
		if err := insideDir(outDir, dest); err != nil {
			return nil, err
		}
		kind := KindCopy
		if loser.archived {
			kind = KindExtract
		} else if action == "move" {
			kind = KindMove
		}
		return []Step{{
			Kind:         kind,
			Source:       loser.result.Path,
			Member:       loser.result.Member,
			Dest:         dest,
			Reason:       "duplicate",
			System:       loser.system,
			Header:       loser.result.Header,
			Audit:        loser.result.Audit,
			PreserveDump: true,
		}}, nil
	}
}

func planUnmatched(cfg config.File, action, outDir string, d dump, claimed map[string]string) ([]Step, error) {
	if cfg.UnmatchedPolicy != "move" {
		return []Step{leaveStep(d, "unmatched left in place")}, nil
	}
	folder, err := destFolder(cfg, outDir, d.system, true)
	if err != nil {
		return nil, err
	}
	name := safeBase(d.result.Member)
	if d.result.Member == "" {
		name = safeBase(d.result.Path)
	}
	dest, err := uniqueDest(folder, name, claimed, d.digest+"#unk#"+d.result.DisplayPath())
	if err != nil {
		return nil, err
	}
	if err := insideDir(outDir, dest); err != nil {
		return nil, err
	}
	kind := KindCopy
	if d.archived {
		kind = KindExtract
	} else if action == "move" {
		kind = KindMove
	}
	return []Step{{
		Kind:         kind,
		Source:       d.result.Path,
		Member:       d.result.Member,
		Dest:         dest,
		Reason:       "unmatched",
		System:       d.system,
		Header:       d.result.Header,
		Audit:        d.result.Audit,
		PreserveDump: true,
	}}, nil
}

func leftoverMoves(dumps []dump, steps []Step, handled map[string]bool) []Step {
	consumed := map[string]bool{}
	kept := map[string]bool{}
	for _, step := range steps {
		switch step.Kind {
		case KindMove, KindDelete:
			if step.Member == "" {
				consumed[step.Source] = true
			}
		case KindLeave:
			kept[step.Source] = true
		case KindCopy:
			if step.Member != "" {
				kept[step.Source] = true
			}
		}
	}
	var extra []Step
	seen := map[string]bool{}
	for _, d := range dumps {
		if d.result.Member == "" {
			continue
		}
		src := d.result.Path
		if seen[src] || kept[src] || consumed[src] {
			continue
		}
		// Whole-archive move already recorded.
		movedWhole := false
		for _, step := range steps {
			if step.Source == src && step.Member == "" && (step.Kind == KindMove || step.Kind == KindCopy) {
				movedWhole = true
				break
			}
		}
		if movedWhole {
			seen[src] = true
			continue
		}
		allHandled := true
		for _, other := range dumps {
			if other.result.Path != src {
				continue
			}
			if !handled[other.result.DisplayPath()] {
				allHandled = false
				break
			}
			// leave means the source archive must stay
			for _, step := range steps {
				if step.Source == src && step.Member == other.result.Member && step.Kind == KindLeave {
					allHandled = false
				}
			}
		}
		if allHandled {
			extra = append(extra, Step{
				Kind:         KindDelete,
				Source:       src,
				Reason:       "source archive emptied by move",
				PreserveDump: true,
			})
		}
		seen[src] = true
	}
	return extra
}

func destFolder(cfg config.File, outDir, systemID string, unknown bool) (string, error) {
	if systemID == "" {
		if unknown {
			return filepath.Join(outDir, "unknown"), nil
		}
		return "", fmt.Errorf("could not determine system folder")
	}
	folder, err := cfg.Folder(systemID)
	if err != nil {
		if unknown {
			return filepath.Join(outDir, "unknown"), nil
		}
		return "", err
	}
	if unknown {
		return filepath.Join(outDir, folder, "unknown"), nil
	}
	return filepath.Join(outDir, folder), nil
}

func destROMName(d dump) string {
	if discImagePath(d.result.Path) {
		return safeBase(d.result.Path)
	}
	if d.result.Selected != nil && d.result.Selected.ROM != nil && d.result.Selected.ROM.Name != "" {
		return safeBase(d.result.Selected.ROM.Name)
	}
	if d.result.Member != "" {
		return safeBase(d.result.Member)
	}
	return safeBase(d.result.Path)
}

func leaveStep(d dump, reason string) Step {
	if reason == "" {
		reason = "left in place"
	}
	return Step{
		Kind:         KindLeave,
		Source:       d.result.Path,
		Member:       d.result.Member,
		Reason:       reason,
		System:       d.system,
		Header:       d.result.Header,
		Audit:        d.result.Audit,
		PreserveDump: true,
	}
}

func archiveStep(kind string, winner dump, dest, format, reason string) Step {
	return Step{
		Kind:         kind,
		Source:       winner.result.Path,
		Dest:         dest,
		Reason:       reason,
		System:       winner.system,
		Format:       format,
		Header:       winner.result.Header,
		Audit:        winner.result.Audit,
		PreserveDump: true,
	}
}

func formatOr(values ...string) string {
	for _, value := range values {
		if value != "" && value != "none" {
			return value
		}
	}
	return "none"
}

func asSortError(err error, path, member string) *Error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		return e
	}
	return &Error{Path: path, Member: member, Err: err}
}

// Apply executes a plan. Dry-run plans return immediately without writing.
func Apply(plan *Plan) error {
	if plan == nil {
		return fmt.Errorf("missing sort plan")
	}
	if plan.DryRun {
		return nil
	}
	for _, step := range plan.Steps {
		if err := applyStep(step); err != nil {
			return wrapPath(step.Source, step.Member, err)
		}
	}
	return nil
}

func applyStep(step Step) error {
	switch step.Kind {
	case KindLeave, KindSkip:
		return nil
	case KindDelete:
		if step.Source == "" {
			return fmt.Errorf("delete missing source")
		}
		if err := os.Remove(step.Source); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case KindCopy, KindMove:
		if step.Member != "" {
			data, err := readDump(step.Source, step.Member)
			if err != nil {
				return err
			}
			if err := writeBytes(step.Dest, data); err != nil {
				return err
			}
			return nil
		}
		if step.Kind == KindMove {
			if samePath(step.Source, step.Dest) {
				return nil
			}
			return movePath(step.Source, step.Dest)
		}
		if samePath(step.Source, step.Dest) {
			return nil
		}
		return copyFile(step.Source, step.Dest)
	case KindExtract:
		data, err := readDump(step.Source, step.Member)
		if err != nil {
			return err
		}
		return writeBytes(step.Dest, data)
	case KindArchive:
		romName := safeBase(step.Member)
		if len(step.Members) > 0 {
			romName = safeBase(step.Members[0])
		}
		if romName == "rom" && step.Member == "" {
			romName = safeBase(step.Source)
		}
		data, err := readDump(step.Source, step.Member)
		if err != nil {
			return err
		}
		format := step.Format
		if format == "" || format == "none" {
			format = strings.TrimPrefix(filepath.Ext(step.Dest), ".")
		}
		if len(step.Members) > 1 && step.Member == "" {
			var members []archiveMember
			dir := filepath.Dir(step.Source)
			for _, name := range step.Members {
				src := name
				if !filepath.IsAbs(name) {
					src = filepath.Join(dir, name)
				}
				payload, err := os.ReadFile(src)
				if err != nil {
					return err
				}
				members = append(members, archiveMember{Name: filepath.Base(name), Data: payload})
			}
			return writeArchive(step.Dest, format, members)
		}
		return writeArchive(step.Dest, format, []archiveMember{{Name: romName, Data: data}})
	default:
		return fmt.Errorf("unknown sort action %q", step.Kind)
	}
}
