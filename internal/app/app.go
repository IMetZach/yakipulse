// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package app is the Daifuku terminal UI. Drawing goes through Daifuku
// planes. Tokyo Night themes come from LibNuri/theme. The command palette
// opens with Ctrl+P, the quick switcher with Ctrl+K, and directory picks
// use the LibNuri file browser overlay. Mouse tracking stays off unless
// the caller opts in with WithMouse.
package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/IMetZach/LibNuri/filebrowser"
	"github.com/IMetZach/LibNuri/palette"
	"github.com/IMetZach/LibNuri/switcher"
	"github.com/IMetZach/daifuku"

	"github.com/IMetZach/yakipulse/internal/command"
	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/header"
	"github.com/IMetZach/yakipulse/internal/repair"
	"github.com/IMetZach/yakipulse/internal/ui"
	"github.com/IMetZach/yakipulse/internal/version"
)

// View is the current TUI page.
type View string

const (
	ViewHome   View = "home"
	ViewAudit  View = "audit"
	ViewRepair View = "repair"
	ViewSort   View = "sort"
	ViewReplay View = "replay"
	ViewAbout  View = "about"
)

const (
	pickNone   = ""
	pickSource = "source"
	pickDAT    = "dat"
	pickOutput = "output"
)

// Model is the TUI state. Tests drive Handle without opening a real TTY.
type Model struct {
	scr          *daifuku.Screen
	cfg          config.File
	configPath   string
	theme        ui.Theme
	styles       ui.Styles
	reg          *command.Registry
	palette      *palette.Palette
	switcher     *switcher.Switcher
	browser      *filebrowser.Browser
	view         View
	status       string
	cursor       int
	width        int
	height       int
	quit         bool
	mouse        bool
	pick         string
	confirm      bool
	confirmYes   bool
	confirmMsg   string
	confirmPlane *daifuku.Plane
	confirmX     int
	confirmY     int
	confirmW     int
	confirmH     int
	audit        []header.Report
	plans        []repair.Plan
	sortLines    []string
	replays      []string
	about        []string
}

// Options start a TUI session.
type Options struct {
	Config     config.File
	ConfigPath string
	Mouse      bool
}

// New builds a model bound to scr. The caller owns Open, Flush, and Close.
func New(scr *daifuku.Screen, opts Options) (*Model, error) {
	cfg := opts.Config
	if cfg.Theme == "" {
		cfg = config.Default()
		cfg.Theme = opts.Config.Theme
		if opts.Config.Source != "" {
			cfg = opts.Config
		}
	}
	th, err := ui.Load(cfg.Theme, config.ThemeSearchPaths())
	if err != nil {
		th = ui.TokyoNight()
	}
	m := &Model{
		scr:        scr,
		cfg:        cfg,
		configPath: opts.ConfigPath,
		theme:      th,
		styles:     th.Styles(),
		reg:        command.NewRegistry(),
		view:       ViewHome,
		mouse:      opts.Mouse || cfg.MouseEnabled(),
		status:     "Ctrl+P commands  Ctrl+K jump  q quit",
	}
	if m.configPath == "" {
		m.configPath = config.ConfigPath()
	}
	if scr != nil {
		m.width, m.height = scr.Size()
		m.palette = palette.New(scr, m.reg, th)
		m.palette.SetTitle("YakiPulse Palette")
		m.switcher = switcher.New(scr, th)
		m.switcher.SetTitle("YakiPulse Jump")
	}
	m.about = version.AboutLines()
	m.register()
	m.refreshSwitcher()
	return m, nil
}

// ScreenOptions returns Daifuku Open options. Mouse tracking is included
// only when mouse is true.
func ScreenOptions(mouse bool) []daifuku.Option {
	if mouse {
		return []daifuku.Option{daifuku.WithMouse(daifuku.MouseButtons)}
	}
	return nil
}

// Run opens a real terminal and drives the event loop until quit.
func Run(opts Options) error {
	mouse := opts.Mouse || opts.Config.MouseEnabled()
	scr, err := daifuku.Open(ScreenOptions(mouse)...)
	if err != nil {
		return err
	}
	defer scr.Close()
	m, err := New(scr, opts)
	if err != nil {
		return err
	}
	m.Draw()
	if err := scr.Flush(); err != nil {
		return err
	}
	for ev := range scr.Events() {
		if _, ok := ev.(daifuku.SignalEvent); ok {
			return nil
		}
		if !m.Handle(ev) {
			continue
		}
		if m.quit {
			return nil
		}
		m.Draw()
		if err := scr.Flush(); err != nil {
			return err
		}
	}
	return nil
}

// Handle consumes one event. It returns true when the screen should redraw.
func (m *Model) Handle(ev daifuku.Event) bool {
	if m == nil || ev == nil {
		return false
	}
	if resize, ok := ev.(daifuku.ResizeEvent); ok {
		m.width, m.height = resize.Width, resize.Height
		if m.browser != nil {
			m.browser.Offer(ev)
		}
		if m.palette != nil {
			m.palette.Offer(ev)
		}
		if m.switcher != nil {
			m.switcher.Offer(ev)
		}
		if m.confirm {
			m.mountConfirm()
		}
		return true
	}
	if m.browser != nil && m.browser.IsOpen() {
		consumed := m.browser.Offer(ev)
		m.finishPick()
		return consumed || true
	}
	if m.palette != nil && m.palette.IsOpen() && m.palette.Offer(ev) {
		m.finishPalette()
		return true
	}
	if m.switcher != nil && m.switcher.IsOpen() && m.switcher.Offer(ev) {
		m.finishSwitcher()
		return true
	}
	if m.confirm {
		return m.handleConfirm(ev)
	}
	if m.palette != nil && m.palette.Offer(ev) {
		m.finishPalette()
		return true
	}
	if m.switcher != nil && m.switcher.Offer(ev) {
		m.finishSwitcher()
		return true
	}
	key, ok := ev.(daifuku.KeyEvent)
	if !ok {
		return false
	}
	return m.handleKey(key)
}

func (m *Model) handleKey(ev daifuku.KeyEvent) bool {
	k := ev.Key
	if k.Code == daifuku.KeyRune && k.Mod == daifuku.ModCtrl && (k.Rune == 'c') {
		m.quit = true
		return true
	}
	if k.Code == daifuku.KeyRune && k.Mod == 0 && (k.Rune == 'q' || k.Rune == 'Q') {
		m.quit = true
		return true
	}
	switch k.Code {
	case daifuku.KeyUp:
		m.move(-1)
		return true
	case daifuku.KeyDown:
		m.move(1)
		return true
	case daifuku.KeyEnter:
		m.activate()
		return true
	case daifuku.KeyEscape:
		m.view = ViewHome
		m.status = "home"
		return true
	}
	if k.Code == daifuku.KeyRune && k.Mod == 0 {
		switch k.Rune {
		case 'j':
			m.move(1)
			return true
		case 'k':
			m.move(-1)
			return true
		case '1':
			m.openView(ViewHome)
			return true
		case '2':
			m.openView(ViewAudit)
			return true
		case '3':
			m.openView(ViewRepair)
			return true
		case '4':
			m.openView(ViewSort)
			return true
		case '5':
			m.openView(ViewReplay)
			return true
		}
	}
	return false
}

// Confirming reports whether a repair confirmation is showing.
func (m *Model) Confirming() bool { return m != nil && m.confirm }

// ConfirmYes reports whether the Yes button holds focus on the confirm modal.
func (m *Model) ConfirmYes() bool { return m != nil && m.confirm && m.confirmYes }

// ConfirmPlane is the live confirm overlay. Tests read cells from it.
func (m *Model) ConfirmPlane() *daifuku.Plane {
	if m == nil {
		return nil
	}
	return m.confirmPlane
}

func (m *Model) move(delta int) {
	n := m.listLen()
	if n == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
}

func (m *Model) listLen() int {
	switch m.view {
	case ViewHome:
		return 6
	case ViewAudit:
		return len(m.audit)
	case ViewRepair:
		return len(m.plans)
	case ViewSort:
		return len(m.sortLines)
	case ViewReplay:
		return len(m.replays)
	case ViewAbout:
		return len(m.about)
	}
	return 0
}

func (m *Model) activate() {
	switch m.view {
	case ViewHome:
		switch m.cursor {
		case 0:
			m.openPicker(pickSource)
		case 1:
			m.openPicker(pickDAT)
		case 2:
			m.openPicker(pickOutput)
		case 3:
			m.openView(ViewAudit)
		case 4:
			m.openView(ViewRepair)
		case 5:
			m.openView(ViewSort)
		}
	case ViewRepair:
		m.beginRepairConfirm()
	case ViewReplay:
		if m.cursor >= 0 && m.cursor < len(m.replays) {
			m.runReplay(m.replays[m.cursor], true)
		}
	}
}

func (m *Model) openView(view View) {
	m.view = view
	m.cursor = 0
	switch view {
	case ViewHome:
		m.status = "home"
	case ViewAudit:
		m.loadAudit()
	case ViewRepair:
		m.loadRepair()
	case ViewSort:
		m.loadSortPlan()
	case ViewReplay:
		m.loadReplays()
	case ViewAbout:
		m.status = "about"
	}
	m.refreshSwitcher()
}

func (m *Model) finishPalette() {
	if m.palette == nil {
		return
	}
	cmd, ok := m.palette.Chosen()
	if !ok {
		return
	}
	if cmd.Handler != nil {
		_ = cmd.Handler(context.Background())
	}
}

func (m *Model) finishSwitcher() {
	if m.switcher == nil {
		return
	}
	item, ok := m.switcher.Chosen()
	if !ok {
		return
	}
	switch item.ID {
	case "home":
		m.openView(ViewHome)
	case "audit":
		m.openView(ViewAudit)
	case "repair":
		m.openView(ViewRepair)
	case "sort":
		m.openView(ViewSort)
	case "replay":
		m.openView(ViewReplay)
	case "about":
		m.openView(ViewAbout)
	default:
		if strings.HasPrefix(item.ID, "replay:") {
			m.runReplay(strings.TrimPrefix(item.ID, "replay:"), true)
		}
	}
}

func (m *Model) refreshSwitcher() {
	if m.switcher == nil {
		return
	}
	items := []switcher.Item{
		{ID: "home", Title: "Home", Description: "source, DAT, and output directories", Category: "view"},
		{ID: "audit", Title: "Audit", Description: "header audit", Category: "view"},
		{ID: "repair", Title: "Repair", Description: "safe header repair", Category: "view"},
		{ID: "sort", Title: "Sort", Description: "dry-run sort plan", Category: "view"},
		{ID: "replay", Title: "Replays", Description: "saved Replays", Category: "view"},
		{ID: "about", Title: "About", Description: "version, commit, build date, and license", Category: "view"},
	}
	for _, name := range m.replays {
		items = append(items, switcher.Item{ID: "replay:" + name, Title: name, Description: "saved Replay", Category: "replay"})
	}
	m.switcher.SetItems(items)
}

// PaletteOpen reports whether the command palette is showing.
func (m *Model) PaletteOpen() bool { return m != nil && m.palette != nil && m.palette.IsOpen() }

// SwitcherOpen reports whether the quick switcher is showing.
func (m *Model) SwitcherOpen() bool { return m != nil && m.switcher != nil && m.switcher.IsOpen() }

// BrowserOpen reports whether the file browser overlay is showing.
func (m *Model) BrowserOpen() bool { return m != nil && m.browser != nil && m.browser.IsOpen() }

// View is the current page.
func (m *Model) CurrentView() View {
	if m == nil {
		return ""
	}
	return m.view
}

// Quit reports whether the UI asked to exit.
func (m *Model) Quit() bool { return m != nil && m.quit }

// Status is the footer message.
func (m *Model) Status() string {
	if m == nil {
		return ""
	}
	return m.status
}

// MouseEnabled reports the opt-in mouse setting used to open the screen.
func (m *Model) MouseEnabled() bool { return m != nil && m.mouse }

// ThemeName is the loaded theme.
func (m *Model) ThemeName() string {
	if m == nil {
		return ""
	}
	return m.theme.Name
}

func (m *Model) sourcePath() string {
	path, _ := m.cfg.ResolvedSource()
	return path
}

func (m *Model) datPath() string {
	path, _ := m.cfg.ResolvedDATDir()
	return path
}

func (m *Model) outputPath() string {
	path, _ := m.cfg.ResolvedOutputDir()
	return path
}

func emptyDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func (m *Model) persist() {
	if m.configPath == "" {
		return
	}
	if err := config.Save(m.configPath, m.cfg); err != nil {
		m.status = err.Error()
	}
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func formatErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func clip(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "…"
}

func sprintf(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}
