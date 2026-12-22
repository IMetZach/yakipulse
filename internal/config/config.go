// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package config loads, validates, and saves YakiPulse TOML configuration
// and named Replay files.
//
// Replay files live under <XDG_CONFIG_HOME>/yakipulse/replays/<name>.toml.
// Header repair never auto-strips or rewrites ROM headers.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/IMetZach/LibNuri/xdg"
	"github.com/IMetZach/yakipulse/internal/standards"
)

const (
	// App is the XDG directory name and binary name.
	App = "yakipulse"

	DefaultFolderStandard       = string(standards.Batocera)
	DefaultSourcePriority       = "archived"
	DefaultUniformArchive       = "none"
	DefaultDuplicatePolicy      = "leave"
	DefaultMultiDuplicatePolicy = "numbered"
	DefaultUnmatchedPolicy      = "leave"
	DefaultAction               = "copy"
	DefaultTheme                = "tokyo-night"
	DefaultSetMode              = "split"

	fileMode     = 0o644
	dirMode      = 0o755
	stateDirMode = 0o700

	maxReplayName = 64
)

// Headers is the [headers] table. AutoStrip is rejected when true.
type Headers struct {
	Audit     *bool `toml:"audit,omitempty"`
	AutoStrip *bool `toml:"auto_strip,omitempty"`
}

// MCP is the [mcp] table. The stdio MCP server stays off unless enabled.
type MCP struct {
	Enabled *bool `toml:"enabled,omitempty"`
}

// Paths is the [paths] table. Empty values keep the XDG defaults.
type Paths struct {
	State string `toml:"state,omitempty"`
	Cache string `toml:"cache,omitempty"`
}

// File is a strongly typed YakiPulse configuration or Replay body.
type File struct {
	Source               string            `toml:"source,omitempty"`
	OutputDir            string            `toml:"output_dir,omitempty"`
	DATDir               string            `toml:"dat_dir,omitempty"`
	FolderStandard       string            `toml:"folder_standard,omitempty"`
	Folders              map[string]string `toml:"folders,omitempty"`
	SourcePriority       string            `toml:"source_priority,omitempty"`
	UniformArchive       string            `toml:"uniform_archive,omitempty"`
	Archives             map[string]string `toml:"archives,omitempty"`
	DuplicatePolicy      string            `toml:"duplicate_policy,omitempty"`
	MultiDuplicatePolicy string            `toml:"multi_duplicate_policy,omitempty"`
	UnmatchedPolicy      string            `toml:"unmatched_policy,omitempty"`
	Action               string            `toml:"action,omitempty"`
	OneGameOneROM        *bool             `toml:"one_game_one_rom,omitempty"`
	RegionPriority       []string          `toml:"region_priority,omitempty"`
	SetMode              string            `toml:"set_mode,omitempty"`
	Theme                string            `toml:"theme,omitempty"`
	Mouse                *bool             `toml:"mouse,omitempty"`
	M3USubfolder         *bool             `toml:"m3u_subfolder,omitempty"`
	Headers              Headers           `toml:"headers,omitempty"`
	MCP                  MCP               `toml:"mcp,omitempty"`
	Paths                Paths             `toml:"paths,omitempty"`
}

// Replay is a named saved configuration.
type Replay struct {
	Name string
	File File
}

// Default returns a validated configuration with suite defaults filled in.
func Default() File {
	f := File{}
	f.applyDefaults()
	return f
}

// ConfigDir is ~/.config/yakipulse (or $XDG_CONFIG_HOME/yakipulse).
func ConfigDir() string {
	return xdg.ConfigDir(App)
}

// ConfigPath is the default config.toml path.
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.toml")
}

// ReplayDir is ~/.config/yakipulse/replays.
func ReplayDir() string {
	return filepath.Join(ConfigDir(), "replays")
}

// ReplayPath returns the TOML path for a validated replay name.
func ReplayPath(name string) (string, error) {
	if err := ValidateReplayName(name); err != nil {
		return "", err
	}
	return filepath.Join(ReplayDir(), name+".toml"), nil
}

// Parse decodes and validates TOML bytes.
func Parse(data []byte, path string) (File, error) {
	var raw File
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return File{}, fmt.Errorf("config %s: %w", pathLabel(path), err)
	}
	if err := rejectUnknown(md, path); err != nil {
		return File{}, err
	}
	raw.applyDefaults()
	if err := raw.Validate(); err != nil {
		return File{}, fmt.Errorf("config %s: %w", pathLabel(path), err)
	}
	return raw, nil
}

// Load reads and validates path.
func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	return Parse(data, path)
}

// LoadOrDefault loads path when it exists, otherwise returns Default.
func LoadOrDefault(path string) (File, error) {
	if path == "" {
		path = ConfigPath()
	}
	_, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return File{}, err
	}
	return Load(path)
}

// Encode writes f as TOML after applying defaults and validating.
func Encode(f File) ([]byte, error) {
	f.applyDefaults()
	if err := f.Validate(); err != nil {
		return nil, err
	}
	var b strings.Builder
	enc := toml.NewEncoder(&b)
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

// Validate checks enums, theme, header policy, folder overrides, and paths.
func (f File) Validate() error {
	if _, err := standards.ParseStandard(f.FolderStandard); err != nil {
		return err
	}
	if err := oneOf("source_priority", f.SourcePriority, "archived", "extracted"); err != nil {
		return err
	}
	if err := oneOf("uniform_archive", f.UniformArchive, "none", "raw", "zip", "7z"); err != nil {
		return err
	}
	if err := oneOf("duplicate_policy", f.DuplicatePolicy, "leave", "move", "delete"); err != nil {
		return err
	}
	if err := oneOf("multi_duplicate_policy", f.MultiDuplicatePolicy, "numbered", "delete_extras"); err != nil {
		return err
	}
	if err := oneOf("unmatched_policy", f.UnmatchedPolicy, "leave", "move"); err != nil {
		return err
	}
	if err := oneOf("action", f.Action, "copy", "move"); err != nil {
		return err
	}
	if err := oneOf("set_mode", f.SetMode, "fullnonmerged", "nonmerged", "split", "merged"); err != nil {
		return err
	}
	if len(f.RegionPriority) == 0 {
		return fmt.Errorf("region_priority must list at least one region")
	}
	for _, region := range f.RegionPriority {
		if strings.TrimSpace(region) == "" {
			return fmt.Errorf("region_priority contains an empty region")
		}
	}
	if err := oneOf("theme", f.Theme, "tokyo-night", "tokyo-night-storm", "tokyo-night-light"); err != nil {
		return err
	}
	if _, err := expandOptional(f.Paths.State); err != nil {
		return fmt.Errorf("paths.state: %w", err)
	}
	if _, err := expandOptional(f.Paths.Cache); err != nil {
		return fmt.Errorf("paths.cache: %w", err)
	}
	if f.Headers.AutoStrip != nil && *f.Headers.AutoStrip {
		return fmt.Errorf("headers.auto_strip is not supported; YakiPulse never silently strips or rewrites headers")
	}
	if err := standards.ValidateOverrides(f.Folders); err != nil {
		return err
	}
	for id, format := range f.Archives {
		if _, ok := standards.Lookup(id); !ok {
			return fmt.Errorf("unknown system %q in archive overrides", id)
		}
		if err := oneOf("archives."+id, format, "none", "raw", "zip", "7z"); err != nil {
			return err
		}
	}
	if _, err := expandOptional(f.OutputDir); err != nil {
		return fmt.Errorf("output_dir: %w", err)
	}
	if _, err := expandOptional(f.DATDir); err != nil {
		return fmt.Errorf("dat_dir: %w", err)
	}
	if _, err := expandOptional(f.Source); err != nil {
		return fmt.Errorf("source: %w", err)
	}
	return nil
}

// ResolvedOutputDir expands output_dir. An empty value stays empty.
func (f File) ResolvedOutputDir() (string, error) {
	return expandOptional(f.OutputDir)
}

// ResolvedDATDir expands dat_dir. An empty value stays empty.
func (f File) ResolvedDATDir() (string, error) {
	return expandOptional(f.DATDir)
}

// ResolvedSource expands source. An empty value stays empty.
func (f File) ResolvedSource() (string, error) {
	return expandOptional(f.Source)
}

// AuditHeaders reports whether header auditing is enabled. Default is true.
func (f File) AuditHeaders() bool {
	if f.Headers.Audit == nil {
		return true
	}
	return *f.Headers.Audit
}

// MCPEnabled reports whether the stdio MCP server is enabled. Default is false.
func (f File) MCPEnabled() bool {
	return f.MCP.Enabled != nil && *f.MCP.Enabled
}

// MouseEnabled reports whether the TUI should pass Daifuku WithMouse.
// Mouse tracking stays off unless the config opts in.
func (f File) MouseEnabled() bool {
	return f.Mouse != nil && *f.Mouse
}

// M3USubfolder reports whether multi-disc games use the Batocera / ES-DE
// <Game>.m3u/ layout. When unset, batocera and es-de default on and onion
// defaults off. A false value writes a flat .m3u beside the discs.
func (f File) UseM3USubfolder() bool {
	if f.M3USubfolder != nil {
		return *f.M3USubfolder
	}
	switch strings.ToLower(strings.TrimSpace(f.FolderStandard)) {
	case "onion":
		return false
	default:
		return true
	}
}

// ThemeSearchPaths lists user theme directories: themes beside config.toml,
// then the shared ~/.config/nuri/themes directory.
func ThemeSearchPaths() []string {
	return []string{
		filepath.Join(ConfigDir(), "themes"),
		filepath.Join(xdg.SharedConfigDir(), "themes"),
	}
}

// StateDir returns paths.state when set, otherwise the XDG state directory.
func (f File) StateDir() (string, error) {
	if dir, err := expandOptional(f.Paths.State); err != nil {
		return "", err
	} else if dir != "" {
		return dir, nil
	}
	return xdg.StateDir(App), nil
}

// CacheDir returns paths.cache when set, otherwise the XDG cache directory.
func (f File) CacheDir() (string, error) {
	if dir, err := expandOptional(f.Paths.Cache); err != nil {
		return "", err
	} else if dir != "" {
		return dir, nil
	}
	return xdg.CacheDir(App), nil
}

// EnsureStateDir creates the state directory with mode 0700.
func EnsureStateDir(dir string) error {
	if err := os.MkdirAll(dir, stateDirMode); err != nil {
		return err
	}
	return os.Chmod(dir, stateDirMode)
}

// Save writes f to path after encoding and validating it.
func Save(path string, f File) error {
	data, err := Encode(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, fileMode); err != nil {
		return err
	}
	return os.Chmod(path, fileMode)
}

// UseOneG1R reports whether 1G1R selection is enabled. Default is true.
func (f File) UseOneG1R() bool {
	if f.OneGameOneROM == nil {
		return true
	}
	return *f.OneGameOneROM
}

// Folder returns the destination folder for a canonical system ID.
func (f File) Folder(systemID string) (string, error) {
	std, err := standards.ParseStandard(f.FolderStandard)
	if err != nil {
		return "", err
	}
	return standards.Resolve(std, systemID, f.Folders)
}

// ArchiveFormat returns the uniform archive format for a system, honoring
// per-system overrides.
func (f File) ArchiveFormat(systemID string) (string, error) {
	canon := strings.ToLower(strings.TrimSpace(systemID))
	if format, ok := f.Archives[canon]; ok && format != "" {
		return format, nil
	}
	for id, format := range f.Archives {
		if strings.ToLower(strings.TrimSpace(id)) == canon && format != "" {
			return format, nil
		}
	}
	if f.UniformArchive == "" {
		return DefaultUniformArchive, nil
	}
	return f.UniformArchive, nil
}

func (f *File) applyDefaults() {
	if f.FolderStandard == "" {
		f.FolderStandard = DefaultFolderStandard
	} else if std, err := standards.ParseStandard(f.FolderStandard); err == nil {
		f.FolderStandard = string(std)
	}
	if f.SourcePriority == "" {
		f.SourcePriority = DefaultSourcePriority
	}
	if f.UniformArchive == "" {
		f.UniformArchive = DefaultUniformArchive
	}
	if f.DuplicatePolicy == "" {
		f.DuplicatePolicy = DefaultDuplicatePolicy
	}
	if f.MultiDuplicatePolicy == "" {
		f.MultiDuplicatePolicy = DefaultMultiDuplicatePolicy
	}
	if f.UnmatchedPolicy == "" {
		f.UnmatchedPolicy = DefaultUnmatchedPolicy
	}
	if f.Action == "" {
		f.Action = DefaultAction
	}
	if f.Theme == "" {
		f.Theme = DefaultTheme
	}
	if f.SetMode == "" {
		f.SetMode = DefaultSetMode
	}
	if f.OneGameOneROM == nil {
		on := true
		f.OneGameOneROM = &on
	}
	if len(f.RegionPriority) == 0 {
		f.RegionPriority = []string{"USA", "Europe", "World", "Japan"}
	}
	if f.Folders == nil {
		f.Folders = map[string]string{}
	}
	if f.Archives == nil {
		f.Archives = map[string]string{}
	}
}

func expandOptional(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	return xdg.ExpandPath(path)
}

func oneOf(field, value string, allowed ...string) error {
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return fmt.Errorf("%s %q is invalid (want %s)", field, value, strings.Join(allowed, ", "))
}

func pathLabel(path string) string {
	if path == "" {
		return "<memory>"
	}
	return path
}

func rejectUnknown(md toml.MetaData, path string) error {
	knownTop := map[string]bool{
		"source": true, "output_dir": true, "dat_dir": true, "folder_standard": true,
		"folders": true, "source_priority": true, "uniform_archive": true,
		"archives": true, "duplicate_policy": true, "multi_duplicate_policy": true,
		"unmatched_policy": true, "action": true, "one_game_one_rom": true, "region_priority": true,
		"set_mode": true, "theme": true, "mouse": true, "m3u_subfolder": true, "headers": true, "mcp": true, "paths": true,
	}
	knownHeaders := map[string]bool{"audit": true, "auto_strip": true}
	knownMCP := map[string]bool{"enabled": true}
	knownPaths := map[string]bool{"state": true, "cache": true}
	for _, key := range md.Undecoded() {
		if len(key) == 0 {
			continue
		}
		switch key[0] {
		case "headers":
			if len(key) > 1 && !knownHeaders[key[1]] {
				return fmt.Errorf("config %s: unknown key %s in [headers]", pathLabel(path), strings.Join(key[1:], "."))
			}
		case "mcp":
			if len(key) > 1 && !knownMCP[key[1]] {
				return fmt.Errorf("config %s: unknown key %s in [mcp]", pathLabel(path), strings.Join(key[1:], "."))
			}
		case "paths":
			if len(key) > 1 && !knownPaths[key[1]] {
				return fmt.Errorf("config %s: unknown key %s in [paths]", pathLabel(path), strings.Join(key[1:], "."))
			}
		case "folders", "archives":
			// Map keys are system IDs; Validate checks them.
		default:
			if !knownTop[key[0]] {
				return fmt.Errorf("config %s: unknown key %s", pathLabel(path), strings.Join(key, "."))
			}
		}
	}
	return nil
}

// ValidateReplayName rejects empty names, path separators, and traversal.
func ValidateReplayName(name string) error {
	if name == "" {
		return fmt.Errorf("replay name is empty")
	}
	if name != strings.TrimSpace(name) {
		return fmt.Errorf("replay name %q has surrounding whitespace", name)
	}
	if len(name) > maxReplayName {
		return fmt.Errorf("replay name is longer than %d characters", maxReplayName)
	}
	if name == "." || name == ".." {
		return fmt.Errorf("replay name %q is not allowed", name)
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("replay name %q must be a single path segment", name)
	}
	if filepath.Base(name) != name {
		return fmt.Errorf("replay name %q must be a single path segment", name)
	}
	if strings.HasPrefix(name, ".") {
		return fmt.Errorf("replay name %q must not start with '.'", name)
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			continue
		}
		return fmt.Errorf("replay name %q contains invalid character %q", name, r)
	}
	return nil
}

// SaveReplay writes replay to ReplayDir, creating the directory if needed.
func SaveReplay(replay Replay) error {
	if err := ValidateReplayName(replay.Name); err != nil {
		return err
	}
	data, err := Encode(replay.File)
	if err != nil {
		return err
	}
	dir := ReplayDir()
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	path := filepath.Join(dir, replay.Name+".toml")
	if err := os.WriteFile(path, data, fileMode); err != nil {
		return err
	}
	return os.Chmod(path, fileMode)
}

// LoadReplay reads and validates a saved replay.
func LoadReplay(name string) (Replay, error) {
	path, err := ReplayPath(name)
	if err != nil {
		return Replay{}, err
	}
	file, err := Load(path)
	if err != nil {
		return Replay{}, err
	}
	return Replay{Name: name, File: file}, nil
}

// ListReplays returns saved replay names in sorted order. A missing
// directory is an empty list.
func ListReplays() ([]string, error) {
	dir := ReplayDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".toml") {
			continue
		}
		base := strings.TrimSuffix(name, ".toml")
		if err := ValidateReplayName(base); err != nil {
			continue
		}
		names = append(names, base)
	}
	sort.Strings(names)
	if names == nil {
		names = []string{}
	}
	return names, nil
}
