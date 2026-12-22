// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"fmt"

	"github.com/IMetZach/yakipulse/internal/dat"
)

type groupKey struct {
	datafile string
	parent   string
}

type groupMember struct {
	game    *dat.Game
	df      *dat.Datafile
	indexes []int
}

func applyOneG1R(out *Outcome, files []*dat.Datafile, opts Options) {
	if out == nil {
		return
	}
	catalog := newCatalog(files)
	groups := map[groupKey][]groupMember{}
	order := []groupKey{}
	groupIndex := map[groupKey]int{}
	byGame := map[string][2]int{}

	for i := range out.Results {
		res := &out.Results[i]
		if res.Status != StatusMatched || res.Selected == nil || res.Selected.Game == nil {
			continue
		}
		game := res.Selected.Game
		df := res.Selected.Datafile
		if game.IsBIOS || game.IsDevice {
			continue
		}
		parent := catalog.rootName(df, game)
		key := groupKey{datafile: datafileID(df), parent: parent}
		id := key.datafile + "\x00" + game.Name
		pos, ok := byGame[id]
		if !ok {
			if _, exists := groupIndex[key]; !exists {
				groupIndex[key] = len(order)
				order = append(order, key)
			}
			groups[key] = append(groups[key], groupMember{game: game, df: df})
			pos = [2]int{groupIndex[key], len(groups[key]) - 1}
			byGame[id] = pos
		}
		key = order[pos[0]]
		groups[key][pos[1]].indexes = append(groups[key][pos[1]].indexes, i)
	}

	for _, key := range order {
		members := groups[key]
		if len(members) == 0 {
			continue
		}
		winner := pickWinner(members, opts.Regions)
		for _, member := range members {
			if member.game.Name == winner.game.Name {
				for _, idx := range member.indexes {
					reselect(&out.Results[idx], winner.game)
				}
				continue
			}
			reason := fmt.Sprintf("1G1R kept %s", winner.game.Name)
			for _, idx := range member.indexes {
				res := &out.Results[idx]
				if keepForWinner(res, winner.game) {
					reselect(res, winner.game)
					continue
				}
				res.Status = StatusFiltered
				res.FilterReason = reason
			}
		}
	}
}

func pickWinner(members []groupMember, regions []string) groupMember {
	best := members[0]
	for _, member := range members[1:] {
		if winnerLess(member, best, regions) {
			best = member
		}
	}
	return best
}

func winnerLess(a, b groupMember, regions []string) bool {
	ar, br := regionRank(GameRegions(a.game), regions), regionRank(GameRegions(b.game), regions)
	if ar != br {
		return ar < br
	}
	ac, bc := dumpQuality(a), dumpQuality(b)
	if ac != bc {
		return ac > bc
	}
	aparent, bparent := a.game.CloneOf == "", b.game.CloneOf == ""
	if aparent != bparent {
		return aparent
	}
	return a.game.Name < b.game.Name
}

func dumpQuality(member groupMember) int {
	score := 0
	if len(member.indexes) > 0 {
		score += 2
	}
	if member.game == nil {
		return score
	}
	good, bad := 0, 0
	for _, rom := range member.game.ROMs {
		if rom.Disk {
			continue
		}
		switch rom.Status {
		case dat.StatusBaddump:
			bad++
		case dat.StatusNodump:
		default:
			good++
		}
	}
	if bad == 0 && good > 0 {
		score += 2
	}
	return score
}

func keepForWinner(res *Result, winner *dat.Game) bool {
	if res == nil || winner == nil {
		return false
	}
	for _, cand := range res.Candidates {
		if cand.Game != nil && cand.Game.Name == winner.Name {
			return true
		}
	}
	return false
}

func reselect(res *Result, game *dat.Game) {
	if res == nil || game == nil {
		return
	}
	for i := range res.Candidates {
		if res.Candidates[i].Game != nil && res.Candidates[i].Game.Name == game.Name {
			selected := res.Candidates[i]
			res.Selected = &selected
			res.Status = StatusMatched
			res.FilterReason = ""
			return
		}
	}
}

func datafileID(df *dat.Datafile) string {
	if df == nil {
		return ""
	}
	return df.DisplayPath()
}

type catalog struct {
	byDF map[string]map[string]*dat.Game
}

func newCatalog(files []*dat.Datafile) *catalog {
	c := &catalog{byDF: map[string]map[string]*dat.Game{}}
	for _, df := range files {
		if df == nil {
			continue
		}
		id := datafileID(df)
		games := map[string]*dat.Game{}
		for i := range df.Games {
			game := &df.Games[i]
			if _, exists := games[game.Name]; !exists {
				games[game.Name] = game
			}
		}
		c.byDF[id] = games
	}
	return c
}

func (c *catalog) game(df *dat.Datafile, name string) *dat.Game {
	if c == nil || name == "" {
		return nil
	}
	games := c.byDF[datafileID(df)]
	if games == nil {
		return nil
	}
	return games[name]
}

func (c *catalog) rootName(df *dat.Datafile, game *dat.Game) string {
	if game == nil {
		return ""
	}
	seen := map[string]bool{}
	cur := game
	for cur != nil && cur.CloneOf != "" {
		if seen[cur.Name] {
			break
		}
		seen[cur.Name] = true
		parent := c.game(df, cur.CloneOf)
		if parent == nil {
			return cur.CloneOf
		}
		cur = parent
	}
	if cur == nil {
		return game.Name
	}
	return cur.Name
}

func (c *catalog) rootGame(df *dat.Datafile, game *dat.Game) *dat.Game {
	name := c.rootName(df, game)
	if g := c.game(df, name); g != nil {
		return g
	}
	return game
}

func (c *catalog) descendants(df *dat.Datafile, root string) []*dat.Game {
	games := c.byDF[datafileID(df)]
	var out []*dat.Game
	for _, game := range games {
		if game.Name == root {
			continue
		}
		if c.rootName(df, game) == root {
			out = append(out, game)
		}
	}
	return out
}
