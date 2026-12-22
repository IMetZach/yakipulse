// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"fmt"
	"strings"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
)

// SetMode is a MAME/FBNeo ROM set layout.
type SetMode string

const (
	ModeFullNonmerged SetMode = "fullnonmerged"
	ModeNonmerged     SetMode = "nonmerged"
	ModeSplit         SetMode = "split"
	ModeMerged        SetMode = "merged"
)

// ParseSetMode validates a set mode name.
func ParseSetMode(value string) (SetMode, error) {
	switch SetMode(strings.ToLower(strings.TrimSpace(value))) {
	case ModeFullNonmerged, ModeNonmerged, ModeSplit, ModeMerged:
		return SetMode(strings.ToLower(strings.TrimSpace(value))), nil
	case "":
		return ModeSplit, nil
	default:
		return "", fmt.Errorf("set_mode %q is invalid (want fullnonmerged, nonmerged, split, merged)", value)
	}
}

// Role is why a ROM is required for a set.
type Role string

const (
	RoleGame   Role = "game"
	RoleParent Role = "parent"
	RoleClone  Role = "clone"
	RoleBIOS   Role = "bios"
	RoleDevice Role = "device"
)

// RequiredROM is one dump a set needs under the selected mode.
type RequiredROM struct {
	Game      string
	Name      string
	Size      int64
	CRC32     string
	MD5       string
	SHA1      string
	Status    dat.Status
	Merge     string
	Role      Role
	Placement string
	Optional  bool
	Present   bool
}

// GameSet is the completeness of one matched game under a set mode.
type GameSet struct {
	Datafile *dat.Datafile
	Game     *dat.Game
	Mode     SetMode
	Required []RequiredROM
	Missing  []RequiredROM
	Complete bool
}

// ExpandSet lists the ROMs required to consider game complete in mode.
func ExpandSet(df *dat.Datafile, game *dat.Game, mode SetMode) ([]RequiredROM, error) {
	mode, err := ParseSetMode(string(mode))
	if err != nil {
		return nil, err
	}
	if df == nil || game == nil {
		return nil, fmt.Errorf("missing datafile or game")
	}
	cat := newCatalog([]*dat.Datafile{df})
	return expandSet(cat, df, game, mode), nil
}

func expandSet(cat *catalog, df *dat.Datafile, game *dat.Game, mode SetMode) []RequiredROM {
	if game == nil {
		return nil
	}
	var required []RequiredROM
	seen := map[string]bool{}
	add := func(owner *dat.Game, rom dat.ROM, role Role, placement string) {
		if owner == nil {
			return
		}
		key := owner.Name + "\x00" + rom.Name + "\x00" + string(role)
		if seen[key] {
			return
		}
		seen[key] = true
		required = append(required, RequiredROM{
			Game:      owner.Name,
			Name:      rom.Name,
			Size:      rom.Size,
			CRC32:     rom.CRC32,
			MD5:       rom.MD5,
			SHA1:      rom.SHA1,
			Status:    rom.Status,
			Merge:     rom.Merge,
			Role:      role,
			Placement: placement,
			Optional:  rom.Status == dat.StatusNodump || rom.Disk,
		})
	}

	root := cat.rootGame(df, game)
	placement := game.Name
	if mode == ModeMerged && root != nil {
		placement = root.Name
	}

	switch mode {
	case ModeMerged:
		owner := root
		if owner == nil {
			owner = game
		}
		for _, rom := range owner.ROMs {
			add(owner, rom, RoleGame, owner.Name)
		}
		for _, clone := range cat.descendants(df, owner.Name) {
			for _, rom := range clone.ROMs {
				if rom.Merge != "" {
					continue
				}
				add(clone, rom, RoleClone, owner.Name)
			}
		}
	case ModeSplit:
		for _, rom := range game.ROMs {
			if rom.Merge != "" {
				continue
			}
			add(game, rom, RoleGame, game.Name)
		}
		if parent := parentGame(cat, df, game); parent != nil && parent.Name != game.Name && !parent.IsBIOS {
			for _, rom := range parent.ROMs {
				if rom.Merge != "" {
					continue
				}
				add(parent, rom, RoleParent, parent.Name)
			}
		}
	default:
		// nonmerged and fullnonmerged keep every ROM on the selected set.
		for _, rom := range game.ROMs {
			add(game, rom, RoleGame, game.Name)
		}
	}

	includeBIOSInGame := mode == ModeFullNonmerged
	for _, bios := range biosChain(cat, df, game) {
		place := bios.Name
		if includeBIOSInGame {
			place = placement
		}
		for _, rom := range bios.ROMs {
			add(bios, rom, RoleBIOS, place)
		}
	}

	devicePlacementGame := mode == ModeFullNonmerged
	for _, dev := range deviceChain(cat, df, game) {
		place := dev.Name
		if devicePlacementGame {
			place = placement
		}
		for _, rom := range dev.ROMs {
			add(dev, rom, RoleDevice, place)
		}
	}
	return required
}

func parentGame(cat *catalog, df *dat.Datafile, game *dat.Game) *dat.Game {
	if game == nil {
		return nil
	}
	if game.CloneOf != "" {
		if g := cat.game(df, game.CloneOf); g != nil {
			return g
		}
	}
	if game.RomOf != "" {
		if g := cat.game(df, game.RomOf); g != nil && !g.IsBIOS {
			return g
		}
	}
	return nil
}

func biosChain(cat *catalog, df *dat.Datafile, game *dat.Game) []*dat.Game {
	var out []*dat.Game
	seen := map[string]bool{}
	var walk func(*dat.Game)
	walk = func(cur *dat.Game) {
		if cur == nil {
			return
		}
		for _, name := range []string{cur.RomOf, cur.CloneOf} {
			if name == "" || seen[name] {
				continue
			}
			next := cat.game(df, name)
			if next == nil {
				continue
			}
			seen[name] = true
			if next.IsBIOS {
				out = append(out, next)
			}
			walk(next)
		}
	}
	if game != nil && game.IsBIOS {
		return nil
	}
	walk(game)
	return out
}

func deviceChain(cat *catalog, df *dat.Datafile, game *dat.Game) []*dat.Game {
	var out []*dat.Game
	seen := map[string]bool{}
	var walk func(*dat.Game)
	walk = func(cur *dat.Game) {
		if cur == nil {
			return
		}
		for _, name := range cur.DeviceRefs {
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			dev := cat.game(df, name)
			if dev == nil {
				continue
			}
			out = append(out, dev)
			walk(dev)
		}
	}
	walk(game)
	for _, bios := range biosChain(cat, df, game) {
		walk(bios)
	}
	if parent := parentGame(cat, df, game); parent != nil {
		walk(parent)
	}
	return out
}

func buildGameSets(out *Outcome, files []*dat.Datafile, opts Options) []GameSet {
	if out == nil {
		return nil
	}
	cat := newCatalog(files)
	present := presentIndex(out.Results)
	seen := map[string]bool{}
	var sets []GameSet
	for i := range out.Results {
		res := out.Results[i]
		if res.Status != StatusMatched || res.Selected == nil || res.Selected.Game == nil {
			continue
		}
		game := res.Selected.Game
		df := res.Selected.Datafile
		if game.IsBIOS || game.IsDevice {
			continue
		}
		id := datafileID(df) + "\x00" + game.Name
		if seen[id] {
			continue
		}
		seen[id] = true
		required := expandSet(cat, df, game, opts.SetMode)
		gs := GameSet{Datafile: df, Game: game, Mode: opts.SetMode, Required: required, Complete: true}
		for j := range gs.Required {
			rom := &gs.Required[j]
			rom.Present = romPresent(present, *rom)
			if !rom.Optional && !rom.Present {
				gs.Complete = false
				gs.Missing = append(gs.Missing, *rom)
			}
		}
		sets = append(sets, gs)
	}
	return sets
}

type hashPresence struct {
	sha1  map[string]bool
	md5   map[string]bool
	crc32 map[string]bool
}

func presentIndex(results []Result) hashPresence {
	idx := hashPresence{
		sha1:  map[string]bool{},
		md5:   map[string]bool{},
		crc32: map[string]bool{},
	}
	for _, res := range results {
		if res.Status != StatusMatched && res.Status != StatusFiltered {
			continue
		}
		for _, digest := range []hash.Digest{res.Digest, res.Payload} {
			if digest.SHA1 != "" {
				idx.sha1[strings.ToLower(digest.SHA1)] = true
			}
			if digest.MD5 != "" {
				idx.md5[strings.ToLower(digest.MD5)] = true
			}
			if digest.CRC32 != "" {
				idx.crc32[strings.ToLower(digest.CRC32)] = true
			}
		}
		if res.Selected != nil && res.Selected.ROM != nil {
			rom := res.Selected.ROM
			if rom.SHA1 != "" {
				idx.sha1[rom.SHA1] = true
			}
			if rom.MD5 != "" {
				idx.md5[rom.MD5] = true
			}
			if rom.CRC32 != "" {
				idx.crc32[rom.CRC32] = true
			}
		}
	}
	return idx
}

func romPresent(idx hashPresence, rom RequiredROM) bool {
	if rom.SHA1 != "" && idx.sha1[strings.ToLower(rom.SHA1)] {
		return true
	}
	if rom.MD5 != "" && idx.md5[strings.ToLower(rom.MD5)] {
		return true
	}
	if rom.CRC32 != "" && idx.crc32[strings.ToLower(rom.CRC32)] {
		return true
	}
	return false
}
