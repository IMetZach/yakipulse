// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"strings"
	"sync"
)

// Hit is one ROM match from a hash lookup.
type Hit struct {
	Datafile *Datafile
	Game     *Game
	ROM      *ROM
}

// Index provides hash and name lookups for one datafile.
type Index struct {
	once   sync.Once
	df     *Datafile
	byCRC  map[string][]Hit
	byMD5  map[string][]Hit
	bySHA1 map[string][]Hit
	byName map[string]*Game
}

// Index returns the lookup index for d, building it on first use.
func (d *Datafile) Index() *Index {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.index == nil {
		d.index = &Index{df: d}
	}
	d.index.build()
	return d.index
}

func (idx *Index) build() {
	idx.once.Do(func() {
		idx.byCRC = map[string][]Hit{}
		idx.byMD5 = map[string][]Hit{}
		idx.bySHA1 = map[string][]Hit{}
		idx.byName = map[string]*Game{}
		if idx.df == nil {
			return
		}
		for i := range idx.df.Games {
			game := &idx.df.Games[i]
			if _, exists := idx.byName[game.Name]; !exists {
				idx.byName[game.Name] = game
			}
			for j := range game.ROMs {
				rom := &game.ROMs[j]
				hit := Hit{Datafile: idx.df, Game: game, ROM: rom}
				if rom.CRC32 != "" {
					idx.byCRC[rom.CRC32] = append(idx.byCRC[rom.CRC32], hit)
				}
				if rom.MD5 != "" {
					idx.byMD5[rom.MD5] = append(idx.byMD5[rom.MD5], hit)
				}
				if rom.SHA1 != "" {
					idx.bySHA1[rom.SHA1] = append(idx.bySHA1[rom.SHA1], hit)
				}
			}
		}
	})
}

// LookupCRC32 returns ROMs whose CRC32 matches hash. Matching is
// case-insensitive and CRC values are zero-padded to 8 hex digits.
func (idx *Index) LookupCRC32(hash string) []Hit {
	idx.build()
	key, err := canonicalHash(hash, 8)
	if err != nil || key == "" {
		return nil
	}
	return idx.byCRC[key]
}

// LookupMD5 returns ROMs whose MD5 matches hash.
func (idx *Index) LookupMD5(hash string) []Hit {
	idx.build()
	key, err := canonicalHash(hash, 32)
	if err != nil || key == "" {
		return nil
	}
	return idx.byMD5[key]
}

// LookupSHA1 returns ROMs whose SHA-1 matches hash.
func (idx *Index) LookupSHA1(hash string) []Hit {
	idx.build()
	key, err := canonicalHash(hash, 40)
	if err != nil || key == "" {
		return nil
	}
	return idx.bySHA1[key]
}

// Game returns the named game or machine.
func (idx *Index) Game(name string) (*Game, bool) {
	idx.build()
	g, ok := idx.byName[name]
	return g, ok
}

// Set is a collection of ingested DATs with combined hash lookups.
type Set struct {
	Datafiles []*Datafile
	once      sync.Once
	byCRC     map[string][]Hit
	byMD5     map[string][]Hit
	bySHA1    map[string][]Hit
}

// NewSet builds a collection over files.
func NewSet(files []*Datafile) *Set {
	return &Set{Datafiles: files}
}

func (s *Set) build() {
	s.once.Do(func() {
		s.byCRC = map[string][]Hit{}
		s.byMD5 = map[string][]Hit{}
		s.bySHA1 = map[string][]Hit{}
		for _, df := range s.Datafiles {
			if df == nil {
				continue
			}
			idx := df.Index()
			for k, hits := range idx.byCRC {
				s.byCRC[k] = append(s.byCRC[k], hits...)
			}
			for k, hits := range idx.byMD5 {
				s.byMD5[k] = append(s.byMD5[k], hits...)
			}
			for k, hits := range idx.bySHA1 {
				s.bySHA1[k] = append(s.bySHA1[k], hits...)
			}
		}
	})
}

// LookupCRC32 searches every datafile in the set.
func (s *Set) LookupCRC32(hash string) []Hit {
	s.build()
	key, err := canonicalHash(hash, 8)
	if err != nil || key == "" {
		return nil
	}
	return s.byCRC[key]
}

// LookupMD5 searches every datafile in the set.
func (s *Set) LookupMD5(hash string) []Hit {
	s.build()
	key, err := canonicalHash(hash, 32)
	if err != nil || key == "" {
		return nil
	}
	return s.byMD5[key]
}

// LookupSHA1 searches every datafile in the set.
func (s *Set) LookupSHA1(hash string) []Hit {
	s.build()
	key, err := canonicalHash(hash, 40)
	if err != nil || key == "" {
		return nil
	}
	return s.bySHA1[key]
}

// FindDatafile returns the first datafile whose header name, path, member,
// or display path matches query. Matching is case-insensitive for names.
func FindDatafile(files []*Datafile, query string) *Datafile {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	for _, df := range files {
		if df == nil {
			continue
		}
		if df.Path == query || df.DisplayPath() == query || df.Member == query {
			return df
		}
	}
	lower := strings.ToLower(query)
	for _, df := range files {
		if df == nil {
			continue
		}
		if strings.EqualFold(df.Header.Name, query) {
			return df
		}
		if strings.EqualFold(df.Header.SystemHint, query) {
			return df
		}
		if strings.EqualFold(filepathBase(df.Path), query) || strings.EqualFold(filepathBase(df.Member), query) {
			return df
		}
		if strings.Contains(strings.ToLower(df.DisplayPath()), lower) {
			return df
		}
	}
	return nil
}

func filepathBase(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}
