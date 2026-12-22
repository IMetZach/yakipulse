// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestArcadeSetModesAndDependencies(t *testing.T) {
	t.Parallel()
	parentROM := []byte("PARENT-ROM-DATA")
	cloneROM := []byte("CLONE-UNIQUE-ROM")
	biosROM := []byte("NEOGEO-BIOS-ROM")
	deviceROM := []byte("DEVICE-ROM-DATA")
	parent := hash.HashBytes(parentROM, "p1.bin")
	clone := hash.HashBytes(cloneROM, "c1.bin")
	bios := hash.HashBytes(biosROM, "bios.bin")
	device := hash.HashBytes(deviceROM, "dev.bin")

	df := parseDAT(t, arcadeDAT(parent.Digest, clone.Digest, bios.Digest, device.Digest))

	required := map[SetMode][]string{
		ModeSplit:         {"parent:p1.bin", "clone:c1.bin", "bios:bios.bin", "device:dev.bin"},
		ModeNonmerged:     {"clone:p1.bin", "clone:c1.bin", "bios:bios.bin", "device:dev.bin"},
		ModeFullNonmerged: {"clone:p1.bin", "clone:c1.bin", "clone:bios.bin", "clone:dev.bin"},
		ModeMerged:        {"parent:p1.bin", "parent:c1.bin", "bios:bios.bin", "device:dev.bin"},
	}

	cloneGame, ok := df.Index().Game("clone")
	if !ok {
		t.Fatal("missing clone")
	}
	for mode, want := range required {
		got, err := ExpandSet(df, cloneGame, mode)
		if err != nil {
			t.Fatal(err)
		}
		if !sameRequired(got, want) {
			t.Errorf("%s required = %v want %v", mode, requiredKeys(got), want)
		}
	}

	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "p1.bin"), parentROM)
	mustWrite(t, filepath.Join(dir, "c1.bin"), cloneROM)
	mustWrite(t, filepath.Join(dir, "bios.bin"), biosROM)
	mustWrite(t, filepath.Join(dir, "dev.bin"), deviceROM)

	for _, mode := range []SetMode{ModeSplit, ModeNonmerged, ModeMerged, ModeFullNonmerged} {
		opts := DefaultOptions()
		opts.OneG1R = false
		opts.SetMode = mode
		opts.AuditHeaders = false
		out, err := MatchPath(dir, []*dat.Datafile{df}, opts)
		if err != nil {
			t.Fatal(err)
		}
		var cloneSet *GameSet
		for i := range out.Sets {
			if out.Sets[i].Game != nil && out.Sets[i].Game.Name == "clone" {
				cloneSet = &out.Sets[i]
			}
		}
		if cloneSet == nil {
			t.Fatalf("%s missing clone set; sets=%v matched=%d", mode, setNames(out), out.Matched)
		}
		if !cloneSet.Complete {
			t.Fatalf("%s clone incomplete missing=%v", mode, missingNames(cloneSet))
		}
	}
}

func TestArcadeSetReportsMissingBIOS(t *testing.T) {
	t.Parallel()
	parentROM := []byte("PARENT-ROM-DATA")
	cloneROM := []byte("CLONE-UNIQUE-ROM")
	biosROM := []byte("NEOGEO-BIOS-ROM")
	deviceROM := []byte("DEVICE-ROM-DATA")
	parent := hash.HashBytes(parentROM, "p1.bin")
	clone := hash.HashBytes(cloneROM, "c1.bin")
	bios := hash.HashBytes(biosROM, "bios.bin")
	device := hash.HashBytes(deviceROM, "dev.bin")
	df := parseDAT(t, arcadeDAT(parent.Digest, clone.Digest, bios.Digest, device.Digest))

	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "p1.bin"), parentROM)
	mustWrite(t, filepath.Join(dir, "c1.bin"), cloneROM)
	mustWrite(t, filepath.Join(dir, "dev.bin"), deviceROM)

	opts := DefaultOptions()
	opts.OneG1R = false
	opts.SetMode = ModeSplit
	opts.AuditHeaders = false
	out, err := MatchPath(dir, []*dat.Datafile{df}, opts)
	if err != nil {
		t.Fatal(err)
	}
	var cloneSet *GameSet
	for i := range out.Sets {
		if out.Sets[i].Game != nil && out.Sets[i].Game.Name == "clone" {
			cloneSet = &out.Sets[i]
		}
	}
	if cloneSet == nil || cloneSet.Complete {
		t.Fatalf("expected incomplete clone set, got %+v", cloneSet)
	}
	found := false
	for _, miss := range cloneSet.Missing {
		if miss.Role == RoleBIOS && miss.Name == "bios.bin" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing = %v", missingNames(cloneSet))
	}
}

func arcadeDAT(parent, clone, bios, device hash.Digest) string {
	return fmt.Sprintf(`<?xml version="1.0"?>
<mame build="test">
	<machine name="neogeo" isbios="yes" runnable="yes">
		<description>Neo-Geo</description>
		<rom name="bios.bin" size="%d" crc="%s" sha1="%s"/>
	</machine>
	<machine name="helper" isdevice="yes" runnable="no">
		<description>Helper Device</description>
		<rom name="dev.bin" size="%d" crc="%s" sha1="%s"/>
	</machine>
	<machine name="parent" romof="neogeo">
		<description>Parent Game</description>
		<rom name="p1.bin" size="%d" crc="%s" sha1="%s"/>
		<device_ref name="helper"/>
	</machine>
	<machine name="clone" cloneof="parent" romof="parent">
		<description>Clone Game</description>
		<rom name="p1.bin" merge="p1.bin" size="%d" crc="%s" sha1="%s"/>
		<rom name="c1.bin" size="%d" crc="%s" sha1="%s"/>
		<device_ref name="helper"/>
	</machine>
</mame>`,
		bios.Size, bios.CRC32, bios.SHA1,
		device.Size, device.CRC32, device.SHA1,
		parent.Size, parent.CRC32, parent.SHA1,
		parent.Size, parent.CRC32, parent.SHA1,
		clone.Size, clone.CRC32, clone.SHA1)
}

func sameRequired(got []RequiredROM, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	have := map[string]bool{}
	for _, rom := range got {
		have[requiredKey(rom)] = true
	}
	for _, key := range want {
		if !have[key] {
			return false
		}
	}
	return true
}

func requiredKey(rom RequiredROM) string {
	switch rom.Role {
	case RoleBIOS:
		if rom.Placement == rom.Game {
			return "bios:" + rom.Name
		}
		return rom.Placement + ":" + rom.Name
	case RoleDevice:
		if rom.Placement == rom.Game {
			return "device:" + rom.Name
		}
		return rom.Placement + ":" + rom.Name
	default:
		return rom.Placement + ":" + rom.Name
	}
}

func requiredKeys(roms []RequiredROM) []string {
	var out []string
	for _, rom := range roms {
		out = append(out, requiredKey(rom)+"/"+string(rom.Role))
	}
	return out
}

func missingNames(set *GameSet) []string {
	var out []string
	for _, rom := range set.Missing {
		out = append(out, string(rom.Role)+":"+rom.Name)
	}
	return out
}

func setNames(out *Outcome) []string {
	var names []string
	for _, set := range out.Sets {
		if set.Game != nil {
			names = append(names, set.Game.Name)
		}
	}
	return names
}

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
