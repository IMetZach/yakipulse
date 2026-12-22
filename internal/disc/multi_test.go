// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import "testing"

func TestParseMarkerDiscOrder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		num   int
		title string
	}{
		{"Final Fantasy VII (USA) (Disc 1).chd", 1, "Final Fantasy VII (USA)"},
		{"Final Fantasy VII (USA) (Disc 2).iso", 2, "Final Fantasy VII (USA)"},
		{"Game (Europe) (Disc 1 of 3).cue", 1, "Game (Europe)"},
		{"Game (USA) [Disc 2].rvz", 2, "Game (USA)"},
		{"Game (Japan) (Disk 1).cso", 1, "Game (Japan)"},
		{"Game (USA) (CD 2).pbp", 2, "Game (USA)"},
		{"Game (USA) (Disc1).chd", 1, "Game (USA)"},
	}
	for _, tc := range cases {
		got, ok := ParseMarker(tc.name)
		if !ok {
			t.Fatalf("%s: expected a disc marker", tc.name)
		}
		if got.Number != tc.num || got.Title != tc.title {
			t.Fatalf("%s: got %+v want disc %d title %q", tc.name, got, tc.num, tc.title)
		}
	}
	if _, ok := ParseMarker("Single Game (USA).chd"); ok {
		t.Fatal("single-disc name should not parse a marker")
	}
	if _, ok := ParseMarker("game (Track 1).bin"); ok {
		t.Fatal("track number must not be treated as a disc marker")
	}
}

func TestImageAndEntryExt(t *testing.T) {
	t.Parallel()
	for _, ext := range []string{".iso", ".chd", ".rvz", ".cso", ".pbp"} {
		if !ImageExt(ext) || !EntryExt(ext) {
			t.Fatalf("%s should be a disc image entry", ext)
		}
	}
	if !EntryExt(".cue") || !EntryExt(".gdi") {
		t.Fatal("cue and gdi sheets are playlist entries")
	}
	if EntryExt(".bin") {
		t.Fatal("bin tracks are listed through the cue sheet")
	}
}
