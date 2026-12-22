// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMetZach/daifuku"

	"github.com/IMetZach/yakipulse/internal/config"
)

func TestHeaderRepairConfirmOpensAndShowsButtonFocus(t *testing.T) {
	m, path, original := repairConfirmModel(t, false)
	m.Handle(key(daifuku.KeyEnter))
	if !m.Confirming() {
		t.Fatal("Enter on the repair view did not open the confirmation modal")
	}
	if !m.ConfirmYes() {
		t.Fatal("confirm modal opened without Yes focused")
	}
	m.Draw()
	plane := m.ConfirmPlane()
	if plane == nil {
		t.Fatal("confirm plane was not mounted")
	}
	got := planeText(plane)
	if !strings.Contains(got, "Write backups") || !strings.Contains(got, "Yes") || !strings.Contains(got, "No") {
		t.Fatalf("confirm plane text = %q", got)
	}
	assertButtonFocus(t, m, true)
	assertUnchanged(t, path, original)
}

func TestHeaderRepairConfirmNavigatesYesAndNo(t *testing.T) {
	m, _, _ := repairConfirmModel(t, false)
	m.beginRepairConfirm()
	m.Draw()
	if !m.ConfirmYes() {
		t.Fatal("expected Yes focus")
	}
	m.Handle(key(daifuku.KeyTab))
	if m.ConfirmYes() {
		t.Fatal("Tab did not move focus to No")
	}
	m.Draw()
	assertButtonFocus(t, m, false)
	m.Handle(key(daifuku.KeyLeft))
	if !m.ConfirmYes() {
		t.Fatal("Left did not move focus to Yes")
	}
	m.Handle(key(daifuku.KeyRight))
	if m.ConfirmYes() {
		t.Fatal("Right did not move focus to No")
	}
	m.Handle(key(daifuku.KeyUp))
	if !m.ConfirmYes() {
		t.Fatal("Up did not move focus to Yes")
	}
	m.Handle(key(daifuku.KeyDown))
	if m.ConfirmYes() {
		t.Fatal("Down did not move focus to No")
	}
}

func TestHeaderRepairConfirmYesWritesBackupAndRepairedFile(t *testing.T) {
	m, path, original := repairConfirmModel(t, false)
	m.Handle(key(daifuku.KeyEnter))
	if !m.Confirming() {
		t.Fatal("expected confirm modal")
	}
	m.Handle(runeKey('y'))
	if m.Confirming() {
		t.Fatal("y left the confirm modal open")
	}
	if m.ConfirmPlane() != nil {
		t.Fatal("y left the confirm plane mounted")
	}
	assertRepaired(t, path, original)
}

func TestHeaderRepairConfirmEnterActivatesFocusedButton(t *testing.T) {
	m, path, original := repairConfirmModel(t, false)
	m.beginRepairConfirm()
	m.Handle(key(daifuku.KeyTab))
	m.Handle(key(daifuku.KeyEnter))
	if m.Confirming() {
		t.Fatal("Enter on No left the modal open")
	}
	assertUnchanged(t, path, original)
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("Enter on No wrote a backup")
	}

	m2, path2, original2 := repairConfirmModel(t, false)
	m2.beginRepairConfirm()
	m2.Handle(key(daifuku.KeyEnter))
	if m2.Confirming() {
		t.Fatal("Enter on Yes left the modal open")
	}
	assertRepaired(t, path2, original2)
}

func TestHeaderRepairConfirmCancelWithNAndEsc(t *testing.T) {
	m, path, original := repairConfirmModel(t, false)
	m.beginRepairConfirm()
	m.Handle(runeKey('n'))
	if m.Confirming() || m.ConfirmPlane() != nil {
		t.Fatal("n did not close the confirm modal")
	}
	assertUnchanged(t, path, original)

	m2, path2, original2 := repairConfirmModel(t, false)
	m2.beginRepairConfirm()
	m2.Handle(key(daifuku.KeyEscape))
	if m2.Confirming() || m2.ConfirmPlane() != nil {
		t.Fatal("Esc did not close the confirm modal")
	}
	assertUnchanged(t, path2, original2)
}

func TestHeaderRepairConfirmBlocksPaletteChord(t *testing.T) {
	m, _, _ := repairConfirmModel(t, false)
	m.beginRepairConfirm()
	m.Handle(ctrl('p'))
	if m.PaletteOpen() {
		t.Fatal("Ctrl+P opened the palette while the confirm modal was active")
	}
	if !m.Confirming() {
		t.Fatal("Ctrl+P closed the confirm modal")
	}
	m.Handle(ctrl('k'))
	if m.SwitcherOpen() {
		t.Fatal("Ctrl+K opened the switcher while the confirm modal was active")
	}
}

func TestHeaderRepairConfirmMouseClick(t *testing.T) {
	m, path, original := repairConfirmModel(t, true)
	m.beginRepairConfirm()
	m.Draw()
	plane := m.ConfirmPlane()
	if plane == nil {
		t.Fatal("confirm plane was not mounted")
	}
	ox, oy := plane.Origin()
	m.Handle(daifuku.MouseEvent{X: ox + m.confirmNoX(), Y: oy + confirmBtnY, Button: daifuku.ButtonLeft, Action: daifuku.MousePress})
	if m.Confirming() {
		t.Fatal("clicking No left the confirm modal open")
	}
	assertUnchanged(t, path, original)

	m2, path2, original2 := repairConfirmModel(t, true)
	m2.beginRepairConfirm()
	m2.Draw()
	plane = m2.ConfirmPlane()
	ox, oy = plane.Origin()
	m2.Handle(daifuku.MouseEvent{X: ox + confirmYesX, Y: oy + confirmBtnY, Button: daifuku.ButtonLeft, Action: daifuku.MousePress})
	if m2.Confirming() {
		t.Fatal("clicking Yes left the confirm modal open")
	}
	assertRepaired(t, path2, original2)

	m3, _, _ := repairConfirmModel(t, false)
	m3.beginRepairConfirm()
	m3.Draw()
	plane = m3.ConfirmPlane()
	ox, oy = plane.Origin()
	m3.Handle(daifuku.MouseEvent{X: ox + confirmYesX, Y: oy + confirmBtnY, Button: daifuku.ButtonLeft, Action: daifuku.MousePress})
	if !m3.Confirming() {
		t.Fatal("mouse click closed the modal without mouse tracking")
	}
}

func TestHeaderRepairConfirmResizeKeepsSingleModal(t *testing.T) {
	m, _, _ := repairConfirmModel(t, false)
	m.beginRepairConfirm()
	m.Draw()
	first := m.ConfirmPlane()
	if first == nil {
		t.Fatal("confirm plane was not mounted")
	}
	m.Draw()
	if m.ConfirmPlane() != first {
		t.Fatal("redraw mounted a second confirm plane")
	}
	ox, oy := first.Origin()
	m.Handle(daifuku.ResizeEvent{Width: 100, Height: 30})
	m.Draw()
	plane := m.ConfirmPlane()
	if plane == nil {
		t.Fatal("resize unmounted the confirm plane")
	}
	nx, ny := plane.Origin()
	if nx == ox && ny == oy {
		t.Fatalf("confirm plane stayed at %d,%d after resize", ox, oy)
	}
	wantX, wantY, _, _ := m.confirmRect()
	if nx != wantX || ny != wantY {
		t.Fatalf("resized confirm origin = %d,%d, want %d,%d", nx, ny, wantX, wantY)
	}
	if !m.Confirming() {
		t.Fatal("resize closed the confirm modal")
	}
	got := planeText(plane)
	if strings.Count(got, "Write backups") != 1 {
		t.Fatalf("resized confirm plane text = %q", got)
	}
	m.Handle(runeKey('n'))
	m.Draw()
	if m.ConfirmPlane() != nil {
		t.Fatal("cancel after resize left a confirm plane mounted")
	}
}

func TestOpenOverlaysStillConsumeKeys(t *testing.T) {
	m, _ := testModel(t, false)
	m.Handle(ctrl('p'))
	if !m.PaletteOpen() {
		t.Fatal("palette did not open")
	}
	m.Handle(runeKey('q'))
	if m.Quit() {
		t.Fatal("q quit while the palette was open")
	}
	m.Handle(key(daifuku.KeyEscape))
	if m.PaletteOpen() {
		t.Fatal("Esc left the palette open")
	}

	m.Handle(ctrl('k'))
	if !m.SwitcherOpen() {
		t.Fatal("switcher did not open")
	}
	m.Handle(runeKey('q'))
	if m.Quit() {
		t.Fatal("q quit while the switcher was open")
	}
	m.Handle(key(daifuku.KeyEscape))
	if m.SwitcherOpen() {
		t.Fatal("Esc left the switcher open")
	}

	m.openView(ViewAbout)
	if m.CurrentView() != ViewAbout {
		t.Fatal("About view did not open")
	}
	m.Handle(key(daifuku.KeyEscape))
	if m.CurrentView() != ViewHome {
		t.Fatal("Esc did not leave About")
	}
}

func repairConfirmModel(t *testing.T, mouse bool) (*Model, string, []byte) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "dirty.nes")
	original := dirtyNES()
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Source = dir
	m, _ := testModelCfg(t, cfg, mouse)
	m.openView(ViewRepair)
	if len(m.plans) == 0 {
		t.Fatal("no repair plans")
	}
	return m, path, original
}

func planeText(plane *daifuku.Plane) string {
	if plane == nil {
		return ""
	}
	w, h := plane.Size()
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cell, ok := plane.Cell(x, y)
			if !ok || cell.Width == 0 {
				continue
			}
			if cell.Rune == 0 {
				b.WriteByte(' ')
				continue
			}
			b.WriteRune(cell.Rune)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func assertButtonFocus(t *testing.T, m *Model, yes bool) {
	t.Helper()
	plane := m.ConfirmPlane()
	if plane == nil {
		t.Fatal("confirm plane missing")
	}
	yesCell, ok := plane.Cell(confirmYesX, confirmBtnY)
	if !ok {
		t.Fatal("Yes button cell missing")
	}
	noCell, ok := plane.Cell(m.confirmNoX(), confirmBtnY)
	if !ok {
		t.Fatal("No button cell missing")
	}
	selected := m.styles.PaletteSelected
	if yes {
		if yesCell.Style.BG != selected.BG {
			t.Fatalf("Yes background = %#v, want selected %#v", yesCell.Style.BG, selected.BG)
		}
		if noCell.Style.BG == selected.BG && yesCell.Style.BG == noCell.Style.BG && selected.BG != m.styles.Palette.BG {
			t.Fatal("No also drew as selected")
		}
		return
	}
	if noCell.Style.BG != selected.BG {
		t.Fatalf("No background = %#v, want selected %#v", noCell.Style.BG, selected.BG)
	}
}

func assertUnchanged(t *testing.T, path string, original []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("original dump changed")
	}
}

func assertRepaired(t *testing.T, path string, original []byte) {
	t.Helper()
	assertUnchanged(t, path, original)
	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backup, original) {
		t.Fatal("backup did not match the original dump")
	}
	repaired := strings.TrimSuffix(path, filepath.Ext(path)) + ".repaired" + filepath.Ext(path)
	got, err := os.ReadFile(repaired)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(got, original) {
		t.Fatal("repaired file matched the dirty original")
	}
	if len(got) < 16 || string(got[:4]) != "NES\x1a" {
		t.Fatalf("repaired header = %q", got[:min(16, len(got))])
	}
}
