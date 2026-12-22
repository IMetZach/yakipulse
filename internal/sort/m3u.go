// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/disc"
)

type discPlace struct {
	stepIndexes []int
	entryDest   string
	system      string
	title       string
	number      int
	folder      string
}

// applyMultiDiscLayout moves matched multi-disc dumps into a
// <Game>.m3u/ folder when the Batocera / ES-DE subfolder layout is on.
// Flat layout leaves discs beside a sibling .m3u written later.
func applyMultiDiscLayout(plan *Plan, cfg config.File) {
	if plan == nil || !cfg.UseM3USubfolder() {
		return
	}
	places := collectDiscPlaces(plan)
	groups := map[string][]discPlace{}
	order := []string{}
	for _, place := range places {
		key := place.system + "\x00" + disc.GroupKey(place.title)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], place)
	}
	for _, key := range order {
		members := uniqueDiscPlaces(groups[key])
		if len(members) < 2 {
			continue
		}
		title := members[0].title
		folder, err := destFolder(cfg, plan.Output, members[0].system, false)
		if err != nil || folder == "" {
			folder = members[0].folder
		}
		if folder == "" {
			continue
		}
		destDir := filepath.Join(folder, safeM3UName(title)+".m3u")
		if err := insideDir(plan.Output, destDir); err != nil {
			continue
		}
		for _, member := range members {
			for _, idx := range member.stepIndexes {
				step := &plan.Steps[idx]
				if step.Dest == "" {
					continue
				}
				step.Dest = filepath.Join(destDir, filepath.Base(step.Dest))
			}
		}
	}
}

func collectDiscPlaces(plan *Plan) []discPlace {
	byDestDir := map[string][]int{}
	for i, step := range plan.Steps {
		if step.Dest == "" {
			continue
		}
		if step.Reason != "matched" && step.Reason != "matched archive" && step.Reason != "matched disc image" && step.Reason != "matched disc set" {
			continue
		}
		dir := filepath.Dir(step.Dest)
		byDestDir[dir] = append(byDestDir[dir], i)
	}

	var places []discPlace
	seenEntry := map[string]bool{}
	for dir, indexes := range byDestDir {
		entries := entrySteps(plan.Steps, indexes)
		for _, idx := range entries {
			step := plan.Steps[idx]
			if seenEntry[step.Dest] {
				continue
			}
			marker, ok := markerForStep(step)
			if !ok {
				continue
			}
			seenEntry[step.Dest] = true
			place := discPlace{
				entryDest: step.Dest,
				system:    step.System,
				title:     marker.Title,
				number:    marker.Number,
				folder:    dir,
			}
			place.stepIndexes = memberIndexes(plan.Steps, indexes, step)
			places = append(places, place)
		}
	}
	return places
}

func entrySteps(steps []Step, indexes []int) []int {
	var sheets, images []int
	hasSheet := false
	for _, idx := range indexes {
		ext := strings.ToLower(filepath.Ext(steps[idx].Dest))
		if ext == ".cue" || ext == ".gdi" {
			sheets = append(sheets, idx)
			hasSheet = true
		}
	}
	if hasSheet {
		return sheets
	}
	for _, idx := range indexes {
		ext := strings.ToLower(filepath.Ext(steps[idx].Dest))
		if disc.ImageExt(ext) || ext == ".zip" || ext == ".7z" {
			images = append(images, idx)
		}
	}
	return images
}

func memberIndexes(steps []Step, indexes []int, entry Step) []int {
	ext := strings.ToLower(filepath.Ext(entry.Dest))
	if ext != ".cue" && ext != ".gdi" {
		return []int{indexOfDest(steps, indexes, entry.Dest)}
	}
	stem := strings.TrimSuffix(filepath.Base(entry.Dest), filepath.Ext(entry.Dest))
	var out []int
	for _, idx := range indexes {
		base := filepath.Base(steps[idx].Dest)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if strings.EqualFold(base, filepath.Base(entry.Dest)) || strings.HasPrefix(strings.ToLower(name), strings.ToLower(stem)) {
			out = append(out, idx)
			continue
		}
		if steps[idx].Reason == "matched disc set" && filepath.Dir(steps[idx].Dest) == filepath.Dir(entry.Dest) {
			// Multi-file cue sets keep original track names that may not
			// share the sheet stem. Keep every set member that landed
			// beside this sheet and is not claimed by another sheet.
			if !belongsToOtherSheet(steps, indexes, steps[idx], entry) {
				out = append(out, idx)
			}
		}
	}
	if len(out) == 0 {
		return []int{indexOfDest(steps, indexes, entry.Dest)}
	}
	return out
}

func belongsToOtherSheet(steps []Step, indexes []int, candidate, entry Step) bool {
	candMarker, candOK := markerForStep(candidate)
	entryMarker, entryOK := markerForStep(entry)
	if candOK && entryOK && candMarker.Number != entryMarker.Number {
		return true
	}
	for _, idx := range indexes {
		other := steps[idx]
		ext := strings.ToLower(filepath.Ext(other.Dest))
		if ext != ".cue" && ext != ".gdi" {
			continue
		}
		if other.Dest == entry.Dest {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(other.Dest), filepath.Ext(other.Dest))
		name := strings.TrimSuffix(filepath.Base(candidate.Dest), filepath.Ext(candidate.Dest))
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(stem)) {
			return true
		}
	}
	return false
}

func indexOfDest(steps []Step, indexes []int, dest string) int {
	for _, idx := range indexes {
		if steps[idx].Dest == dest {
			return idx
		}
	}
	if len(indexes) > 0 {
		return indexes[0]
	}
	return 0
}

func markerForStep(step Step) (disc.Marker, bool) {
	if marker, ok := disc.ParseMarker(filepath.Base(step.Dest)); ok {
		return marker, true
	}
	if marker, ok := disc.ParseMarker(filepath.Base(step.Source)); ok {
		return marker, true
	}
	return disc.Marker{}, false
}

func uniqueDiscPlaces(places []discPlace) []discPlace {
	seen := map[int]discPlace{}
	var order []int
	for _, place := range places {
		if _, ok := seen[place.number]; ok {
			continue
		}
		seen[place.number] = place
		order = append(order, place.number)
	}
	out := make([]discPlace, 0, len(order))
	for _, n := range order {
		out = append(out, seen[n])
	}
	return out
}

func safeM3UName(title string) string {
	title = strings.TrimSpace(title)
	title = strings.ReplaceAll(title, "/", "-")
	title = strings.ReplaceAll(title, "\\", "-")
	if title == "" || title == "." || title == ".." {
		return "game"
	}
	return title
}

func discImagePath(path string) bool {
	return disc.ImageExt(filepath.Ext(path))
}
