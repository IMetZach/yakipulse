// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package cli parses argv, dispatches Phase 01 subcommands, and returns
// process exit codes.
package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/standards"
	"github.com/IMetZach/yakipulse/internal/version"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Main is the CLI entry point. args is os.Args[1:].
func Main(args []string) int {
	return MainIO(args, os.Stdout, os.Stderr)
}

// MainIO is Main with explicit stdio, used by tests.
func MainIO(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage())
		return ExitOK
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage())
		return ExitOK
	case "-V", "--version", "version":
		fmt.Fprintf(stdout, "yakipulse %s\n", version.String())
		return ExitOK
	case "standards":
		return cmdStandards(args[1:], stdout, stderr)
	case "replay":
		return cmdReplay(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "yakipulse: unknown command %q\n", args[0])
		fmt.Fprint(stderr, usage())
		return ExitUsage
	}
}

func cmdStandards(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" {
			fmt.Fprint(stdout, standardsUsage())
			return ExitOK
		}
		fmt.Fprintf(stderr, "yakipulse standards: unexpected argument %q\n", args[0])
		return ExitUsage
	}
	for i, std := range standards.Standards() {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		fmt.Fprintf(stdout, "%s\n", std)
		for _, sys := range standards.Systems() {
			folder, err := standards.Folder(std, sys.ID)
			if err != nil {
				fmt.Fprintf(stderr, "yakipulse: %v\n", err)
				return ExitError
			}
			if folder == "" {
				folder = "-"
			}
			fmt.Fprintf(stdout, "  %-18s %s\n", sys.ID, folder)
		}
	}
	return ExitOK
}

func cmdReplay(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, replayUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	switch args[0] {
	case "list":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "yakipulse replay list: unexpected argument %q\n", args[1])
			return ExitUsage
		}
		names, err := config.ListReplays()
		if err != nil {
			fmt.Fprintf(stderr, "yakipulse: %v\n", err)
			return ExitError
		}
		for _, name := range names {
			fmt.Fprintln(stdout, name)
		}
		return ExitOK
	default:
		fmt.Fprintf(stderr, "yakipulse replay: unknown subcommand %q\n", args[0])
		fmt.Fprint(stderr, replayUsage())
		return ExitUsage
	}
}

func usage() string {
	return `yakipulse — terminal ROM sorter and auditor

Usage:
  yakipulse                     show this help
  yakipulse version | --version print version
  yakipulse standards           list built-in folder-standard presets
  yakipulse replay list         list saved Replays
  yakipulse help | --help       show this help

Phase 01 ships the module foundation, folder standards, TOML config and
Replay schema, and this CLI skeleton. DAT ingestion, hashing, header
auditing, the sort engine, and the Daifuku TUI land in later phases.

Config:  ` + config.ConfigPath() + `
Replays: ` + config.ReplayDir() + `/<name>.toml
`
}

func standardsUsage() string {
	return `Usage:
  yakipulse standards    list batocera, es-de, and onion folder presets
`
}

func replayUsage() string {
	return `Usage:
  yakipulse replay list    list saved Replays under the config directory

Headless replay runs (yakipulse replay <name>) arrive in a later phase.
`
}
