// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package app

import (
	"github.com/IMetZach/LibNuri/palette"
	"github.com/IMetZach/LibNuri/switcher"
)

func paletteNew(m *Model) *palette.Palette {
	p := palette.New(m.scr, m.reg, m.theme)
	p.SetTitle("YakiPulse Palette")
	return p
}

func switcherNew(m *Model) *switcher.Switcher {
	s := switcher.New(m.scr, m.theme)
	s.SetTitle("YakiPulse Jump")
	return s
}
