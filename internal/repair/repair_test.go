// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package repair

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/yakipulse/internal/header"
)

func TestPlanDoesNotWrite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "dirty.nes")
	original := dirtyNES()
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Repairable {
		t.Fatalf("plan = %+v", plan)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("PlanFile modified the original dump")
	}
	if _, err := os.Stat(path + ".bak"); err == nil {
		t.Fatal("PlanFile wrote a backup")
	}
}

func TestApplyRequiresConfirmAndKeepsOriginal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "dirty.nes")
	original := dirtyNES()
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(plan, DefaultOptions()); err == nil {
		t.Fatal("Apply without confirm should fail")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("unconfirmed Apply changed the original")
	}

	opts := DefaultOptions()
	opts.Confirm = true
	res, err := Apply(plan, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Wrote || !res.Verified {
		t.Fatalf("result = %+v", res)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("Apply clobbered the original dump")
	}
	repaired, err := os.ReadFile(res.Plan.Dest)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(repaired, original) {
		t.Fatal("repaired file still matches the dirty original")
	}
	rep := header.AuditBytes(repaired, res.Plan.Dest)
	if rep.Status != header.StatusClean {
		t.Fatalf("repaired audit = %+v", rep)
	}
	backup, err := os.ReadFile(res.Plan.Backup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backup, original) {
		t.Fatal("backup does not match the original")
	}
}

func TestApplyAllLeavesCleanFilesAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dirty := filepath.Join(dir, "dirty.nes")
	clean := filepath.Join(dir, "clean.nes")
	if err := os.WriteFile(dirty, dirtyNES(), 0o644); err != nil {
		t.Fatal(err)
	}
	cleanBytes := cleanNES()
	if err := os.WriteFile(clean, cleanBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	plans, err := PlanPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.Confirm = true
	if _, err := ApplyAll(plans, opts); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(clean)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, cleanBytes) {
		t.Fatal("clean dump was rewritten")
	}
	got, err = os.ReadFile(dirty)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, dirtyNES()) {
		t.Fatal("dirty original was clobbered")
	}
}

func TestSNESAndN64RepairsWriteNewFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	snes := filepath.Join(dir, "game.smc")
	snesBytes := append(bytes.Repeat([]byte{0x00}, 512), snesPayload()...)
	if err := os.WriteFile(snes, snesBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	n64 := filepath.Join(dir, "game.v64")
	n64Bytes := v64Dump()
	if err := os.WriteFile(n64, n64Bytes, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{snes, n64} {
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := PlanFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !plan.Repairable {
			t.Fatalf("%s plan = %+v", path, plan)
		}
		opts := DefaultOptions()
		opts.Confirm = true
		res, err := Apply(plan, opts)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, original) {
			t.Fatalf("%s original was clobbered", path)
		}
		if _, err := os.Stat(res.Plan.Dest); err != nil {
			t.Fatal(err)
		}
	}
}

func dirtyNES() []byte {
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(clean[7:], []byte("DiskDude!"))
	return clean
}

func cleanNES() []byte {
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	return append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
}

func snesPayload() []byte {
	payload := make([]byte, 32768)
	copy(payload[0x7fc0:], []byte("TEST GAME TITLE HERE!"))
	payload[0x7fd5] = 0x20
	payload[0x7fdc] = 0xff
	payload[0x7fdd] = 0xff
	payload[0x7fde] = 0x00
	payload[0x7fdf] = 0x00
	return payload
}

func v64Dump() []byte {
	z64 := []byte{0x80, 0x37, 0x12, 0x40, 0, 0, 0, 0}
	out := make([]byte, len(z64))
	for i := 0; i+1 < len(z64); i += 2 {
		out[i], out[i+1] = z64[i+1], z64[i]
	}
	return out
}
