// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"fmt"
	"testing"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestOneG1RPrefersConfiguredRegion(t *testing.T) {
	t.Parallel()
	usa := []byte("usa-rom-bytes")
	japan := []byte("japan-rom-byte")
	usaItem := hash.HashBytes(usa, "game-usa.nes")
	jpItem := hash.HashBytes(japan, "game-jp.nes")
	xml := fmt.Sprintf(`<?xml version="1.0"?>
<datafile>
	<header><name>NES</name></header>
	<game name="Example (USA)">
		<description>Example (USA)</description>
		<release name="Example" region="USA"/>
		<rom name="game-usa.nes" size="%d" crc="%s" sha1="%s"/>
	</game>
	<game name="Example (Japan)" cloneof="Example (USA)" romof="Example (USA)">
		<description>Example (Japan)</description>
		<release name="Example" region="Japan"/>
		<rom name="game-jp.nes" size="%d" crc="%s" sha1="%s"/>
	</game>
</datafile>`, usaItem.Digest.Size, usaItem.Digest.CRC32, usaItem.Digest.SHA1,
		jpItem.Digest.Size, jpItem.Digest.CRC32, jpItem.Digest.SHA1)
	df := parseDAT(t, xml)
	items := []hash.Item{withPath(usaItem, "game-usa.nes"), withPath(jpItem, "game-jp.nes")}

	opts := DefaultOptions()
	opts.Regions = []string{"USA", "Japan"}
	out := MatchItems(items, []*dat.Datafile{df}, opts)
	assertStatus(t, out, "game-usa.nes", StatusMatched)
	assertStatus(t, out, "game-jp.nes", StatusFiltered)

	opts.Regions = []string{"Japan", "USA"}
	out = MatchItems(items, []*dat.Datafile{df}, opts)
	assertStatus(t, out, "game-jp.nes", StatusMatched)
	assertStatus(t, out, "game-usa.nes", StatusFiltered)
}

func TestOneG1RFallsBackWhenPreferredRegionMissing(t *testing.T) {
	t.Parallel()
	japan := []byte("japan-only-rom")
	jpItem := hash.HashBytes(japan, "game-jp.nes")
	xml := fmt.Sprintf(`<?xml version="1.0"?>
<datafile>
	<header><name>NES</name></header>
	<game name="Example (USA)">
		<description>Example (USA)</description>
		<rom name="game-usa.nes" size="4" crc="00000001" sha1="0000000000000000000000000000000000000001"/>
	</game>
	<game name="Example (Japan)" cloneof="Example (USA)">
		<description>Example (Japan)</description>
		<rom name="game-jp.nes" size="%d" crc="%s" sha1="%s"/>
	</game>
</datafile>`, jpItem.Digest.Size, jpItem.Digest.CRC32, jpItem.Digest.SHA1)
	df := parseDAT(t, xml)
	opts := DefaultOptions()
	opts.Regions = []string{"USA", "Europe", "Japan"}
	out := MatchItems([]hash.Item{withPath(jpItem, "game-jp.nes")}, []*dat.Datafile{df}, opts)
	assertStatus(t, out, "game-jp.nes", StatusMatched)
	if out.Results[0].Selected.Game.Name != "Example (Japan)" {
		t.Fatalf("selected %s", out.Results[0].Selected.Game.Name)
	}
}

func TestOneG1RDisabledKeepsEveryRegion(t *testing.T) {
	t.Parallel()
	usa := hash.HashBytes([]byte("usa"), "usa.nes")
	japan := hash.HashBytes([]byte("jpn"), "jp.nes")
	xml := fmt.Sprintf(`<?xml version="1.0"?>
<datafile>
	<header><name>NES</name></header>
	<game name="Example (USA)">
		<description>Example (USA)</description>
		<rom name="usa.nes" size="%d" crc="%s" sha1="%s"/>
	</game>
	<game name="Example (Japan)" cloneof="Example (USA)">
		<description>Example (Japan)</description>
		<rom name="jp.nes" size="%d" crc="%s" sha1="%s"/>
	</game>
</datafile>`, usa.Digest.Size, usa.Digest.CRC32, usa.Digest.SHA1,
		japan.Digest.Size, japan.Digest.CRC32, japan.Digest.SHA1)
	df := parseDAT(t, xml)
	opts := DefaultOptions()
	opts.OneG1R = false
	out := MatchItems([]hash.Item{withPath(usa, "usa.nes"), withPath(japan, "jp.nes")}, []*dat.Datafile{df}, opts)
	if out.Matched != 2 || out.Filtered != 0 {
		t.Fatalf("matched=%d filtered=%d", out.Matched, out.Filtered)
	}
}

func assertStatus(t *testing.T, out *Outcome, path string, want Status) {
	t.Helper()
	for _, res := range out.Results {
		if res.Path == path || res.DisplayPath() == path {
			if res.Status != want {
				t.Fatalf("%s status=%s want %s (%s)", path, res.Status, want, res.FilterReason)
			}
			return
		}
	}
	t.Fatalf("missing result for %s", path)
}
