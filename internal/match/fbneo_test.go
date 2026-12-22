// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package match

import (
	"fmt"
	"testing"

	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestFBNeoLogiqxSetModes(t *testing.T) {
	t.Parallel()
	parentROM := hash.HashBytes([]byte("FBNEO-PARENT"), "p1.bin")
	cloneROM := hash.HashBytes([]byte("FBNEO-CLONE!"), "c1.bin")
	biosROM := hash.HashBytes([]byte("FBNEO-BIOS!!"), "bios.bin")
	xml := fmt.Sprintf(`<?xml version="1.0"?>
<datafile>
	<header>
		<name>FBNeo - Arcade Games</name>
		<author>FBNeo</author>
	</header>
	<game name="neogeo" isbios="yes">
		<description>Neo-Geo BIOS</description>
		<rom name="bios.bin" size="%d" crc="%s" sha1="%s"/>
	</game>
	<game name="parent" romof="neogeo">
		<description>Parent</description>
		<rom name="p1.bin" size="%d" crc="%s" sha1="%s"/>
	</game>
	<game name="clone" cloneof="parent" romof="parent">
		<description>Clone</description>
		<rom name="p1.bin" merge="p1.bin" size="%d" crc="%s" sha1="%s"/>
		<rom name="c1.bin" size="%d" crc="%s" sha1="%s"/>
	</game>
</datafile>`,
		biosROM.Digest.Size, biosROM.Digest.CRC32, biosROM.Digest.SHA1,
		parentROM.Digest.Size, parentROM.Digest.CRC32, parentROM.Digest.SHA1,
		parentROM.Digest.Size, parentROM.Digest.CRC32, parentROM.Digest.SHA1,
		cloneROM.Digest.Size, cloneROM.Digest.CRC32, cloneROM.Digest.SHA1)
	df := parseDAT(t, xml)
	clone, ok := df.Index().Game("clone")
	if !ok {
		t.Fatal("missing clone")
	}
	split, err := ExpandSet(df, clone, ModeSplit)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequired(split, "c1.bin", RoleGame) || !hasRequired(split, "p1.bin", RoleParent) || !hasRequired(split, "bios.bin", RoleBIOS) {
		t.Fatalf("split = %v", requiredKeys(split))
	}
	merged, err := ExpandSet(df, clone, ModeMerged)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequired(merged, "c1.bin", RoleClone) || !hasRequiredPlacement(merged, "c1.bin", "parent") {
		t.Fatalf("merged = %v", requiredKeys(merged))
	}
	full, err := ExpandSet(df, clone, ModeFullNonmerged)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequiredPlacement(full, "bios.bin", "clone") {
		t.Fatalf("fullnonmerged = %v", requiredKeys(full))
	}
}

func hasRequired(roms []RequiredROM, name string, role Role) bool {
	for _, rom := range roms {
		if rom.Name == name && rom.Role == role {
			return true
		}
	}
	return false
}

func hasRequiredPlacement(roms []RequiredROM, name, placement string) bool {
	for _, rom := range roms {
		if rom.Name == name && rom.Placement == placement {
			return true
		}
	}
	return false
}
