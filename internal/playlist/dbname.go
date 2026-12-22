// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package playlist

import (
	"path"
	"strings"
)

// libretro playlist names used as db_name so RetroArch can attach
// thumbnails and database metadata.
var systemDB = map[string]string{
	"nes":             "Nintendo - Nintendo Entertainment System.lpl",
	"fds":             "Nintendo - Family Computer Disk System.lpl",
	"snes":            "Nintendo - Super Nintendo Entertainment System.lpl",
	"n64":             "Nintendo - Nintendo 64.lpl",
	"gb":              "Nintendo - Game Boy.lpl",
	"gbc":             "Nintendo - Game Boy Color.lpl",
	"gba":             "Nintendo - Game Boy Advance.lpl",
	"virtualboy":      "Nintendo - Virtual Boy.lpl",
	"pokemini":        "Nintendo - Pokemon Mini.lpl",
	"satellaview":     "Nintendo - Satellaview.lpl",
	"megadrive":       "Sega - Mega Drive - Genesis.lpl",
	"mastersystem":    "Sega - Master System - Mark III.lpl",
	"gamegear":        "Sega - Game Gear.lpl",
	"sega32x":         "Sega - 32X.lpl",
	"sg1000":          "Sega - SG-1000.lpl",
	"megacd":          "Sega - Mega-CD - Sega CD.lpl",
	"pcengine":        "NEC - PC Engine - TurboGrafx 16.lpl",
	"supergrafx":      "NEC - PC Engine SuperGrafx.lpl",
	"atari2600":       "Atari - 2600.lpl",
	"atari7800":       "Atari - 7800.lpl",
	"lynx":            "Atari - Lynx.lpl",
	"wonderswan":      "Bandai - WonderSwan.lpl",
	"wonderswancolor": "Bandai - WonderSwan Color.lpl",
	"ngp":             "SNK - Neo Geo Pocket.lpl",
	"ngpc":            "SNK - Neo Geo Pocket Color.lpl",
	"neogeo":          "SNK - Neo Geo.lpl",
	"mame":            "MAME.lpl",
	"fbneo":           "FBNeo - Arcade Games.lpl",
	"colecovision":    "Coleco - ColecoVision.lpl",
	"intellivision":   "Mattel - Intellivision.lpl",
	"vectrex":         "GCE - Vectrex.lpl",
	"psx":             "Sony - PlayStation.lpl",
	"gamecube":        "Nintendo - GameCube.lpl",
	"3ds":             "Nintendo - Nintendo 3DS.lpl",
}

// CleanDBName keeps a single playlist filename ending in .lpl.
func CleanDBName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	if name == "." || name == "/" || name == "" {
		return ""
	}
	if !strings.HasSuffix(strings.ToLower(name), ".lpl") {
		name += ".lpl"
	}
	return name
}

// DBName chooses a RetroArch database name from the DAT header and the
// canonical system ID.
func DBName(datName, systemID string) string {
	datName = strings.TrimSpace(datName)
	if looksLikeLibretroName(datName) {
		return CleanDBName(datName)
	}
	if db, ok := systemDB[strings.ToLower(strings.TrimSpace(systemID))]; ok {
		return db
	}
	if datName != "" {
		return CleanDBName(datName)
	}
	if systemID != "" {
		return CleanDBName(systemID)
	}
	return "YakiPulse.lpl"
}

func looksLikeLibretroName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".lpl") {
		return true
	}
	if strings.EqualFold(name, "MAME") {
		return true
	}
	return strings.Contains(name, " - ")
}
