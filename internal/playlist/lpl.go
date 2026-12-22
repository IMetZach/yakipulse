// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package playlist writes RetroArch .lpl playlists for sorted cartridge
// and arcade collections, and multi-disc .m3u playlists for disc sets.
// Headers are never stripped or rewritten; playlist CRC values use the
// DAT or headerless payload checksum.
package playlist

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	// Version is the RetroArch JSON playlist version this package writes.
	Version = "1.5"
	// Detect tells RetroArch to resolve a core, CRC, or database itself.
	Detect = "DETECT"

	fileMode = 0o644
	dirMode  = 0o755
)

// Item is one RetroArch playlist entry.
type Item struct {
	Path     string `json:"path"`
	Label    string `json:"label"`
	CorePath string `json:"core_path"`
	CoreName string `json:"core_name"`
	CRC32    string `json:"crc32"`
	DBName   string `json:"db_name"`
}

// File is one RetroArch JSON playlist.
type File struct {
	Version            string `json:"version"`
	DefaultCorePath    string `json:"default_core_path"`
	DefaultCoreName    string `json:"default_core_name"`
	LabelDisplayMode   int    `json:"label_display_mode"`
	RightThumbnailMode int    `json:"right_thumbnail_mode"`
	LeftThumbnailMode  int    `json:"left_thumbnail_mode"`
	SortMode           int    `json:"sort_mode"`
	Items              []Item `json:"items"`
}

// Result is one written or planned playlist file.
type Result struct {
	Path   string
	DBName string
	File   File
}

// NewFile returns an empty playlist with RetroArch defaults.
func NewFile() File {
	return File{
		Version: Version,
		Items:   []Item{},
	}
}

// FormatCRC returns RetroArch's CRC32 field: eight uppercase hex digits
// plus "|crc". An empty or invalid value becomes DETECT.
func FormatCRC(crc string) string {
	crc = strings.TrimSpace(crc)
	crc = strings.TrimSuffix(strings.ToLower(crc), "|crc")
	if len(crc) != 8 {
		return Detect
	}
	for _, r := range crc {
		if !unicode.Is(unicode.ASCII_Hex_Digit, r) {
			return Detect
		}
	}
	return strings.ToUpper(crc) + "|crc"
}

// CleanPath returns a cleaned playlist path. Unix-style slashes are used
// so the same playlist can be read on Linux and macOS.
func CleanPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(path))
}

// CleanLabel returns a display label with surrounding space removed.
func CleanLabel(label string) string {
	return strings.TrimSpace(label)
}

// Encode writes a playlist as RetroArch JSON.
func Encode(file File) ([]byte, error) {
	if file.Version == "" {
		file.Version = Version
	}
	if file.Items == nil {
		file.Items = []Item{}
	}
	for i := range file.Items {
		item := &file.Items[i]
		item.Path = CleanPath(item.Path)
		item.Label = CleanLabel(item.Label)
		if item.CorePath == "" {
			item.CorePath = Detect
		}
		if item.CoreName == "" {
			item.CoreName = Detect
		}
		if item.CRC32 == "" {
			item.CRC32 = Detect
		} else if item.CRC32 != Detect && !strings.HasSuffix(item.CRC32, "|crc") {
			item.CRC32 = FormatCRC(item.CRC32)
		}
		item.DBName = CleanDBName(item.DBName)
		if item.Path == "" {
			return nil, fmt.Errorf("playlist item %d has an empty path", i)
		}
		if item.Label == "" {
			return nil, fmt.Errorf("playlist item %d has an empty label", i)
		}
		if item.DBName == "" {
			return nil, fmt.Errorf("playlist item %d has an empty db_name", i)
		}
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Write encodes file and writes it to path, creating the parent directory.
func Write(path string, file File) error {
	data, err := Encode(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, fileMode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(path, fileMode)
}
