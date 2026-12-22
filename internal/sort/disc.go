// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/disc"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/match"
)

func discContainer(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	prefix := make([]byte, 16)
	n, _ := f.Read(prefix)
	return disc.Container(disc.Detect(path, prefix[:n]))
}

func planDiscContainer(cfg config.File, action, outDir string, winner dump, claimed map[string]string) ([]Step, error) {
	format, err := cfg.ArchiveFormat(winner.system)
	if err != nil {
		return nil, err
	}
	folder, err := destFolder(cfg, outDir, winner.system, false)
	if err != nil {
		return nil, err
	}
	name := safeBase(winner.result.Path)
	kind := KindCopy
	if format == "zip" || format == "7z" {
		name = stemName(name) + "." + format
		kind = KindArchive
	} else if action == "move" {
		kind = KindMove
	}
	fileDigest, _ := fileSHA1(winner.result.Path)
	dest, err := uniqueDest(folder, name, claimed, fileDigest)
	if err != nil {
		return nil, err
	}
	if err := insideDir(outDir, dest); err != nil {
		return nil, err
	}
	if kind != KindArchive && samePath(winner.result.Path, dest) {
		kind = KindSkip
	}
	step := Step{
		Kind:         kind,
		Source:       winner.result.Path,
		Dest:         dest,
		Reason:       "matched disc image",
		System:       winner.system,
		Format:       format,
		Header:       winner.result.Header,
		Audit:        winner.result.Audit,
		PreserveDump: true,
	}
	if kind == KindArchive {
		step.Members = []string{safeBase(winner.result.Path)}
	}
	steps := []Step{step}
	if action == "move" && kind == KindArchive {
		steps = append(steps, Step{
			Kind:         KindDelete,
			Source:       winner.result.Path,
			Reason:       "source removed after archive move",
			System:       winner.system,
			PreserveDump: true,
		})
	}
	return steps, nil
}

func preserveDiscSets(plan *Plan, dumps []dump, action string, cfg config.File, outDir string, claimed map[string]string) []Step {
	if plan == nil {
		return nil
	}
	root := plan.Source
	sets, err := disc.FindSets(root)
	if err != nil || len(sets) == 0 {
		return plan.Steps
	}
	matched := map[string]dump{}
	for _, d := range dumps {
		if d.result.Status == match.StatusMatched && d.result.Member == "" {
			matched[d.result.Path] = d
		}
	}
	steps := plan.Steps
	for _, set := range sets {
		var winner dump
		found := false
		for _, member := range set.Members {
			if d, ok := matched[member]; ok {
				winner = d
				found = true
				break
			}
		}
		if !found {
			continue
		}
		steps = rewriteSetSteps(steps, set, winner, action, cfg, outDir, claimed)
	}
	return steps
}

func rewriteSetSteps(steps []Step, set disc.Set, winner dump, action string, cfg config.File, outDir string, claimed map[string]string) []Step {
	format, err := cfg.ArchiveFormat(winner.system)
	if err != nil {
		format = "none"
	}
	folder, err := destFolder(cfg, outDir, winner.system, false)
	if err != nil {
		return steps
	}
	memberSet := map[string]bool{}
	for _, member := range set.Members {
		memberSet[member] = true
	}

	var kept []Step
	for _, step := range steps {
		if step.Member == "" && memberSet[step.Source] {
			if step.Dest != "" {
				delete(claimed, step.Dest)
			}
			continue
		}
		kept = append(kept, step)
	}

	if format == "zip" || format == "7z" {
		name := stemName(filepath.Base(set.Sheet)) + "." + format
		digest := setDigest(set)
		dest, err := uniqueDest(folder, name, claimed, digest)
		if err != nil {
			return steps
		}
		bases := make([]string, 0, len(set.Members))
		for _, member := range set.Members {
			bases = append(bases, filepath.Base(member))
		}
		kept = append(kept, Step{
			Kind:         KindArchive,
			Source:       set.Sheet,
			Dest:         dest,
			Reason:       "matched disc set",
			System:       winner.system,
			Format:       format,
			Members:      bases,
			PreserveDump: true,
		})
		if action == "move" {
			for _, member := range set.Members {
				kept = append(kept, Step{
					Kind:         KindDelete,
					Source:       member,
					Reason:       "source removed after archive move",
					System:       winner.system,
					PreserveDump: true,
				})
			}
		}
		return kept
	}

	kind := KindCopy
	if action == "move" {
		kind = KindMove
	}
	destDir := folder
	if setNeedsSubfolder(folder, set, claimed) {
		destDir = filepath.Join(folder, stemName(filepath.Base(set.Sheet)))
	}
	for _, member := range set.Members {
		dest := filepath.Join(destDir, filepath.Base(member))
		sum, _ := fileSHA1(member)
		if samePath(member, dest) {
			claimed[dest] = sum
			kept = append(kept, Step{Kind: KindSkip, Source: member, Dest: dest, Reason: "matched disc set", System: winner.system, PreserveDump: true})
			continue
		}
		if owner, ok := claimed[dest]; ok && owner != sum {
			destDir = filepath.Join(folder, stemName(filepath.Base(set.Sheet)))
			dest = filepath.Join(destDir, filepath.Base(member))
		}
		claimed[dest] = sum
		kept = append(kept, Step{
			Kind:         kind,
			Source:       member,
			Dest:         dest,
			Reason:       "matched disc set",
			System:       winner.system,
			PreserveDump: true,
		})
	}
	return kept
}

func setNeedsSubfolder(folder string, set disc.Set, claimed map[string]string) bool {
	for _, member := range set.Members {
		dest := filepath.Join(folder, filepath.Base(member))
		sum, _ := fileSHA1(member)
		if owner, ok := claimed[dest]; ok && owner != sum {
			return true
		}
		if _, err := os.Stat(dest); err == nil && !samePath(member, dest) {
			if existing, err := fileSHA1(dest); err != nil || existing != sum {
				return true
			}
		}
	}
	return false
}

func setDigest(set disc.Set) string {
	var parts []string
	for _, member := range set.Members {
		sum, err := fileSHA1(member)
		if err != nil {
			sum = member
		}
		parts = append(parts, sum)
	}
	item := hash.HashBytes([]byte(strings.Join(parts, "\n")), set.Sheet)
	return item.Digest.SHA1
}
