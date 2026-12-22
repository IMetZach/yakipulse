// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/header"
	"github.com/IMetZach/yakipulse/internal/standards"
)

type datHint struct {
	needle string
	id     string
}

// Longer names first so "super nintendo" wins over "nintendo".
var datHints = []datHint{
	{"super nintendo entertainment system", "snes"},
	{"super nintendo", "snes"},
	{"super famicom", "snes"},
	{"nintendo entertainment system", "nes"},
	{"famicom disk system", "fds"},
	{"family computer disk", "fds"},
	{"nintendo 64", "n64"},
	{"game boy advance", "gba"},
	{"game boy color", "gbc"},
	{"game boy", "gb"},
	{"virtual boy", "virtualboy"},
	{"pokemon mini", "pokemini"},
	{"pokémon mini", "pokemini"},
	{"mega drive", "megadrive"},
	{"genesis", "megadrive"},
	{"master system", "mastersystem"},
	{"game gear", "gamegear"},
	{"sega 32x", "sega32x"},
	{"sg-1000", "sg1000"},
	{"mega cd", "megacd"},
	{"sega cd", "megacd"},
	{"pc engine", "pcengine"},
	{"turbografx", "pcengine"},
	{"supergrafx", "supergrafx"},
	{"atari 2600", "atari2600"},
	{"atari 7800", "atari7800"},
	{"atari lynx", "lynx"},
	{"wonderswan color", "wonderswancolor"},
	{"wonder swan color", "wonderswancolor"},
	{"wonderswan", "wonderswan"},
	{"wonder swan", "wonderswan"},
	{"neo geo pocket color", "ngpc"},
	{"neo-geo pocket color", "ngpc"},
	{"neo geo pocket", "ngp"},
	{"neo-geo pocket", "ngp"},
	{"neo geo", "neogeo"},
	{"neo-geo", "neogeo"},
	{"finalburn", "fbneo"},
	{"fbneo", "fbneo"},
	{"fb neo", "fbneo"},
	{"colecovision", "colecovision"},
	{"intellivision", "intellivision"},
	{"vectrex", "vectrex"},
	{"playstation 2", "ps2"},
	{"playstation portable", "psp"},
	{"playstation", "psx"},
	{"dreamcast", "dreamcast"},
	{"saturn", "saturn"},
	{"gamecube", "gamecube"},
	{"nintendo wii", "wii"},
	{"nintendo 3ds", "3ds"},
	{"mame", "mame"},
	{"famicom", "nes"},
	{"snes", "snes"},
	{"nes", "nes"},
}

var extSystems = map[string]string{
	".nes": "nes", ".fds": "fds", ".smc": "snes", ".sfc": "snes", ".swc": "snes",
	".fig": "snes", ".z64": "n64", ".v64": "n64", ".n64": "n64", ".gb": "gb",
	".gbc": "gbc", ".gba": "gba", ".vb": "virtualboy", ".md": "megadrive",
	".gen": "megadrive", ".smd": "megadrive", ".sms": "mastersystem",
	".gg": "gamegear", ".32x": "sega32x", ".sg": "sg1000", ".pce": "pcengine",
	".sgx": "supergrafx", ".a26": "atari2600", ".a78": "atari7800",
	".lnx": "lynx", ".lyx": "lynx", ".ws": "wonderswan", ".wsc": "wonderswancolor",
	".ngp": "ngp", ".ngc": "ngpc", ".col": "colecovision", ".int": "intellivision",
	".vec": "vectrex", ".rvz": "gamecube", ".cso": "psp", ".pbp": "psx",
	".gdi": "dreamcast",
}

func resolveSystem(df *dat.Datafile, audit *header.Report, dumpName, sourcePath string, cfgFolders map[string]string, standard string) string {
	if audit != nil {
		if id := canonSystem(audit.System); id != "" {
			return id
		}
	}
	if df != nil {
		if id := canonSystem(df.Header.SystemHint); id != "" {
			return id
		}
		if id := hintFromDATName(df.Header.SystemHint); id != "" {
			return id
		}
		if id := hintFromDATName(df.Header.Name); id != "" {
			return id
		}
		if id := hintFromDATName(df.Header.Description); id != "" {
			return id
		}
	}
	if id := systemFromName(dumpName); id != "" {
		return id
	}
	if id := systemFromName(sourcePath); id != "" {
		return id
	}
	return systemFromParent(sourcePath, standard, cfgFolders)
}

func canonSystem(value string) string {
	id := strings.ToLower(strings.TrimSpace(value))
	if id == "" {
		return ""
	}
	if _, ok := standards.Lookup(id); ok {
		return id
	}
	return ""
}

func hintFromDATName(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return ""
	}
	if id := canonSystem(lower); id != "" {
		return id
	}
	for _, hint := range datHints {
		if strings.Contains(lower, hint.needle) {
			return hint.id
		}
	}
	return ""
}

func systemFromName(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	return extSystems[ext]
}

func systemFromParent(sourcePath, standard string, overrides map[string]string) string {
	parent := strings.ToLower(filepath.Base(filepath.Dir(sourcePath)))
	if parent == "" || parent == "." || parent == string(filepath.Separator) {
		return ""
	}
	std, err := standards.ParseStandard(standard)
	if err != nil {
		std = standards.Batocera
	}
	for _, sys := range standards.Systems() {
		folder, err := standards.Resolve(std, sys.ID, overrides)
		if err != nil {
			continue
		}
		if strings.EqualFold(folder, parent) || strings.EqualFold(sys.ID, parent) {
			return sys.ID
		}
	}
	return ""
}

func isArcade(systemID string) bool {
	return systemID == "mame" || systemID == "fbneo" || systemID == "neogeo"
}
