// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package playlist

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/IMetZach/yakipulse/internal/match"
	romsort "github.com/IMetZach/yakipulse/internal/sort"
)

// DirName is the output subdirectory that holds generated playlists.
const DirName = "playlists"

// FromPlan builds RetroArch playlists for matched dumps that the sort
// plan placed in the output directory. Duplicate, filtered, and unmatched
// dumps are omitted. Dump bytes are not read or rewritten.
func FromPlan(plan *romsort.Plan) ([]Result, error) {
	if plan == nil {
		return nil, fmt.Errorf("missing sort plan")
	}
	if plan.Match == nil {
		return []Result{}, nil
	}

	type placed struct {
		dest   string
		system string
	}
	bySource := map[string]placed{}
	for _, step := range plan.Steps {
		if step.Dest == "" {
			continue
		}
		if !placedMatch(step.Reason) {
			continue
		}
		key := step.Source
		if step.Member != "" {
			key = step.Source + "!" + step.Member
		}
		bySource[key] = placed{dest: step.Dest, system: step.System}
		if step.Member == "" {
			bySource[step.Source] = placed{dest: step.Dest, system: step.System}
		}
	}

	m3us, err := M3UFromPlan(plan)
	if err != nil {
		return nil, err
	}
	m3uByDest := map[string]M3U{}
	for _, list := range m3us {
		for _, dest := range list.MemberDests {
			m3uByDest[CleanPath(dest)] = list
		}
		for _, dest := range list.DiscDests {
			m3uByDest[CleanPath(dest)] = list
		}
	}

	grouped := map[string]*File{}
	order := []string{}
	seenItem := map[string]bool{}
	seenM3U := map[string]bool{}

	for _, res := range plan.Match.Results {
		if res.Status != match.StatusMatched || res.Selected == nil {
			continue
		}
		info, ok := bySource[res.DisplayPath()]
		if !ok {
			info, ok = bySource[res.Path]
		}
		if !ok || info.dest == "" {
			continue
		}

		datName := ""
		if res.Selected.Datafile != nil {
			datName = res.Selected.Datafile.Header.Name
			if datName == "" {
				datName = res.Selected.Datafile.Header.SystemHint
			}
		}
		db := DBName(datName, info.system)
		path := playlistPath(info.dest, info.system, res)
		label := itemLabel(res, path)
		crc := itemCRC(res)
		if list, ok := m3uByDest[CleanPath(info.dest)]; ok {
			path = CleanPath(list.Path)
			if title := CleanLabel(list.Title); title != "" {
				label = title
			}
			m3uKey := db + "\x00" + path
			if seenM3U[m3uKey] {
				continue
			}
			seenM3U[m3uKey] = true
		}
		itemKey := db + "\x00" + path + "\x00" + label
		if seenItem[itemKey] {
			continue
		}
		seenItem[itemKey] = true

		file, exists := grouped[db]
		if !exists {
			created := NewFile()
			file = &created
			grouped[db] = file
			order = append(order, db)
		}
		file.Items = append(file.Items, Item{
			Path:     path,
			Label:    label,
			CorePath: Detect,
			CoreName: Detect,
			CRC32:    crc,
			DBName:   db,
		})
	}

	sort.Strings(order)
	outDir := filepath.Join(plan.Output, DirName)
	results := make([]Result, 0, len(order))
	for _, db := range order {
		file := grouped[db]
		sort.SliceStable(file.Items, func(i, j int) bool {
			if file.Items[i].Label != file.Items[j].Label {
				return file.Items[i].Label < file.Items[j].Label
			}
			return file.Items[i].Path < file.Items[j].Path
		})
		results = append(results, Result{
			Path:   filepath.Join(outDir, db),
			DBName: db,
			File:   *file,
		})
	}
	return results, nil
}

// WriteAll writes every playlist result. Dry-run callers skip this.
func WriteAll(results []Result) error {
	for _, result := range results {
		if err := Write(result.Path, result.File); err != nil {
			return err
		}
	}
	return nil
}

func placedMatch(reason string) bool {
	switch reason {
	case "matched", "matched archive", "matched disc image", "matched disc set":
		return true
	default:
		return false
	}
}

func playlistPath(dest, system string, res match.Result) string {
	dest = CleanPath(dest)
	ext := strings.ToLower(filepath.Ext(dest))
	if ext != ".zip" && ext != ".7z" {
		return dest
	}
	if isArcade(system) {
		return dest
	}
	member := ""
	if res.Selected != nil && res.Selected.ROM != nil {
		member = res.Selected.ROM.Name
	}
	if member == "" {
		member = res.Member
	}
	member = strings.TrimSpace(filepath.Base(strings.ReplaceAll(member, "\\", "/")))
	if member == "" || member == "." {
		return dest
	}
	return dest + "#" + member
}

func itemLabel(res match.Result, fallbackPath string) string {
	if res.Selected != nil && res.Selected.Game != nil {
		if label := CleanLabel(res.Selected.Game.Description); label != "" {
			return label
		}
		if label := CleanLabel(res.Selected.Game.Name); label != "" {
			return label
		}
	}
	base := filepath.Base(strings.ReplaceAll(fallbackPath, "\\", "/"))
	if i := strings.Index(base, "#"); i >= 0 {
		base = base[i+1:]
	}
	ext := filepath.Ext(base)
	return CleanLabel(strings.TrimSuffix(base, ext))
}

func itemCRC(res match.Result) string {
	if res.Selected != nil && res.Selected.ROM != nil && res.Selected.ROM.CRC32 != "" {
		return FormatCRC(res.Selected.ROM.CRC32)
	}
	if res.Selected != nil && res.Selected.Digest.CRC32 != "" {
		return FormatCRC(res.Selected.Digest.CRC32)
	}
	if res.Header.Skip > 0 && res.Payload.CRC32 != "" {
		return FormatCRC(res.Payload.CRC32)
	}
	return FormatCRC(res.Digest.CRC32)
}

func isArcade(systemID string) bool {
	switch strings.ToLower(strings.TrimSpace(systemID)) {
	case "mame", "fbneo", "neogeo":
		return true
	default:
		return false
	}
}
