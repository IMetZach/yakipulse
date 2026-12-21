// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

import "testing"

func TestDetectMatchesHashSkipRules(t *testing.T) {
	t.Parallel()
	ines := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, make([]byte, 16384+8192)...)
	got := Detect(ines[:PeekBytes], int64(len(ines)), "game.nes")
	if got.Format != "iNES" || got.Skip != 16 {
		t.Fatalf("ines detect = %+v", got)
	}

	nes2 := append([]byte(nil), ines...)
	nes2[7] = 0x08
	got = Detect(nes2[:PeekBytes], int64(len(nes2)), "game.nes")
	if got.Format != "NES 2.0" || got.Skip != 16 {
		t.Fatalf("nes2 detect = %+v", got)
	}

	headerless := Detect([]byte("PRGCHRDATA123456"), 16, "game.nes")
	if headerless.Skip != 0 {
		t.Fatalf("headerless = %+v", headerless)
	}

	swc := make([]byte, 512+1024)
	swc[8], swc[9] = 0xaa, 0xbb
	got = Detect(swc[:PeekBytes], int64(len(swc)), "game.bin")
	if got.Format != "SWC" || got.Skip != 512 {
		t.Fatalf("swc magic = %+v", got)
	}
}
