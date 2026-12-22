// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package app

import (
	"fmt"
)

// Draw paints the current view and any open overlay. The caller flushes.
func (m *Model) Draw() {
	if m == nil || m.scr == nil {
		return
	}
	if m.width < 1 || m.height < 1 {
		m.width, m.height = m.scr.Size()
	}
	st := m.styles
	m.scr.Clear()
	root := m.scr.Root()
	if root != nil {
		root.SetBase(st.Normal)
		root.Fill(st.Normal)
	}
	m.drawHeader()
	m.drawBody()
	m.drawFooter()
	if m.confirm {
		m.drawConfirm()
	}
	if m.palette != nil {
		m.palette.Draw()
	}
	if m.switcher != nil {
		m.switcher.Draw()
	}
	if m.browser != nil {
		m.browser.Draw()
	}
}

func (m *Model) drawHeader() {
	st := m.styles
	title := fmt.Sprintf(" YakiPulse  %s  %s ", m.view, m.theme.Name)
	m.scr.SetString(0, 0, clip(title, m.width), st.Status)
	for x := len([]rune(title)); x < m.width; x++ {
		m.scr.SetCell(x, 0, ' ', st.Status)
	}
}

func (m *Model) drawFooter() {
	st := m.styles
	y := m.height - 1
	if y < 1 {
		return
	}
	line := " " + m.status + " "
	m.scr.SetString(0, y, clip(line, m.width), st.Status)
	for x := len([]rune(line)); x < m.width; x++ {
		m.scr.SetCell(x, y, ' ', st.Status)
	}
}

func (m *Model) drawBody() {
	switch m.view {
	case ViewAbout:
		m.drawAbout()
	case ViewHome:
		m.drawHome()
	case ViewAudit:
		m.drawAudit()
	case ViewRepair:
		m.drawRepair()
	case ViewSort:
		m.drawLines(m.sortLines)
	case ViewReplay:
		m.drawReplays()
	default:
		m.drawHome()
	}
}

func (m *Model) drawHome() {
	rows := []string{
		"Source   " + emptyDash(m.sourcePath()),
		"DAT      " + emptyDash(m.datPath()),
		"Output   " + emptyDash(m.outputPath()),
		"Audit headers",
		"Plan / apply header repair",
		"Plan sort (dry-run)",
	}
	m.drawSelectable(rows)
}

func (m *Model) drawAudit() {
	if len(m.audit) == 0 {
		m.scr.SetString(1, 2, "no audit reports", m.styles.Muted)
		return
	}
	rows := make([]string, len(m.audit))
	for i, rep := range m.audit {
		rows[i] = fmt.Sprintf("%-10s %-12s %s", rep.Status, emptyDash(rep.Format), rep.DisplayPath())
	}
	m.drawSelectable(rows)
}

func (m *Model) drawRepair() {
	if len(m.plans) == 0 {
		m.scr.SetString(1, 2, "no repair plans", m.styles.Muted)
		return
	}
	start := 2
	if m.cursor >= 0 && m.cursor < len(m.plans) {
		plan := m.plans[m.cursor]
		m.scr.SetString(1, 2, clip("before "+plan.BeforeHead+"  crc "+plan.BeforeHash.CRC32, m.width-2), m.styles.Muted)
		m.scr.SetString(1, 3, clip("after  "+plan.AfterHead+"  crc "+plan.AfterHash.CRC32, m.width-2), m.styles.Muted)
		start = 5
	}
	visible := m.height - start - 1
	if visible < 1 {
		return
	}
	offset := 0
	if m.cursor >= visible {
		offset = m.cursor - visible + 1
	}
	for i := 0; i < visible && offset+i < len(m.plans); i++ {
		plan := m.plans[offset+i]
		label := "skip"
		if plan.Repairable {
			label = "repair"
		}
		line := fmt.Sprintf("%-6s %s", label, plan.Path)
		if plan.Member != "" {
			line += "!" + plan.Member
		}
		if plan.SkipReason != "" && !plan.Repairable {
			line += "  (" + plan.SkipReason + ")"
		}
		st := m.styles.Normal
		if offset+i == m.cursor {
			st = m.styles.Selected
		}
		m.scr.SetString(1, start+i, clip(line, m.width-2), st)
	}
}

func (m *Model) drawReplays() {
	if len(m.replays) == 0 {
		m.scr.SetString(1, 2, "no saved Replays", m.styles.Muted)
		return
	}
	m.drawSelectable(m.replays)
}

func (m *Model) drawAbout() {
	for i, line := range m.about {
		m.scr.SetString(2, 2+i, line, m.styles.Bright)
	}
}

func (m *Model) drawLines(lines []string) {
	if len(lines) == 0 {
		m.scr.SetString(1, 2, "empty", m.styles.Muted)
		return
	}
	m.drawSelectable(lines)
}

func (m *Model) drawSelectable(rows []string) {
	visible := m.height - 3
	if visible < 1 {
		return
	}
	offset := 0
	if m.cursor >= visible {
		offset = m.cursor - visible + 1
	}
	for i := 0; i < visible && offset+i < len(rows); i++ {
		st := m.styles.Normal
		if offset+i == m.cursor {
			st = m.styles.Selected
		}
		m.scr.SetString(1, 2+i, clip(rows[offset+i], m.width-2), st)
	}
}

func (m *Model) drawConfirm() {
	w, h := 64, 5
	if w > m.width-2 {
		w = m.width - 2
	}
	if w < 8 {
		w = m.width
	}
	x := (m.width - w) / 2
	y := (m.height - h) / 2
	plane := m.scr.NewPlane(x, y, w, h)
	if plane == nil {
		m.scr.SetString(1, m.height/2, clip(m.confirmMsg, m.width-2), m.styles.Accent)
		return
	}
	plane.SetZ(20)
	plane.Fill(m.styles.Palette)
	plane.SetString(1, 1, clip(m.confirmMsg, w-2), m.styles.Bright)
	plane.SetString(1, 3, "y confirm   n cancel", m.styles.Muted)
}

// RootText reads a row from the root plane. Tests use it after Draw.
func (m *Model) RootText(y int) string {
	if m == nil || m.scr == nil {
		return ""
	}
	root := m.scr.Root()
	if root == nil {
		return ""
	}
	w, _ := root.Size()
	var out []rune
	for x := 0; x < w; x++ {
		cell, ok := root.Cell(x, y)
		if !ok || cell.Width == 0 {
			continue
		}
		if cell.Rune == 0 {
			out = append(out, ' ')
			continue
		}
		out = append(out, cell.Rune)
	}
	return string(out)
}
