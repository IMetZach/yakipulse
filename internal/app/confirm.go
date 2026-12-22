// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package app

import "github.com/IMetZach/daifuku"

const (
	confirmYesLabel = " Yes "
	confirmNoLabel  = " No "
	confirmHint     = "Tab/arrows  Enter  y/n  Esc"
	confirmBtnY     = 3
	confirmYesX     = 2
)

func (m *Model) confirmNoX() int {
	return confirmYesX + len([]rune(confirmYesLabel)) + 2
}

func (m *Model) confirmRect() (x, y, w, h int) {
	w, h = 64, 7
	if w > m.width-2 {
		w = m.width - 2
	}
	if w < 8 {
		w = m.width
	}
	if h > m.height-2 {
		h = m.height - 2
	}
	if h < 4 {
		h = m.height
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	x = (m.width - w) / 2
	y = (m.height - h) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return x, y, w, h
}

func (m *Model) mountConfirm() {
	if m == nil || m.scr == nil || !m.confirm {
		return
	}
	x, y, w, h := m.confirmRect()
	if m.confirmPlane != nil && m.confirmX == x && m.confirmY == y && m.confirmW == w && m.confirmH == h {
		return
	}
	m.unmountConfirm()
	plane := m.scr.NewPlane(x, y, w, h)
	if plane == nil {
		return
	}
	plane.SetBase(m.styles.Palette)
	plane.Fill(m.styles.Palette)
	plane.Raise()
	m.confirmPlane = plane
	m.confirmX, m.confirmY, m.confirmW, m.confirmH = x, y, w, h
}

func (m *Model) unmountConfirm() {
	if m == nil {
		return
	}
	if m.confirmPlane != nil {
		m.confirmPlane.Close()
		m.confirmPlane = nil
	}
	m.confirmX, m.confirmY, m.confirmW, m.confirmH = 0, 0, 0, 0
}

func (m *Model) closeConfirm(status string) {
	m.confirm = false
	m.confirmYes = false
	m.unmountConfirm()
	if status != "" {
		m.status = status
	}
}

func (m *Model) acceptConfirm() {
	yes := m.confirmYes
	m.closeConfirm("")
	if yes {
		m.applyRepair()
		return
	}
	m.status = "repair cancelled; originals unchanged"
}

func (m *Model) cancelConfirm() {
	m.closeConfirm("repair cancelled; originals unchanged")
}

func (m *Model) handleConfirm(ev daifuku.Event) bool {
	if mouse, ok := ev.(daifuku.MouseEvent); ok {
		return m.handleConfirmMouse(mouse)
	}
	key, ok := ev.(daifuku.KeyEvent)
	if !ok {
		return true
	}
	k := key.Key
	switch k.Code {
	case daifuku.KeyEscape:
		m.cancelConfirm()
		return true
	case daifuku.KeyEnter:
		m.acceptConfirm()
		return true
	case daifuku.KeyTab, daifuku.KeyLeft, daifuku.KeyRight, daifuku.KeyUp, daifuku.KeyDown:
		m.confirmYes = !m.confirmYes
		return true
	}
	if k.Code == daifuku.KeyRune && k.Mod == 0 {
		switch k.Rune {
		case 'y', 'Y':
			m.confirmYes = true
			m.acceptConfirm()
			return true
		case 'n', 'N':
			m.confirmYes = false
			m.cancelConfirm()
			return true
		case 'h', 'l':
			m.confirmYes = !m.confirmYes
			return true
		}
	}
	return true
}

func (m *Model) handleConfirmMouse(me daifuku.MouseEvent) bool {
	if m.scr == nil || !m.scr.Info().MouseEnabled {
		return true
	}
	if me.Action != daifuku.MousePress || me.Button != daifuku.ButtonLeft {
		return true
	}
	m.mountConfirm()
	if m.confirmPlane == nil {
		return true
	}
	ox, oy := m.confirmPlane.Origin()
	lx, ly := me.X-ox, me.Y-oy
	w, h := m.confirmPlane.Size()
	if lx < 0 || ly < 0 || lx >= w || ly >= h {
		m.cancelConfirm()
		return true
	}
	if ly != confirmBtnY {
		return true
	}
	yesW := len([]rune(confirmYesLabel))
	noX := m.confirmNoX()
	noW := len([]rune(confirmNoLabel))
	if lx >= confirmYesX && lx < confirmYesX+yesW {
		m.confirmYes = true
		m.acceptConfirm()
		return true
	}
	if lx >= noX && lx < noX+noW {
		m.confirmYes = false
		m.cancelConfirm()
		return true
	}
	return true
}

func (m *Model) drawConfirm() {
	m.mountConfirm()
	if m.confirmPlane == nil {
		m.scr.SetString(1, m.height/2, clip(m.confirmMsg, m.width-2), m.styles.Accent)
		return
	}
	st := m.styles
	plane := m.confirmPlane
	w, h := plane.Size()
	plane.Fill(st.Palette)
	if h > 1 {
		plane.SetString(1, 1, clip(m.confirmMsg, w-2), st.Bright)
	}
	if h > confirmBtnY {
		yesStyle, noStyle := st.Palette, st.Palette
		if m.confirmYes {
			yesStyle = st.PaletteSelected
		} else {
			noStyle = st.PaletteSelected
		}
		plane.SetString(confirmYesX, confirmBtnY, confirmYesLabel, yesStyle)
		plane.SetString(m.confirmNoX(), confirmBtnY, confirmNoLabel, noStyle)
	}
	if h > 5 {
		plane.SetString(1, h-1, clip(confirmHint, w-2), st.Muted)
	}
	plane.Raise()
}
