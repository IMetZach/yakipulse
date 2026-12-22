// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultValidates(t *testing.T) {
	t.Parallel()
	f := Default()
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	if f.FolderStandard != "batocera" {
		t.Fatalf("folder_standard = %q", f.FolderStandard)
	}
	if f.Theme != "tokyo-night" {
		t.Fatalf("theme = %q", f.Theme)
	}
	if !f.AuditHeaders() {
		t.Fatal("header audit should default on")
	}
	if !f.UseOneG1R() {
		t.Fatal("1G1R should default on")
	}
	if f.SetMode != "split" {
		t.Fatalf("set_mode = %q", f.SetMode)
	}
	if len(f.RegionPriority) != 4 || f.RegionPriority[0] != "USA" {
		t.Fatalf("region_priority = %v", f.RegionPriority)
	}
	if f.MCPEnabled() {
		t.Fatal("mcp should default off")
	}
	if f.MouseEnabled() {
		t.Fatal("mouse tracking should default off")
	}
	if !f.UseM3USubfolder() {
		t.Fatal("batocera should default to the .m3u subfolder layout")
	}
	f.FolderStandard = "onion"
	if f.UseM3USubfolder() {
		t.Fatal("onion should default to a flat .m3u layout")
	}
	off := false
	f.FolderStandard = "es-de"
	f.M3USubfolder = &off
	if f.UseM3USubfolder() {
		t.Fatal("explicit m3u_subfolder=false should win")
	}
}

func TestParseAppliesDefaults(t *testing.T) {
	t.Parallel()
	f, err := Parse([]byte(`output_dir = "~/roms"`+"\n"), "test.toml")
	if err != nil {
		t.Fatal(err)
	}
	if f.SourcePriority != "archived" || f.UniformArchive != "none" {
		t.Fatalf("defaults not applied: %+v", f)
	}
	if f.DuplicatePolicy != "leave" || f.UnmatchedPolicy != "leave" {
		t.Fatalf("policy defaults not applied: %+v", f)
	}
	if f.Action != "copy" {
		t.Fatalf("action default = %q", f.Action)
	}
}

func TestParseRejectsUnknownAndBadEnums(t *testing.T) {
	t.Parallel()
	if _, err := Parse([]byte("folder_standard = \"retroarch\"\n"), "bad.toml"); err == nil {
		t.Fatal("expected invalid folder_standard")
	}
	if _, err := Parse([]byte("duplicate_policy = \"yeet\"\n"), "bad.toml"); err == nil {
		t.Fatal("expected invalid duplicate_policy")
	}
	if _, err := Parse([]byte("action = \"link\"\n"), "bad.toml"); err == nil {
		t.Fatal("expected invalid action")
	}
	if _, err := Parse([]byte("theme = \"monokai-neon\"\n"), "bad.toml"); err == nil {
		t.Fatal("expected invalid theme")
	}
	if _, err := Parse([]byte("mystery = true\n"), "bad.toml"); err == nil {
		t.Fatal("expected unknown key error")
	}
	if _, err := Parse([]byte("[headers]\nauto_strip = true\n"), "bad.toml"); err == nil {
		t.Fatal("expected auto_strip rejection")
	} else if !strings.Contains(err.Error(), "never silently strips") {
		t.Fatalf("error = %v", err)
	}
	if _, err := Parse([]byte("set_mode = \"merged-split\"\n"), "bad.toml"); err == nil {
		t.Fatal("expected invalid set_mode")
	}
	f, err := Parse([]byte("m3u_subfolder = false\n"), "m3u.toml")
	if err != nil {
		t.Fatal(err)
	}
	if f.UseM3USubfolder() {
		t.Fatal("parsed m3u_subfolder=false")
	}
}

func TestRoundTripTOML(t *testing.T) {
	t.Parallel()
	audit := false
	mcp := true
	in := File{
		Source:               "~/roms/in",
		OutputDir:            "~/sorted",
		DATDir:               "~/dats",
		FolderStandard:       "es-de",
		Folders:              map[string]string{"nes": "famicom"},
		SourcePriority:       "extracted",
		UniformArchive:       "zip",
		Archives:             map[string]string{"mame": "zip", "fbneo": "zip"},
		DuplicatePolicy:      "move",
		MultiDuplicatePolicy: "delete_extras",
		UnmatchedPolicy:      "move",
		Action:               "move",
		Theme:                "tokyo-night-storm",
		Headers:              Headers{Audit: &audit},
		MCP:                  MCP{Enabled: &mcp},
	}
	data, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Parse(data, "roundtrip.toml")
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != in.Source || out.OutputDir != in.OutputDir || out.DATDir != in.DATDir {
		t.Fatalf("paths: %+v", out)
	}
	if out.FolderStandard != "es-de" || out.Folders["nes"] != "famicom" {
		t.Fatalf("folders: %+v", out)
	}
	if out.SourcePriority != "extracted" || out.UniformArchive != "zip" {
		t.Fatalf("archive: %+v", out)
	}
	if out.Archives["mame"] != "zip" || out.DuplicatePolicy != "move" {
		t.Fatalf("policies: %+v", out)
	}
	if out.MultiDuplicatePolicy != "delete_extras" || out.UnmatchedPolicy != "move" {
		t.Fatalf("multi/unmatched: %+v", out)
	}
	if out.Action != "move" {
		t.Fatalf("action = %q", out.Action)
	}
	if out.Theme != "tokyo-night-storm" || out.AuditHeaders() || !out.MCPEnabled() {
		t.Fatalf("theme/headers/mcp: %+v", out)
	}
}

func TestFolderAndArchiveResolution(t *testing.T) {
	t.Parallel()
	f := Default()
	f.FolderStandard = "es-de"
	f.Folders = map[string]string{"nes": "nintendo"}
	f.UniformArchive = "raw"
	f.Archives = map[string]string{"mame": "zip"}
	got, err := f.Folder("nes")
	if err != nil {
		t.Fatal(err)
	}
	if got != "nintendo" {
		t.Fatalf("folder = %q", got)
	}
	got, err = f.Folder("megadrive")
	if err != nil {
		t.Fatal(err)
	}
	if got != "genesis" {
		t.Fatalf("folder = %q", got)
	}
	format, err := f.ArchiveFormat("mame")
	if err != nil {
		t.Fatal(err)
	}
	if format != "zip" {
		t.Fatalf("archive = %q", format)
	}
	format, err = f.ArchiveFormat("nes")
	if err != nil {
		t.Fatal(err)
	}
	if format != "raw" {
		t.Fatalf("archive = %q", format)
	}
}

func TestExpandPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	f := Default()
	f.OutputDir = "~/roms"
	f.DATDir = "dats"
	f.Source = "~/roms/nes"
	out, err := f.ResolvedOutputDir()
	if err != nil {
		t.Fatal(err)
	}
	if out != filepath.Join(home, "roms") {
		t.Fatalf("output = %q", out)
	}
	dat, err := f.ResolvedDATDir()
	if err != nil {
		t.Fatal(err)
	}
	if dat != filepath.Join(home, "dats") {
		t.Fatalf("dat = %q", dat)
	}
	src, err := f.ResolvedSource()
	if err != nil {
		t.Fatal(err)
	}
	if src != filepath.Join(home, "roms", "nes") {
		t.Fatalf("source = %q", src)
	}
}

func TestValidateReplayName(t *testing.T) {
	t.Parallel()
	ok := []string{"weekly-nes", "arcade_mame", "set.1", "A"}
	for _, name := range ok {
		if err := ValidateReplayName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	bad := []string{"", ".", "..", "../x", "a/b", `a\b`, ".hidden", "has space", "name!", " foo", strings.Repeat("a", 65)}
	for _, name := range bad {
		if err := ValidateReplayName(name); err == nil {
			t.Errorf("%q: expected error", name)
		}
	}
}

func TestReplaySaveLoadList(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)

	names, err := ListReplays()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Fatalf("expected empty list, got %v", names)
	}

	replay := Replay{
		Name: "weekly-nes",
		File: File{
			Source:         filepath.Join(root, "roms"),
			OutputDir:      filepath.Join(root, "out"),
			DATDir:         filepath.Join(root, "dats"),
			FolderStandard: "onion",
			Theme:          "tokyo-night-light",
		},
	}
	if err := SaveReplay(replay); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "yakipulse", "replays", "weekly-nes.toml")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadReplay("weekly-nes")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != "weekly-nes" || loaded.File.FolderStandard != "onion" {
		t.Fatalf("loaded %+v", loaded)
	}
	if loaded.File.Theme != "tokyo-night-light" {
		t.Fatalf("theme = %q", loaded.File.Theme)
	}
	if loaded.File.Source != filepath.Join(root, "roms") {
		t.Fatalf("source = %q", loaded.File.Source)
	}

	if err := SaveReplay(Replay{Name: "arcade", File: Default()}); err != nil {
		t.Fatal(err)
	}
	names, err = ListReplays()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "arcade" || names[1] != "weekly-nes" {
		t.Fatalf("list = %v", names)
	}

	if err := SaveReplay(Replay{Name: "../escape", File: Default()}); err == nil {
		t.Fatal("expected unsafe name rejection")
	}
	if _, err := LoadReplay("missing"); err == nil {
		t.Fatal("expected missing replay error")
	}
}

func TestUnknownFolderOverride(t *testing.T) {
	t.Parallel()
	_, err := Parse([]byte("[folders]\n3do = \"3do\"\n"), "bad.toml")
	if err == nil {
		t.Fatal("expected unknown system error")
	}
}

func TestLoadOrDefaultMissing(t *testing.T) {
	t.Parallel()
	f, err := LoadOrDefault(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Theme != DefaultTheme {
		t.Fatalf("theme = %q", f.Theme)
	}
}
