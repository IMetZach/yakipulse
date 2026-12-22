// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package command aliases the LibNuri palette registry. YakiPulse registers
// its own commands; the palette widget stays in LibNuri.
package command

import "github.com/IMetZach/LibNuri/command"

// Command is a registrable palette action.
type Command = command.Command

// Registry holds palette commands.
type Registry = command.Registry

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return command.NewRegistry()
}
