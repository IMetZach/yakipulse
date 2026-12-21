// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package dat ingests and normalizes ROM DAT files.
//
// Supported inputs are Logiqx XML, ClrMamePro .dat, MAME -listxml, and zip
// archives that contain one or more of those files. Format detection uses
// file content, not the extension. Hash values are stored as lowercase hex.
package dat

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// MaxDATBytes is the largest uncompressed DAT this package will read.
	MaxDATBytes int64 = 512 << 20
	// MaxZipEntries is the largest number of members accepted in one zip.
	MaxZipEntries = 512
	// MaxZipUncompressed is the total uncompressed size accepted from one zip.
	MaxZipUncompressed int64 = 512 << 20
	// MaxZipEntryBytes is the largest uncompressed zip member accepted.
	MaxZipEntryBytes int64 = 512 << 20
	// MaxZipRatio is the uncompressed/compressed ratio treated as a zip bomb
	// once a member is larger than zipRatioFloor.
	MaxZipRatio     = 200
	zipRatioFloor   = 1 << 20
	detectPeekBytes = 64 << 10
)

// Format is the detected DAT encoding.
type Format string

const (
	FormatLogiqx     Format = "logiqx"
	FormatClrMamePro Format = "clrmamepro"
	FormatMAME       Format = "mame"
	FormatZip        Format = "zip"
)

// Status is a normalized ROM dump status.
type Status string

const (
	StatusGood    Status = "good"
	StatusBaddump Status = "baddump"
	StatusNodump  Status = "nodump"
)

// Kind distinguishes catalog entries that different DAT dialects name
// differently. Logiqx uses game, MAME uses machine, and some ClrMamePro
// files use resource.
type Kind string

const (
	KindGame     Kind = "game"
	KindMachine  Kind = "machine"
	KindResource Kind = "resource"
)

// Header is normalized DAT metadata.
type Header struct {
	Name        string
	Description string
	Version     string
	Author      string
	Homepage    string
	SystemHint  string
	Format      Format
}

// Release is a regional or language release of a game, when the DAT
// records one.
type Release struct {
	Name     string
	Region   string
	Language string
	Date     string
	Default  bool
}

// ROM is a normalized dump entry. CRC32, MD5, and SHA1 are lowercase hex
// of length 8, 32, and 40 when present. Nodump entries may omit hashes.
type ROM struct {
	Name   string
	Size   int64
	CRC32  string
	MD5    string
	SHA1   string
	Status Status
	Merge  string
	Disk   bool
}

// Game is a normalized game or machine entry, including parent/clone links.
type Game struct {
	Kind         Kind
	Name         string
	Description  string
	CloneOf      string
	RomOf        string
	SampleOf     string
	IsBIOS       bool
	IsDevice     bool
	Runnable     bool
	Year         string
	Manufacturer string
	DeviceRefs   []string
	Releases     []Release
	ROMs         []ROM
}

// Datafile is one ingested DAT.
type Datafile struct {
	Path   string
	Member string
	Header Header
	Games  []Game

	mu    sync.Mutex
	index *Index
}

// DisplayPath is the filesystem path, plus the zip member when present.
func (d *Datafile) DisplayPath() string {
	if d == nil {
		return ""
	}
	if d.Member == "" {
		return d.Path
	}
	return d.Path + "!" + d.Member
}

// GameCount is the number of game/machine entries.
func (d *Datafile) GameCount() int {
	if d == nil {
		return 0
	}
	return len(d.Games)
}

// ROMCount is the number of ROM and disk entries across all games.
func (d *Datafile) ROMCount() int {
	if d == nil {
		return 0
	}
	n := 0
	for i := range d.Games {
		n += len(d.Games[i].ROMs)
	}
	return n
}

// Load reads path and returns every DAT it contains. A zip may yield more
// than one datafile.
func Load(path string) ([]*Datafile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	return parseOpened(f, path, info.Size())
}

// LoadFile reads path and returns a single DAT. Zip archives that contain
// more than one DAT return an error; use Load or LoadDir for those.
func LoadFile(path string) (*Datafile, error) {
	files, err := Load(path)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s: no DAT found", path)
	}
	if len(files) > 1 {
		return nil, fmt.Errorf("%s: zip contains %d DAT files; use Load", path, len(files))
	}
	return files[0], nil
}

// Parse detects the format of r and returns every DAT it contains.
// path is used only for error messages and Datafile.Path.
func Parse(r io.Reader, path string) ([]*Datafile, error) {
	data, err := readLimited(r, MaxDATBytes)
	if err != nil {
		return nil, wrapPath(path, "", err)
	}
	return parseBytes(data, path, "")
}

func parseOpened(f *os.File, path string, size int64) ([]*Datafile, error) {
	peek := make([]byte, detectPeekBytes)
	n, err := io.ReadFull(f, peek)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, wrapPath(path, "", err)
	}
	peek = peek[:n]
	format := Detect(peek)
	if format == FormatZip {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, wrapPath(path, "", err)
		}
		return parseZipFile(f, path, size)
	}
	if size > MaxDATBytes {
		return nil, wrapPath(path, "", fmt.Errorf("DAT exceeds %d bytes", MaxDATBytes))
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, wrapPath(path, "", err)
	}
	data, err := readLimited(f, MaxDATBytes)
	if err != nil {
		return nil, wrapPath(path, "", err)
	}
	return parseBytes(data, path, "")
}

func parseBytes(data []byte, path, member string) ([]*Datafile, error) {
	data = stripBOM(data)
	format := Detect(data)
	var (
		df  *Datafile
		err error
	)
	switch format {
	case FormatZip:
		return parseZipBytes(data, path)
	case FormatLogiqx:
		df, err = parseLogiqx(data, path, member)
	case FormatMAME:
		df, err = parseMAME(data, path, member)
	case FormatClrMamePro:
		df, err = parseClrMamePro(data, path, member)
	default:
		return nil, wrapPath(path, member, fmt.Errorf("unrecognized DAT format"))
	}
	if err != nil {
		return nil, wrapPath(path, member, err)
	}
	df.normalize()
	return []*Datafile{df}, nil
}

func (d *Datafile) normalize() {
	if d.Header.Format == "" {
		d.Header.Format = FormatLogiqx
	}
	if d.Header.SystemHint == "" {
		d.Header.SystemHint = systemHint(d.Header.Name, d.Path, d.Member)
	}
	for i := range d.Games {
		g := &d.Games[i]
		if g.Kind == "" {
			g.Kind = KindGame
		}
		if g.Description == "" {
			g.Description = g.Name
		}
		for j := range g.ROMs {
			normalizeROM(&g.ROMs[j])
		}
	}
	d.Index()
}

func systemHint(name, path, member string) string {
	if strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	base := member
	if base == "" {
		base = path
	}
	base = filepath.Base(base)
	ext := filepath.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("DAT exceeds %d bytes", max)
	}
	return data, nil
}

func stripBOM(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xef && data[1] == 0xbb && data[2] == 0xbf {
		return data[3:]
	}
	return data
}
