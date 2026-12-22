// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package match compares hashed ROM dumps against ingested DATs, applies
// 1G1R region preferences, and expands MAME/FBNeo set dependencies.
// Disc images are hashed from decoded tracks (.bin/.cue, .iso, .chd, .rvz,
// .cso, .pbp). Headers are never stripped or rewritten; match results keep
// the original digest, headerless payload digest, and header audit metadata.
package match

import (
	"path"
	"strings"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/header"
)

// Status is the outcome of matching one hashed dump.
type Status string

const (
	StatusMatched   Status = "matched"
	StatusUnmatched Status = "unmatched"
	StatusFiltered  Status = "filtered"
)

// HashKind records whether a match used the full-file digest or the
// headerless payload digest.
type HashKind string

const (
	HashFile    HashKind = "file"
	HashPayload HashKind = "payload"
)

// Algorithm is the checksum used to accept a match.
type Algorithm string

const (
	AlgoSHA1  Algorithm = "sha1"
	AlgoMD5   Algorithm = "md5"
	AlgoCRC32 Algorithm = "crc32"
)

// Options control matching, 1G1R, arcade set expansion, and header audit.
type Options struct {
	OneG1R       bool
	Regions      []string
	SetMode      SetMode
	AuditHeaders bool
}

// DefaultOptions returns 1G1R on, the default region list, split arcade
// sets, and header auditing enabled.
func DefaultOptions() Options {
	return Options{
		OneG1R:       true,
		Regions:      append([]string(nil), DefaultRegions...),
		SetMode:      ModeSplit,
		AuditHeaders: true,
	}
}

func (o Options) withDefaults() Options {
	if len(o.Regions) == 0 {
		o.Regions = append([]string(nil), DefaultRegions...)
	} else {
		regions := make([]string, 0, len(o.Regions))
		for _, region := range o.Regions {
			if canon := CanonicalRegion(region); canon != "" {
				regions = append(regions, canon)
			}
		}
		o.Regions = regions
	}
	if o.SetMode == "" {
		o.SetMode = ModeSplit
	}
	return o
}

// Candidate is one DAT ROM that matches a dump.
type Candidate struct {
	Datafile  *dat.Datafile
	Game      *dat.Game
	ROM       *dat.ROM
	HashKind  HashKind
	Algorithm Algorithm
	Digest    hash.Digest
}

// Result is the match outcome for one hashed file or archive member.
// The source file is never modified. Header and Audit describe the dump
// as it exists on disk.
type Result struct {
	Path         string
	Member       string
	Digest       hash.Digest
	Payload      hash.Digest
	Header       hash.Header
	Audit        *header.Report
	Status       Status
	Candidates   []Candidate
	Selected     *Candidate
	FilterReason string
}

// DisplayPath is the filesystem path, plus the archive member when present.
func (r Result) DisplayPath() string {
	if r.Member == "" {
		return r.Path
	}
	return r.Path + "!" + r.Member
}

// Outcome is the full matching result for a source path.
type Outcome struct {
	Root      string
	Options   Options
	Results   []Result
	Sets      []GameSet
	Errors    []*Error
	Skipped   []string
	Unmatched int
	Matched   int
	Filtered  int
}

// MatchItems matches already-hashed dumps against files. Header audit
// reports can be attached later; this function never rewrites dumps.
func MatchItems(items []hash.Item, files []*dat.Datafile, opts Options) *Outcome {
	opts = opts.withDefaults()
	set := dat.NewSet(files)
	out := &Outcome{Options: opts}
	for _, item := range items {
		out.Results = append(out.Results, matchItem(item, set, nil))
	}
	finish(out, files, opts)
	return out
}

func matchItem(item hash.Item, set *dat.Set, audit *header.Report) Result {
	res := Result{
		Path:    item.Path,
		Member:  item.Member,
		Digest:  item.Digest,
		Payload: item.Payload,
		Header:  item.Header,
		Audit:   audit,
		Status:  StatusUnmatched,
	}
	var candidates []Candidate
	if item.Header.Skip > 0 && item.Payload.Size > 0 && item.Payload != item.Digest {
		candidates = append(candidates, lookupDigest(set, item.Payload, HashPayload)...)
	}
	candidates = append(candidates, lookupDigest(set, item.Digest, HashFile)...)
	candidates = uniqueCandidates(candidates)
	rankCandidates(candidates, item)
	res.Candidates = candidates
	if len(candidates) > 0 {
		res.Status = StatusMatched
		selected := candidates[0]
		res.Selected = &selected
	}
	return res
}

func lookupDigest(set *dat.Set, digest hash.Digest, kind HashKind) []Candidate {
	if set == nil {
		return nil
	}
	try := []struct {
		algo Algorithm
		hits []dat.Hit
	}{
		{AlgoSHA1, set.LookupSHA1(digest.SHA1)},
		{AlgoMD5, set.LookupMD5(digest.MD5)},
		{AlgoCRC32, set.LookupCRC32(digest.CRC32)},
	}
	for _, step := range try {
		if len(step.hits) == 0 {
			continue
		}
		var out []Candidate
		for _, hit := range step.hits {
			if hit.ROM == nil || hit.Game == nil {
				continue
			}
			if hit.ROM.Status == dat.StatusNodump {
				continue
			}
			if !digestAgrees(digest, hit.ROM) {
				continue
			}
			out = append(out, Candidate{
				Datafile:  hit.Datafile,
				Game:      hit.Game,
				ROM:       hit.ROM,
				HashKind:  kind,
				Algorithm: step.algo,
				Digest:    digest,
			})
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func digestAgrees(digest hash.Digest, rom *dat.ROM) bool {
	if rom.Size > 0 && digest.Size > 0 && rom.Size != digest.Size {
		return false
	}
	if rom.SHA1 != "" && digest.SHA1 != "" && !strings.EqualFold(rom.SHA1, digest.SHA1) {
		return false
	}
	if rom.MD5 != "" && digest.MD5 != "" && !strings.EqualFold(rom.MD5, digest.MD5) {
		return false
	}
	if rom.CRC32 != "" && digest.CRC32 != "" && !strings.EqualFold(rom.CRC32, digest.CRC32) {
		return false
	}
	if rom.SHA1 == "" && rom.MD5 == "" && rom.CRC32 == "" {
		return false
	}
	return true
}

func uniqueCandidates(in []Candidate) []Candidate {
	seen := map[string]bool{}
	var out []Candidate
	for _, cand := range in {
		key := candidateKey(cand)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, cand)
	}
	return out
}

func candidateKey(c Candidate) string {
	df := ""
	if c.Datafile != nil {
		df = c.Datafile.DisplayPath()
	}
	game, rom := "", ""
	if c.Game != nil {
		game = c.Game.Name
	}
	if c.ROM != nil {
		rom = c.ROM.Name
	}
	return df + "\x00" + game + "\x00" + rom + "\x00" + string(c.HashKind)
}

func rankCandidates(cands []Candidate, item hash.Item) {
	base := fileBase(item)
	archive := archiveStem(item)
	for i := 0; i < len(cands); i++ {
		for j := i + 1; j < len(cands); j++ {
			if candidateLess(cands[j], cands[i], base, archive) {
				cands[i], cands[j] = cands[j], cands[i]
			}
		}
	}
}

func candidateLess(a, b Candidate, base, archive string) bool {
	as, bs := candidateScore(a, base, archive), candidateScore(b, base, archive)
	if as != bs {
		return as > bs
	}
	an, bn := "", ""
	if a.Game != nil {
		an = a.Game.Name
	}
	if b.Game != nil {
		bn = b.Game.Name
	}
	if an != bn {
		return an < bn
	}
	ar, br := "", ""
	if a.ROM != nil {
		ar = a.ROM.Name
	}
	if b.ROM != nil {
		br = b.ROM.Name
	}
	return ar < br
}

func candidateScore(c Candidate, base, archive string) int {
	score := 0
	if c.HashKind == HashPayload {
		score += 8
	}
	switch c.Algorithm {
	case AlgoSHA1:
		score += 4
	case AlgoMD5:
		score += 2
	}
	if c.ROM != nil && namesEqual(c.ROM.Name, base) {
		score += 16
	}
	if c.Game != nil && archive != "" && strings.EqualFold(c.Game.Name, archive) {
		score += 12
	}
	if c.Game != nil && c.Game.CloneOf == "" {
		score += 1
	}
	return score
}

func fileBase(item hash.Item) string {
	name := item.Member
	if name == "" {
		name = item.Path
	}
	name = strings.ReplaceAll(name, "\\", "/")
	return path.Base(name)
}

func archiveStem(item hash.Item) string {
	if item.Member == "" {
		return ""
	}
	base := path.Base(strings.ReplaceAll(item.Path, "\\", "/"))
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func namesEqual(a, b string) bool {
	return strings.EqualFold(path.Base(strings.ReplaceAll(a, "\\", "/")), path.Base(strings.ReplaceAll(b, "\\", "/")))
}

func finish(out *Outcome, files []*dat.Datafile, opts Options) {
	if opts.OneG1R {
		applyOneG1R(out, files, opts)
	}
	out.Sets = buildGameSets(out, files, opts)
	tally(out)
}

func tally(out *Outcome) {
	out.Matched, out.Unmatched, out.Filtered = 0, 0, 0
	for _, res := range out.Results {
		switch res.Status {
		case StatusMatched:
			out.Matched++
		case StatusFiltered:
			out.Filtered++
		default:
			out.Unmatched++
		}
	}
}
