// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package ui aliases LibNuri theme types and loads Tokyo Night palettes.
package ui

import "github.com/IMetZach/LibNuri/theme"

// Theme holds Daifuku colors for the TUI.
type Theme = theme.Theme

// Styles is the Daifuku presentation of a theme.
type Styles = theme.Styles

const (
	// Default is tokyo-night.
	Default = theme.Default
	// Storm is tokyo-night-storm.
	Storm = "tokyo-night-storm"
	// Light is tokyo-night-light.
	Light = "tokyo-night-light"
)

// Load reads a user theme, then the embed, then tokyo-night.
func Load(name string, dirs []string) (Theme, error) {
	return theme.Load(name, dirs)
}

// TokyoNight returns the built-in default theme.
func TokyoNight() Theme { return theme.TokyoNight() }

// Next cycles tokyo-night, storm, and light.
func Next(name string) string {
	switch name {
	case Storm:
		return Light
	case Light:
		return Default
	default:
		return Storm
	}
}
