// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"strings"
	"unicode"

	"github.com/IMetZach/yakipulse/internal/dat"
)

// DefaultRegions is the 1G1R region preference used when none is configured.
var DefaultRegions = []string{"USA", "Europe", "World", "Japan"}

var regionAliases = map[string]string{
	"usa": "USA", "us": "USA", "u": "USA", "ntsc-u": "USA", "ntscu": "USA",
	"europe": "Europe", "eur": "Europe", "e": "Europe", "eu": "Europe", "pal": "Europe",
	"japan": "Japan", "jpn": "Japan", "jp": "Japan", "j": "Japan", "ntsc-j": "Japan", "ntscj": "Japan",
	"world": "World", "w": "World",
	"asia": "Asia", "as": "Asia",
	"korea": "Korea", "kor": "Korea", "k": "Korea",
	"brazil": "Brazil", "bra": "Brazil", "b": "Brazil",
	"australia": "Australia", "aus": "Australia", "a": "Australia",
	"canada": "Canada", "can": "Canada",
	"france": "France", "fra": "France", "fr": "France", "f": "France",
	"germany": "Germany", "ger": "Germany", "de": "Germany", "g": "Germany",
	"spain": "Spain", "spa": "Spain", "es": "Spain", "s": "Spain",
	"italy": "Italy", "ita": "Italy", "i": "Italy",
	"china": "China", "chn": "China", "c": "China",
	"taiwan": "Taiwan", "twn": "Taiwan",
	"hong kong": "Hong Kong", "hk": "Hong Kong",
	"uk": "UK", "united kingdom": "UK",
	"netherlands": "Netherlands", "nl": "Netherlands",
	"sweden": "Sweden", "swe": "Sweden",
	"russia": "Russia", "rus": "Russia",
	"unknown": "Unknown",
}

// CanonicalRegion maps a DAT or preference token to a stable region name.
func CanonicalRegion(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	key := strings.ToLower(value)
	if canon, ok := regionAliases[key]; ok {
		return canon
	}
	return titleRegion(value)
}

// ParseRegions splits a comma-separated preference list into canonical names.
func ParseRegions(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(value, ",") {
		canon := CanonicalRegion(part)
		if canon == "" || seen[canon] {
			continue
		}
		seen[canon] = true
		out = append(out, canon)
	}
	return out
}

// GameRegions returns the canonical regions recorded for a game, from
// release metadata first and parenthetical name tags second.
func GameRegions(game *dat.Game) []string {
	if game == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(value string) {
		canon := CanonicalRegion(value)
		if canon == "" || seen[canon] {
			return
		}
		seen[canon] = true
		out = append(out, canon)
	}
	for _, rel := range game.Releases {
		for _, part := range splitRegionList(rel.Region) {
			add(part)
		}
	}
	for _, source := range []string{game.Description, game.Name} {
		for _, tag := range parentheticalTags(source) {
			for _, part := range splitRegionList(tag) {
				if _, ok := regionAliases[strings.ToLower(strings.TrimSpace(part))]; ok {
					add(part)
				}
			}
		}
	}
	return out
}

func splitRegionList(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == '/' || r == '+'
	})
	var out []string
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

func parentheticalTags(value string) []string {
	var tags []string
	start := -1
	for i, r := range value {
		switch r {
		case '(':
			start = i + 1
		case ')':
			if start >= 0 && start <= i {
				tags = append(tags, value[start:i])
			}
			start = -1
		}
	}
	return tags
}

func titleRegion(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	runes := []rune(strings.ToLower(value))
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func regionRank(regions, preference []string) int {
	if len(preference) == 0 {
		preference = DefaultRegions
	}
	best := len(preference) + 1
	for _, region := range regions {
		canon := CanonicalRegion(region)
		for i, pref := range preference {
			if CanonicalRegion(pref) == canon && i < best {
				best = i
			}
		}
	}
	return best
}
