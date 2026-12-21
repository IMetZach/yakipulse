// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package standards

import (
	"strings"
	"testing"
)

func TestParseStandard(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want Standard
	}{
		{"batocera", Batocera},
		{"Batocera", Batocera},
		{"es-de", ESDE},
		{"ES-DE", ESDE},
		{"onion", Onion},
	}
	for _, tc := range cases {
		got, err := ParseStandard(tc.in)
		if err != nil {
			t.Errorf("ParseStandard(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseStandard(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if _, err := ParseStandard("retroarch"); err == nil {
		t.Fatal("expected error for unknown standard")
	}
}

func TestPresetFoldersFromDesignBrief(t *testing.T) {
	t.Parallel()
	cases := []struct {
		standard Standard
		id       string
		want     string
	}{
		{Batocera, "nes", "nes"},
		{Batocera, "snes", "snes"},
		{Batocera, "megadrive", "megadrive"},
		{Batocera, "megacd", "megacd"},
		{Batocera, "lynx", "lynx"},
		{Batocera, "gamecube", "gamecube"},
		{Batocera, "3ds", "3ds"},
		{Batocera, "wonderswan", "wswan"},
		{Batocera, "pcengine", "pcengine"},
		{Batocera, "mame", "mame"},
		{Batocera, "fbneo", "fbneo"},
		{ESDE, "megadrive", "genesis"},
		{ESDE, "megacd", "segacd"},
		{ESDE, "lynx", "atarilynx"},
		{ESDE, "gamecube", "gc"},
		{ESDE, "3ds", "n3ds"},
		{ESDE, "wonderswan", "wonderswan"},
		{ESDE, "pcengine", "tg16"},
		{ESDE, "mame", "arcade"},
		{ESDE, "fbneo", "arcade"},
		{Onion, "nes", "FC"},
		{Onion, "snes", "SFC"},
		{Onion, "megadrive", "MD"},
		{Onion, "psx", "PS"},
		{Onion, "mame", "ARCADE"},
	}
	for _, tc := range cases {
		got, err := Folder(tc.standard, tc.id)
		if err != nil {
			t.Errorf("Folder(%s, %s): %v", tc.standard, tc.id, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Folder(%s, %s) = %q, want %q", tc.standard, tc.id, got, tc.want)
		}
	}
}

func TestResolveOverrideWins(t *testing.T) {
	t.Parallel()
	got, err := Resolve(Batocera, "nes", map[string]string{"nes": "famicom"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "famicom" {
		t.Fatalf("got %q, want famicom", got)
	}
	got, err = Resolve(Onion, "NES", map[string]string{"nes": "FC"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "FC" {
		t.Fatalf("got %q, want FC", got)
	}
}

func TestResolveMissingOnionMapping(t *testing.T) {
	t.Parallel()
	_, err := Resolve(Onion, "n64", nil)
	if err == nil {
		t.Fatal("expected error for n64 on onion without override")
	}
	got, err := Resolve(Onion, "n64", map[string]string{"n64": "N64"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "N64" {
		t.Fatalf("got %q, want N64", got)
	}
}

func TestValidateOverrides(t *testing.T) {
	t.Parallel()
	if err := ValidateOverrides(map[string]string{"nes": "nes"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOverrides(map[string]string{"nope": "nes"}); err == nil {
		t.Fatal("expected unknown system error")
	}
	if err := ValidateOverrides(map[string]string{"nes": "../nes"}); err == nil {
		t.Fatal("expected path-segment error")
	}
	if err := ValidateFolder("a/b"); err == nil {
		t.Fatal("expected separator error")
	}
}

func TestCatalogIDsUniqueAndSafe(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, sys := range Systems() {
		if sys.ID == "" || sys.ID != strings.ToLower(sys.ID) {
			t.Errorf("canonical id %q must be non-empty lowercase", sys.ID)
		}
		if seen[sys.ID] {
			t.Errorf("duplicate canonical id %q", sys.ID)
		}
		seen[sys.ID] = true
		for _, folder := range []string{sys.Batocera, sys.ESDE, sys.Onion} {
			if folder == "" {
				continue
			}
			if err := ValidateFolder(folder); err != nil {
				t.Errorf("%s folder %q: %v", sys.ID, folder, err)
			}
		}
	}
	if len(seen) < 20 {
		t.Fatalf("catalog too small: %d", len(seen))
	}
}

func TestUnknownSystem(t *testing.T) {
	t.Parallel()
	if _, err := Folder(Batocera, "dreamcast"); err == nil {
		t.Fatal("expected unknown system error")
	}
}
