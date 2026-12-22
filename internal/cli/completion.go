// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"io"
)

func cmdCompletion(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, completionUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	if len(args) != 1 {
		fmt.Fprintf(stderr, "yakipulse completion: unexpected argument %q\n", args[1])
		return ExitUsage
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(stdout, bashCompletion)
	case "zsh":
		fmt.Fprint(stdout, zshCompletion)
	case "fish":
		fmt.Fprint(stdout, fishCompletion)
	default:
		fmt.Fprintf(stderr, "yakipulse completion: unknown shell %q\n", args[0])
		fmt.Fprint(stderr, completionUsage())
		return ExitUsage
	}
	return ExitOK
}

func completionUsage() string {
	return `Usage:
  yakipulse completion bash|zsh|fish    print a shell completion script
`
}

const bashCompletion = `# bash completion for yakipulse
_yakipulse() {
	local cur prev
	cur="${COMP_WORDS[COMP_CWORD]}"
	prev="${COMP_WORDS[COMP_CWORD-1]}"
	case "$prev" in
		--config|-c|--dir|--out|--standard)
			COMPREPLY=( $(compgen -f -- "$cur") )
			return
			;;
		completion)
			COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") )
			return
			;;
		dat)
			COMPREPLY=( $(compgen -W "list inspect" -- "$cur") )
			return
			;;
		hash|match)
			COMPREPLY=( $(compgen -W "inspect" -- "$cur") )
			return
			;;
		audit)
			COMPREPLY=( $(compgen -W "inspect plan repair" -- "$cur") )
			return
			;;
		replay)
			COMPREPLY=( $(compgen -W "list" -- "$cur") )
			return
			;;
	esac
	if [[ "$cur" == -* ]]; then
		COMPREPLY=( $(compgen -W "--help --version --headless --mouse --config --dry-run --dir --out --standard --copy --move --apply -h -V -c" -- "$cur") )
		return
	fi
	COMPREPLY=( $(compgen -W "tui version standards replay dat hash audit match sort completion help" -- "$cur") )
}
complete -F _yakipulse yakipulse
`

const zshCompletion = `#compdef yakipulse
_yakipulse() {
	local -a commands
	commands=(
		'tui:open the Daifuku terminal UI'
		'version:print version, commit, build date, and license'
		'standards:list folder-standard presets'
		'replay:run or list saved Replays'
		'dat:list or inspect DATs'
		'hash:hash dumps and disc images'
		'audit:audit or repair headers'
		'match:match dumps against DATs'
		'sort:copy or move matched dumps'
		'completion:print a shell completion script'
		'help:show help'
	)
	_arguments -C \
		'--help[show help]' \
		'--version[print version]' \
		'--headless[serve stdio MCP]' \
		'--mouse[enable mouse tracking]' \
		'--config[TOML config path]:file:_files' \
		'-c[TOML config path]:file:_files' \
		'1:command:->cmds' \
		'*::arg:->args'
	case $state in
		cmds) _describe 'command' commands ;;
		args)
			case $words[1] in
				completion) _values 'shell' bash zsh fish ;;
				dat) _values 'subcommand' list inspect ;;
				hash|match) _values 'subcommand' inspect ;;
				audit) _values 'subcommand' inspect plan repair ;;
				replay) _values 'subcommand' list ;;
			esac
			;;
	esac
}
_yakipulse "$@"
`

const fishCompletion = `# fish completion for yakipulse
complete -c yakipulse -f
complete -c yakipulse -n '__fish_use_subcommand' -a tui -d 'Open the Daifuku terminal UI'
complete -c yakipulse -n '__fish_use_subcommand' -a version -d 'Print version'
complete -c yakipulse -n '__fish_use_subcommand' -a standards -d 'List folder-standard presets'
complete -c yakipulse -n '__fish_use_subcommand' -a replay -d 'Run or list saved Replays'
complete -c yakipulse -n '__fish_use_subcommand' -a dat -d 'List or inspect DATs'
complete -c yakipulse -n '__fish_use_subcommand' -a hash -d 'Hash dumps and disc images'
complete -c yakipulse -n '__fish_use_subcommand' -a audit -d 'Audit or repair headers'
complete -c yakipulse -n '__fish_use_subcommand' -a match -d 'Match dumps against DATs'
complete -c yakipulse -n '__fish_use_subcommand' -a sort -d 'Copy or move matched dumps'
complete -c yakipulse -n '__fish_use_subcommand' -a completion -d 'Print a shell completion script'
complete -c yakipulse -n '__fish_use_subcommand' -a help -d 'Show help'
complete -c yakipulse -l help -d 'Show help'
complete -c yakipulse -l version -d 'Print version'
complete -c yakipulse -l headless -d 'Serve stdio MCP'
complete -c yakipulse -l mouse -d 'Enable mouse tracking'
complete -c yakipulse -l config -r -d 'TOML config path'
complete -c yakipulse -s c -r -d 'TOML config path'
complete -c yakipulse -n '__fish_seen_subcommand_from completion' -a 'bash zsh fish'
complete -c yakipulse -n '__fish_seen_subcommand_from dat' -a 'list inspect'
complete -c yakipulse -n '__fish_seen_subcommand_from hash match' -a inspect
complete -c yakipulse -n '__fish_seen_subcommand_from audit' -a 'inspect plan repair'
complete -c yakipulse -n '__fish_seen_subcommand_from replay' -a list
`
