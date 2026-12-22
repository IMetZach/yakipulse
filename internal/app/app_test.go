// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/daifuku"

	"github.com/IMetZach/yakipulse/internal/config"
)

func TestCtrlPOpensPaletteAndCtrlKOpensSwitcher(t *testing.T) {
	m, _ := testModel(t, false)
	if m.PaletteOpen() || m.SwitcherOpen() {
		t.Fatal("overlays started open")
	}
	if !m.Handle(ctrl('p')) {
		t.Fatal("Ctrl+P was not handled")
	}
	if !m.PaletteOpen() {
		t.Fatal("Ctrl+P did not open the palette")
	}
	if m.Handle(ctrl('k')) && m.SwitcherOpen() {
		t.Fatal("Ctrl+K opened the switcher while the palette was open")
	}
	m.Handle(key(daifuku.KeyEscape))
	if m.PaletteOpen() {
		t.Fatal("Escape left the palette open")
	}
	if !m.Handle(ctrl('k')) {
		t.Fatal("Ctrl+K was not handled")
	}
	if !m.SwitcherOpen() {
		t.Fatal("Ctrl+K did not open the switcher")
	}
	m.Draw()
	if !bytes.Contains([]byte(m.RootText(0)), []byte("YakiPulse")) {
		t.Fatalf("header = %q", m.RootText(0))
	}
}

func TestFileBrowserOverlayBlocksSuiteChords(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Source = dir
	m, _ := testModelCfg(t, cfg, false)
	m.openPicker(pickSource)
	if !m.BrowserOpen() {
		t.Fatal("file browser did not open")
	}
	m.Handle(ctrl('p'))
	if m.PaletteOpen() {
		t.Fatal("Ctrl+P opened the palette while the file browser was open")
	}
	m.Handle(ctrl('k'))
	if m.SwitcherOpen() {
		t.Fatal("Ctrl+K opened the switcher while the file browser was open")
	}
	m.Handle(key(daifuku.KeyEscape))
	if m.BrowserOpen() {
		t.Fatal("Escape left the file browser open")
	}
	m.Handle(ctrl('p'))
	if !m.PaletteOpen() {
		t.Fatal("Ctrl+P did not open the palette after the browser closed")
	}
}

func TestThemeCycleAndMouseOptIn(t *testing.T) {
	if got := ScreenOptions(false); len(got) != 0 {
		t.Fatalf("default Open options = %d, want no WithMouse", len(got))
	}
	if got := ScreenOptions(true); len(got) != 1 {
		t.Fatalf("mouse Open options = %d, want WithMouse", len(got))
	}
	m, _ := testModel(t, false)
	if m.ThemeName() != "tokyo-night" && m.theme.Name != "tokyo-night" {
		t.Fatalf("theme = %q", m.theme.Name)
	}
	m.cycleTheme()
	if m.cfg.Theme != "tokyo-night-storm" {
		t.Fatalf("cycled theme = %q", m.cfg.Theme)
	}
	m.cycleTheme()
	if m.cfg.Theme != "tokyo-night-light" {
		t.Fatalf("cycled theme = %q", m.cfg.Theme)
	}
}

func TestRepairConfirmDoesNotWriteUntilYes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dirty.nes")
	original := dirtyNES()
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Source = dir
	m, _ := testModelCfg(t, cfg, false)
	m.openView(ViewRepair)
	m.beginRepairConfirm()
	if !m.Confirming() {
		t.Fatal("expected repair confirm")
	}
	m.Handle(runeKey('n'))
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("cancelled repair changed the original")
	}
}

func testModel(t *testing.T, mouse bool) (*Model, *daifuku.Screen) {
	t.Helper()
	return testModelCfg(t, config.Default(), mouse)
}

func testModelCfg(t *testing.T, cfg config.File, mouse bool) (*Model, *daifuku.Screen) {
	t.Helper()
	scr := openScreen(t, 80, 24, mouse)
	m, err := New(scr, Options{Config: cfg, ConfigPath: filepath.Join(t.TempDir(), "config.toml"), Mouse: mouse})
	if err != nil {
		t.Fatal(err)
	}
	return m, scr
}

func openScreen(t *testing.T, w, h int, mouse bool) *daifuku.Screen {
	t.Helper()
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pr.Close()
		pw.Close()
	})
	opts := []daifuku.Option{
		daifuku.WithInput(pr),
		daifuku.WithOutput(&bytes.Buffer{}),
		daifuku.WithSize(w, h),
		daifuku.WithoutTTY(),
		daifuku.WithProfile("kitty"),
	}
	opts = append(opts, ScreenOptions(mouse)...)
	scr, err := daifuku.Open(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { scr.Close() })
	return scr
}

func runeKey(r rune) daifuku.KeyEvent {
	return daifuku.KeyEvent{Key: daifuku.Key{Code: daifuku.KeyRune, Rune: r}}
}

func ctrl(r rune) daifuku.KeyEvent {
	return daifuku.KeyEvent{Key: daifuku.Key{Code: daifuku.KeyRune, Rune: r, Mod: daifuku.ModCtrl}}
}

func key(c daifuku.KeyCode) daifuku.KeyEvent {
	return daifuku.KeyEvent{Key: daifuku.Key{Code: c}}
}

func dirtyNES() []byte {
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(clean[7:], []byte("DiskDude!"))
	return clean
}
