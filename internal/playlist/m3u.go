// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package playlist

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/IMetZach/yakipulse/internal/disc"
	romsort "github.com/IMetZach/yakipulse/internal/sort"
)

// M3U is one planned or written multi-disc playlist.
type M3U struct {
	Path        string
	Title       string
	System      string
	Entries     []string
	DiscDests   []string
	MemberDests []string
}

// M3UFromPlan groups matched multi-disc dumps from a sort plan and
// builds .m3u playlists with clean relative paths. Dump bytes are not
// read or rewritten.
func M3UFromPlan(plan *romsort.Plan) ([]M3U, error) {
	if plan == nil {
		return nil, fmt.Errorf("missing sort plan")
	}
	places := collectM3UPlaces(plan)
	groups := map[string][]m3uPlace{}
	order := []string{}
	for _, place := range places {
		key := place.system + "\x00" + disc.GroupKey(place.title)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], place)
	}
	sort.Strings(order)
	var out []M3U
	for _, key := range order {
		members := uniqueM3UPlaces(groups[key])
		if len(members) < 2 {
			continue
		}
		sort.SliceStable(members, func(i, j int) bool {
			if members[i].number != members[j].number {
				return members[i].number < members[j].number
			}
			return members[i].entryDest < members[j].entryDest
		})
		title := members[0].title
		dir := filepath.Dir(members[0].entryDest)
		path := filepath.Join(dir, safeM3UFile(title))
		if filepath.Base(dir) == safeM3UFile(title) {
			path = filepath.Join(dir, safeM3UFile(title))
		} else if strings.HasSuffix(strings.ToLower(filepath.Base(dir)), ".m3u") {
			path = filepath.Join(dir, filepath.Base(dir))
		}
		list := M3U{Path: path, Title: title, System: members[0].system}
		seenMember := map[string]bool{}
		for _, member := range members {
			rel, err := relativeEntry(dir, member.entryDest)
			if err != nil {
				return nil, err
			}
			list.Entries = append(list.Entries, rel)
			list.DiscDests = append(list.DiscDests, member.entryDest)
			for _, dest := range member.memberDests {
				if dest == "" || seenMember[dest] {
					continue
				}
				seenMember[dest] = true
				list.MemberDests = append(list.MemberDests, dest)
			}
		}
		out = append(out, list)
	}
	return out, nil
}

// WriteM3U writes one .m3u file, creating the parent directory.
func WriteM3U(list M3U) error {
	if list.Path == "" {
		return fmt.Errorf("m3u path is empty")
	}
	if len(list.Entries) == 0 {
		return fmt.Errorf("m3u %s has no discs", list.Path)
	}
	var b strings.Builder
	for _, entry := range list.Entries {
		entry = CleanPath(entry)
		if entry == "" {
			return fmt.Errorf("m3u %s has an empty disc path", list.Path)
		}
		b.WriteString(entry)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(list.Path), dirMode); err != nil {
		return err
	}
	tmp := list.Path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), fileMode); err != nil {
		return err
	}
	if err := os.Rename(tmp, list.Path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(list.Path, fileMode)
}

// WriteM3Us writes every multi-disc playlist. Dry-run callers skip this.
func WriteM3Us(lists []M3U) error {
	for _, list := range lists {
		if err := WriteM3U(list); err != nil {
			return err
		}
	}
	return nil
}

// EncodeM3U returns the playlist body.
func EncodeM3U(list M3U) string {
	var b strings.Builder
	for _, entry := range list.Entries {
		b.WriteString(CleanPath(entry))
		b.WriteByte('\n')
	}
	return b.String()
}

type m3uPlace struct {
	entryDest   string
	memberDests []string
	system      string
	title       string
	number      int
}

func collectM3UPlaces(plan *romsort.Plan) []m3uPlace {
	byDir := map[string][]romsort.Step{}
	for _, step := range plan.Steps {
		if step.Dest == "" {
			continue
		}
		if step.Reason != "matched" && step.Reason != "matched archive" && step.Reason != "matched disc image" && step.Reason != "matched disc set" {
			continue
		}
		dir := filepath.Dir(step.Dest)
		byDir[dir] = append(byDir[dir], step)
	}
	var places []m3uPlace
	for _, steps := range byDir {
		entries := m3uEntries(steps)
		for _, entry := range entries {
			marker, ok := m3uMarker(entry)
			if !ok {
				continue
			}
			place := m3uPlace{
				entryDest: entry.Dest,
				system:    entry.System,
				title:     marker.Title,
				number:    marker.Number,
			}
			place.memberDests = m3uMembers(steps, entry)
			places = append(places, place)
		}
	}
	return places
}

func m3uEntries(steps []romsort.Step) []romsort.Step {
	var sheets, images []romsort.Step
	hasSheet := false
	for _, step := range steps {
		ext := strings.ToLower(filepath.Ext(step.Dest))
		if ext == ".cue" || ext == ".gdi" {
			sheets = append(sheets, step)
			hasSheet = true
		}
	}
	if hasSheet {
		return sheets
	}
	for _, step := range steps {
		ext := strings.ToLower(filepath.Ext(step.Dest))
		if disc.ImageExt(ext) || ext == ".zip" || ext == ".7z" {
			images = append(images, step)
		}
	}
	return images
}

func m3uMembers(steps []romsort.Step, entry romsort.Step) []string {
	ext := strings.ToLower(filepath.Ext(entry.Dest))
	if ext != ".cue" && ext != ".gdi" {
		return []string{entry.Dest}
	}
	stem := strings.TrimSuffix(filepath.Base(entry.Dest), filepath.Ext(entry.Dest))
	var dests []string
	for _, step := range steps {
		base := filepath.Base(step.Dest)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if strings.EqualFold(base, filepath.Base(entry.Dest)) || strings.HasPrefix(strings.ToLower(name), strings.ToLower(stem)) {
			dests = append(dests, step.Dest)
			continue
		}
		if step.Reason == "matched disc set" && filepath.Dir(step.Dest) == filepath.Dir(entry.Dest) {
			if marker, ok := m3uMarker(step); ok {
				entryMarker, _ := m3uMarker(entry)
				if marker.Number != entryMarker.Number {
					continue
				}
			}
			dests = append(dests, step.Dest)
		}
	}
	if len(dests) == 0 {
		return []string{entry.Dest}
	}
	return dests
}

func m3uMarker(step romsort.Step) (disc.Marker, bool) {
	if marker, ok := disc.ParseMarker(filepath.Base(step.Dest)); ok {
		return marker, true
	}
	if marker, ok := disc.ParseMarker(filepath.Base(step.Source)); ok {
		return marker, true
	}
	return disc.Marker{}, false
}

func uniqueM3UPlaces(places []m3uPlace) []m3uPlace {
	seen := map[int]m3uPlace{}
	var order []int
	for _, place := range places {
		if prev, ok := seen[place.number]; ok {
			prev.memberDests = append(prev.memberDests, place.memberDests...)
			seen[place.number] = prev
			continue
		}
		seen[place.number] = place
		order = append(order, place.number)
	}
	out := make([]m3uPlace, 0, len(order))
	for _, n := range order {
		out = append(out, seen[n])
	}
	return out
}

func relativeEntry(dir, dest string) (string, error) {
	rel, err := filepath.Rel(dir, dest)
	if err != nil {
		return "", err
	}
	rel = CleanPath(rel)
	if rel == "" || strings.HasPrefix(rel, "../") {
		return CleanPath(filepath.Base(dest)), nil
	}
	return rel, nil
}

func safeM3UFile(title string) string {
	title = strings.TrimSpace(title)
	title = strings.ReplaceAll(title, "/", "-")
	title = strings.ReplaceAll(title, "\\", "-")
	if title == "" || title == "." || title == ".." {
		title = "game"
	}
	if !strings.HasSuffix(strings.ToLower(title), ".m3u") {
		title += ".m3u"
	}
	return title
}
