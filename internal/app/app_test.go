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
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/version"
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

func TestAboutFromPaletteAndSwitcher(t *testing.T) {
	m, _ := testModel(t, false)
	if !m.Handle(ctrl('p')) {
		t.Fatal("Ctrl+P was not handled")
	}
	if !m.PaletteOpen() {
		t.Fatal("Ctrl+P did not open the palette")
	}
	for _, r := range "About" {
		m.Handle(runeKey(r))
	}
	m.Handle(key(daifuku.KeyEnter))
	if m.PaletteOpen() {
		t.Fatal("Enter left the palette open")
	}
	if m.CurrentView() != ViewAbout {
		t.Fatalf("palette About view = %q", m.CurrentView())
	}
	assertAboutDrawn(t, m)

	m.openView(ViewHome)
	if !m.Handle(ctrl('k')) {
		t.Fatal("Ctrl+K was not handled")
	}
	if !m.SwitcherOpen() {
		t.Fatal("Ctrl+K did not open the switcher")
	}
	for _, r := range "About" {
		m.Handle(runeKey(r))
	}
	m.Handle(key(daifuku.KeyEnter))
	if m.SwitcherOpen() {
		t.Fatal("Enter left the switcher open")
	}
	if m.CurrentView() != ViewAbout {
		t.Fatalf("switcher About view = %q", m.CurrentView())
	}
	assertAboutDrawn(t, m)
}

func assertAboutDrawn(t *testing.T, m *Model) {
	t.Helper()
	m.Draw()
	var body strings.Builder
	for y := 2; y < 2+len(m.about); y++ {
		body.WriteString(m.RootText(y))
		body.WriteByte('\n')
	}
	got := body.String()
	for _, line := range version.AboutLines() {
		if !strings.Contains(got, line) {
			t.Errorf("About overlay missing %q\n%s", line, got)
		}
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

func TestSortPlanShowsMultiDiscM3U(t *testing.T) {
	root := t.TempDir()
	roms := filepath.Join(root, "roms")
	dats := filepath.Join(root, "dats")
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(roms, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dats, 0o755); err != nil {
		t.Fatal(err)
	}
	one := []byte("TUI-DISC-ONE")
	two := []byte("TUI-DISC-TWO")
	if err := os.WriteFile(filepath.Join(roms, "TUI (USA) (Disc 1).iso"), one, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roms, "TUI (USA) (Disc 2).iso"), two, 0o644); err != nil {
		t.Fatal(err)
	}
	item1 := hash.HashBytes(one, "TUI (USA) (Disc 1).iso")
	item2 := hash.HashBytes(two, "TUI (USA) (Disc 2).iso")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Sony - PlayStation</name></header>
	<game name="TUI (USA) (Disc 1)"><description>TUI (USA) (Disc 1)</description>
		<rom name="TUI (USA) (Disc 1).iso" size="` + itoaApp(item1.Digest.Size) + `" crc="` + item1.Digest.CRC32 + `" sha1="` + item1.Digest.SHA1 + `"/>
	</game>
	<game name="TUI (USA) (Disc 2)"><description>TUI (USA) (Disc 2)</description>
		<rom name="TUI (USA) (Disc 2).iso" size="` + itoaApp(item2.Digest.Size) + `" crc="` + item2.Digest.CRC32 + `" sha1="` + item2.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(dats, "psx.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	off := false
	cfg.OneGameOneROM = &off
	cfg.Source = roms
	cfg.DATDir = dats
	cfg.OutputDir = out
	cfg.FolderStandard = "batocera"
	m, _ := testModelCfg(t, cfg, false)
	m.openView(ViewSort)
	found := false
	for _, line := range m.sortLines {
		if strings.Contains(line, "m3u-plan") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("sort plan missing m3u: %v", m.sortLines)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("TUI sort plan wrote output")
	}
}

func itoaApp(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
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
