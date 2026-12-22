// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package standards maps canonical system IDs onto frontend ROM folder names.
//
// Built-in presets follow Batocera (es_systems.yml), EmulationStation DE
// (es_systems.xml), and OnionOS. A per-system override replaces the preset
// folder for that canonical ID. Folder names are a single path segment.
package standards

import (
	"fmt"
	"sort"
	"strings"
)

// Standard is a built-in folder-standard preset name.
type Standard string

const (
	// Batocera uses Batocera system short names (nes, megadrive, wswan, …).
	Batocera Standard = "batocera"
	// ESDE uses ES-DE / RetroPie / EmuDeck folder names (genesis, tg16, arcade, …).
	ESDE Standard = "es-de"
	// Onion uses OnionOS / Miyoo folder names (FC, SFC, MD, ARCADE, …).
	Onion Standard = "onion"
)

// System is one canonical platform and its folder name in each preset.
// An empty folder means that preset has no built-in mapping; callers must
// supply an override or skip the system.
type System struct {
	ID       string
	Name     string
	Batocera string
	ESDE     string
	Onion    string
}

// catalog is the Stage 1 cartridge and arcade set, plus the Stage 2 folders
// named in the design brief so later phases can resolve them without a
// schema change.
var catalog = []System{
	{ID: "nes", Name: "Nintendo Entertainment System", Batocera: "nes", ESDE: "nes", Onion: "FC"},
	{ID: "fds", Name: "Famicom Disk System", Batocera: "fds", ESDE: "fds", Onion: "FDS"},
	{ID: "snes", Name: "Super Nintendo Entertainment System", Batocera: "snes", ESDE: "snes", Onion: "SFC"},
	{ID: "n64", Name: "Nintendo 64", Batocera: "n64", ESDE: "n64"},
	{ID: "gb", Name: "Game Boy", Batocera: "gb", ESDE: "gb", Onion: "GB"},
	{ID: "gbc", Name: "Game Boy Color", Batocera: "gbc", ESDE: "gbc", Onion: "GBC"},
	{ID: "gba", Name: "Game Boy Advance", Batocera: "gba", ESDE: "gba", Onion: "GBA"},
	{ID: "virtualboy", Name: "Virtual Boy", Batocera: "virtualboy", ESDE: "virtualboy", Onion: "VB"},
	{ID: "pokemini", Name: "Pokémon Mini", Batocera: "pokemini", ESDE: "pokemini", Onion: "POKE"},
	{ID: "satellaview", Name: "Satellaview", Batocera: "satellaview", ESDE: "satellaview", Onion: "SATELLAVIEW"},
	{ID: "megadrive", Name: "Sega Mega Drive / Genesis", Batocera: "megadrive", ESDE: "genesis", Onion: "MD"},
	{ID: "mastersystem", Name: "Sega Master System", Batocera: "mastersystem", ESDE: "mastersystem", Onion: "MS"},
	{ID: "gamegear", Name: "Sega Game Gear", Batocera: "gamegear", ESDE: "gamegear", Onion: "GG"},
	{ID: "sega32x", Name: "Sega 32X", Batocera: "sega32x", ESDE: "sega32x", Onion: "THIRTYTWOX"},
	{ID: "sg1000", Name: "Sega SG-1000", Batocera: "sg1000", ESDE: "sg-1000", Onion: "SEGASGONE"},
	{ID: "megacd", Name: "Sega CD / Mega CD", Batocera: "megacd", ESDE: "segacd", Onion: "SEGACD"},
	{ID: "pcengine", Name: "PC Engine / TurboGrafx-16", Batocera: "pcengine", ESDE: "tg16", Onion: "PCE"},
	{ID: "supergrafx", Name: "PC Engine SuperGrafx", Batocera: "supergrafx", ESDE: "supergrafx", Onion: "SGFX"},
	{ID: "atari2600", Name: "Atari 2600", Batocera: "atari2600", ESDE: "atari2600", Onion: "ATARI"},
	{ID: "atari7800", Name: "Atari 7800", Batocera: "atari7800", ESDE: "atari7800", Onion: "SEVENTYEIGHTHUNDRED"},
	{ID: "lynx", Name: "Atari Lynx", Batocera: "lynx", ESDE: "atarilynx", Onion: "LYNX"},
	{ID: "wonderswan", Name: "WonderSwan", Batocera: "wswan", ESDE: "wonderswan", Onion: "WS"},
	{ID: "wonderswancolor", Name: "WonderSwan Color", Batocera: "wswanc", ESDE: "wonderswancolor", Onion: "WS"},
	{ID: "ngp", Name: "Neo Geo Pocket", Batocera: "ngp", ESDE: "ngp", Onion: "NGP"},
	{ID: "ngpc", Name: "Neo Geo Pocket Color", Batocera: "ngpc", ESDE: "ngpc", Onion: "NGP"},
	{ID: "neogeo", Name: "Neo Geo", Batocera: "neogeo", ESDE: "neogeo", Onion: "NEOGEO"},
	{ID: "mame", Name: "MAME", Batocera: "mame", ESDE: "arcade", Onion: "ARCADE"},
	{ID: "fbneo", Name: "FinalBurn Neo", Batocera: "fbneo", ESDE: "arcade", Onion: "FBNEO"},
	{ID: "colecovision", Name: "ColecoVision", Batocera: "colecovision", ESDE: "colecovision", Onion: "COLECO"},
	{ID: "intellivision", Name: "Intellivision", Batocera: "intellivision", ESDE: "intellivision", Onion: "INTELLIVISION"},
	{ID: "vectrex", Name: "Vectrex", Batocera: "vectrex", ESDE: "vectrex", Onion: "VECTREX"},
	{ID: "psx", Name: "Sony PlayStation", Batocera: "psx", ESDE: "psx", Onion: "PS"},
	{ID: "ps2", Name: "Sony PlayStation 2", Batocera: "ps2", ESDE: "ps2"},
	{ID: "psp", Name: "Sony PlayStation Portable", Batocera: "psp", ESDE: "psp"},
	{ID: "saturn", Name: "Sega Saturn", Batocera: "saturn", ESDE: "saturn"},
	{ID: "dreamcast", Name: "Sega Dreamcast", Batocera: "dreamcast", ESDE: "dreamcast"},
	{ID: "gamecube", Name: "Nintendo GameCube", Batocera: "gamecube", ESDE: "gc"},
	{ID: "wii", Name: "Nintendo Wii", Batocera: "wii", ESDE: "wii"},
	{ID: "3ds", Name: "Nintendo 3DS", Batocera: "3ds", ESDE: "n3ds"},
}

var byID map[string]System

func init() {
	byID = make(map[string]System, len(catalog))
	for _, sys := range catalog {
		byID[sys.ID] = sys
	}
}

// Standards returns the built-in preset names in display order.
func Standards() []Standard {
	return []Standard{Batocera, ESDE, Onion}
}

// ParseStandard accepts a preset name. Matching is case-insensitive.
func ParseStandard(name string) (Standard, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case string(Batocera):
		return Batocera, nil
	case string(ESDE), "esde", "emulationstation":
		return ESDE, nil
	case string(Onion), "onionos", "miyoo":
		return Onion, nil
	case "":
		return "", fmt.Errorf("folder standard is empty (want batocera, es-de, or onion)")
	default:
		return "", fmt.Errorf("unknown folder standard %q (want batocera, es-de, or onion)", name)
	}
}

// Systems returns a copy of the catalog sorted by canonical ID.
func Systems() []System {
	out := make([]System, len(catalog))
	copy(out, catalog)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Lookup returns the catalog entry for a canonical system ID.
func Lookup(id string) (System, bool) {
	sys, ok := byID[normalizeID(id)]
	return sys, ok
}

// Folder returns the preset folder for a canonical system ID.
// An empty result with a nil error means the preset has no mapping.
func Folder(standard Standard, id string) (string, error) {
	std, err := ParseStandard(string(standard))
	if err != nil {
		return "", err
	}
	sys, ok := Lookup(id)
	if !ok {
		return "", fmt.Errorf("unknown system %q", id)
	}
	return folderOf(std, sys), nil
}

// Resolve returns the destination folder for a system. A non-empty override
// for that canonical ID wins over the preset. The override must be a single
// path segment.
func Resolve(standard Standard, id string, overrides map[string]string) (string, error) {
	std, err := ParseStandard(string(standard))
	if err != nil {
		return "", err
	}
	canon := normalizeID(id)
	if canon == "" {
		return "", fmt.Errorf("system id is empty")
	}
	if override, ok := lookupOverride(overrides, canon); ok {
		if err := ValidateFolder(override); err != nil {
			return "", fmt.Errorf("folder override for %s: %w", canon, err)
		}
		return override, nil
	}
	sys, ok := Lookup(canon)
	if !ok {
		return "", fmt.Errorf("unknown system %q", id)
	}
	folder := folderOf(std, sys)
	if folder == "" {
		return "", fmt.Errorf("system %s has no %s folder; set a folders override", canon, std)
	}
	return folder, nil
}

// ValidateFolder rejects empty names, path separators, and . or ...
func ValidateFolder(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("folder name is empty")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("folder name %q is not allowed", name)
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("folder name %q must be a single path segment", name)
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("folder name contains a NUL byte")
	}
	return nil
}

// ValidateOverrides checks that every key is a known canonical ID and every
// value is a safe folder name.
func ValidateOverrides(overrides map[string]string) error {
	for id, folder := range overrides {
		canon := normalizeID(id)
		if _, ok := Lookup(canon); !ok {
			return fmt.Errorf("unknown system %q in folder overrides", id)
		}
		if err := ValidateFolder(folder); err != nil {
			return fmt.Errorf("folder override for %s: %w", canon, err)
		}
	}
	return nil
}

func folderOf(standard Standard, sys System) string {
	switch standard {
	case Batocera:
		return sys.Batocera
	case ESDE:
		return sys.ESDE
	case Onion:
		return sys.Onion
	default:
		return ""
	}
}

func lookupOverride(overrides map[string]string, canon string) (string, bool) {
	if len(overrides) == 0 {
		return "", false
	}
	if v, ok := overrides[canon]; ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v), true
	}
	for id, v := range overrides {
		if normalizeID(id) == canon && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

func normalizeID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}
