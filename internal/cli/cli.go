// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package cli parses argv, dispatches subcommands, and returns process
// exit codes.
package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/app"
	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/header"
	"github.com/IMetZach/yakipulse/internal/match"
	"github.com/IMetZach/yakipulse/internal/mcp"
	"github.com/IMetZach/yakipulse/internal/notice"
	"github.com/IMetZach/yakipulse/internal/pipeline"
	"github.com/IMetZach/yakipulse/internal/playlist"
	"github.com/IMetZach/yakipulse/internal/repair"
	romsort "github.com/IMetZach/yakipulse/internal/sort"
	"github.com/IMetZach/yakipulse/internal/standards"
	"github.com/IMetZach/yakipulse/internal/storage"
	"github.com/IMetZach/yakipulse/internal/version"
)

// configPath is the TOML file selected by --config / -c. Empty uses the default.
var configPath string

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
	opts, rest, err := takeGlobalFlags(args)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitUsage
	}
	configPath = opts.configPath

	if opts.headless {
		return cmdHeadless(opts, stdout, stderr)
	}

	if len(rest) == 0 {
		if stdoutIsTerminal(stdout) {
			return cmdTUI(opts, stderr)
		}
		fmt.Fprint(stdout, usage())
		return ExitOK
	}

	switch rest[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage())
		return ExitOK
	case "-V", "--version", "version":
		fmt.Fprint(stdout, version.Report())
		return ExitOK
	case "completion":
		return cmdCompletion(rest[1:], stdout, stderr)
	case "tui":
		return cmdTUI(opts, stderr)
	case "standards":
		return cmdStandards(rest[1:], stdout, stderr)
	case "replay":
		return cmdReplay(rest[1:], stdout, stderr)
	case "dat":
		return cmdDAT(rest[1:], stdout, stderr)
	case "hash":
		return cmdHash(rest[1:], stdout, stderr)
	case "audit":
		return cmdAudit(rest[1:], stdout, stderr)
	case "match":
		return cmdMatch(rest[1:], stdout, stderr)
	case "sort":
		return cmdSort(rest[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "yakipulse: unknown command %q\n", rest[0])
		fmt.Fprint(stderr, usage())
		return ExitUsage
	}
}

type globalFlags struct {
	headless   bool
	configPath string
	mouse      bool
}

func takeGlobalFlags(args []string) (globalFlags, []string, error) {
	var flags globalFlags
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--headless":
			flags.headless = true
		case arg == "--mouse":
			flags.mouse = true
		case arg == "--config" || arg == "-c":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("%s requires a path", arg)
			}
			flags.configPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--config="):
			flags.configPath = strings.TrimPrefix(arg, "--config=")
			if flags.configPath == "" {
				return flags, nil, fmt.Errorf("--config requires a path")
			}
		default:
			rest = append(rest, arg)
			rest = append(rest, args[i+1:]...)
			return flags, rest, nil
		}
	}
	return flags, rest, nil
}

func loadConfig() (config.File, error) {
	return config.LoadOrDefault(configPath)
}

func stdoutIsTerminal(stdout io.Writer) bool {
	f, ok := stdout.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func cmdTUI(opts globalFlags, stderr io.Writer) int {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	stateDir, err := cfg.StateDir()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if err := config.EnsureStateDir(stateDir); err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	unlock, err := storage.Lock(stateDir)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	defer unlock()
	path := configPath
	if path == "" {
		path = config.ConfigPath()
	}
	if err := app.Run(app.Options{Config: cfg, ConfigPath: path, Mouse: opts.mouse || cfg.MouseEnabled()}); err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	return ExitOK
}

func cmdHeadless(opts globalFlags, stdout, stderr io.Writer) int {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if err := mcp.Check(cfg.MCPEnabled()); err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	stateDir, err := cfg.StateDir()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if err := config.EnsureStateDir(stateDir); err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	unlock, err := storage.Lock(stateDir)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	defer unlock()
	logger, closeLog, err := openLogger(stateDir)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if closeLog != nil {
		defer closeLog()
	}
	path := configPath
	if path == "" {
		path = config.ConfigPath()
	}
	if err := mcp.Serve(context.Background(), cfg, path, version.String(), logger); err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	return ExitOK
}

func openLogger(stateDir string) (*slog.Logger, func(), error) {
	path := filepath.Join(stateDir, "yakipulse.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil
	}
	logger := slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelInfo}))
	return logger, func() { _ = f.Close() }, nil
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
	if args[0] == "list" {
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
	}

	opts, rest, err := takeReplayFlags(args)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse replay: %v\n", err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprint(stderr, "yakipulse replay: need a Replay name\n")
		fmt.Fprint(stderr, replayUsage())
		return ExitUsage
	}
	return runReplay(rest[0], opts.dryRun, stdout, stderr)
}

type replayFlags struct {
	dryRun bool
}

func takeReplayFlags(args []string) (replayFlags, []string, error) {
	var flags replayFlags
	var rest []string
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			flags.dryRun = true
		default:
			if strings.HasPrefix(arg, "-") {
				return flags, nil, fmt.Errorf("unknown flag %q", arg)
			}
			rest = append(rest, arg)
		}
	}
	return flags, rest, nil
}

func runReplay(name string, dryRun bool, stdout, stderr io.Writer) int {
	replay, err := config.LoadReplay(name)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail("Replay " + name + " failed: " + err.Error())
		return ExitError
	}
	cfg := replay.File
	source, err := cfg.ResolvedSource()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail("Replay " + name + " failed: " + err.Error())
		return ExitError
	}
	if source == "" {
		err := fmt.Errorf("replay %s: source is not configured", name)
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail(err.Error())
		return ExitError
	}
	datDir, err := cfg.ResolvedDATDir()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail("Replay " + name + " failed: " + err.Error())
		return ExitError
	}
	if datDir == "" {
		err := fmt.Errorf("replay %s: dat directory is not configured; set dat_dir", name)
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail(err.Error())
		return ExitError
	}
	outDir, err := cfg.ResolvedOutputDir()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail("Replay " + name + " failed: " + err.Error())
		return ExitError
	}
	if outDir == "" {
		err := fmt.Errorf("replay %s: output directory is not configured; set output_dir", name)
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail(err.Error())
		return ExitError
	}
	return runPipeline("Replay "+name, pipeline.Options{
		Config:    cfg,
		Source:    source,
		DATDir:    datDir,
		OutputDir: outDir,
		Action:    cfg.Action,
		DryRun:    dryRun,
	}, stdout, stderr)
}

func cmdDAT(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, datUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	dirFlag, rest, err := takeDirFlag(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse dat %s: %v\n", args[0], err)
		return ExitUsage
	}
	switch args[0] {
	case "list":
		if len(rest) > 0 {
			fmt.Fprintf(stderr, "yakipulse dat list: unexpected argument %q\n", rest[0])
			return ExitUsage
		}
		return cmdDATList(dirFlag, stdout, stderr)
	case "inspect":
		if len(rest) != 1 {
			fmt.Fprint(stderr, "yakipulse dat inspect: need a DAT name or path\n")
			fmt.Fprint(stderr, datUsage())
			return ExitUsage
		}
		return cmdDATInspect(dirFlag, rest[0], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "yakipulse dat: unknown subcommand %q\n", args[0])
		fmt.Fprint(stderr, datUsage())
		return ExitUsage
	}
}

func cmdDATList(dirFlag string, stdout, stderr io.Writer) int {
	result, code := loadDATDir(dirFlag, stderr)
	if code != ExitOK {
		return code
	}
	if len(result.Datafiles) == 0 && len(result.Errors) == 0 {
		fmt.Fprintf(stdout, "no DAT files in %s\n", result.Dir)
	}
	for _, df := range result.Datafiles {
		name := df.Header.Name
		if name == "" {
			name = df.Header.SystemHint
		}
		fmt.Fprintf(stdout, "%-10s %6d games %6d roms  %s\n", df.Header.Format, df.GameCount(), df.ROMCount(), name)
		fmt.Fprintf(stdout, "           %s\n", df.DisplayPath())
	}
	return reportDATErrors(result, stderr)
}

func cmdDATInspect(dirFlag, query string, stdout, stderr io.Writer) int {
	if st, err := os.Stat(query); err == nil && !st.IsDir() {
		files, err := dat.Load(query)
		if err != nil {
			fmt.Fprintf(stderr, "yakipulse: %v\n", err)
			return ExitError
		}
		for i, df := range files {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			printDATInspect(stdout, df)
		}
		return ExitOK
	}

	result, code := loadDATDir(dirFlag, stderr)
	if code != ExitOK {
		return code
	}
	df := dat.FindDatafile(result.Datafiles, query)
	if df == nil {
		fmt.Fprintf(stderr, "yakipulse: no DAT matching %q in %s\n", query, result.Dir)
		reportDATErrors(result, stderr)
		return ExitError
	}
	printDATInspect(stdout, df)
	return reportDATErrors(result, stderr)
}

func printDATInspect(stdout io.Writer, df *dat.Datafile) {
	fmt.Fprintf(stdout, "Name:        %s\n", emptyDash(df.Header.Name))
	fmt.Fprintf(stdout, "Description: %s\n", emptyDash(df.Header.Description))
	fmt.Fprintf(stdout, "Version:     %s\n", emptyDash(df.Header.Version))
	fmt.Fprintf(stdout, "Author:      %s\n", emptyDash(df.Header.Author))
	fmt.Fprintf(stdout, "Homepage:    %s\n", emptyDash(df.Header.Homepage))
	fmt.Fprintf(stdout, "System:      %s\n", emptyDash(df.Header.SystemHint))
	fmt.Fprintf(stdout, "Format:      %s\n", df.Header.Format)
	fmt.Fprintf(stdout, "Path:        %s\n", df.DisplayPath())
	fmt.Fprintf(stdout, "Games:       %d\n", df.GameCount())
	fmt.Fprintf(stdout, "ROMs:        %d\n", df.ROMCount())

	clones, bios, devices, nodump, baddump := 0, 0, 0, 0, 0
	for _, game := range df.Games {
		if game.CloneOf != "" {
			clones++
		}
		if game.IsBIOS {
			bios++
		}
		if game.IsDevice {
			devices++
		}
		for _, rom := range game.ROMs {
			switch rom.Status {
			case dat.StatusNodump:
				nodump++
			case dat.StatusBaddump:
				baddump++
			}
		}
	}
	fmt.Fprintf(stdout, "Clones:      %d\n", clones)
	fmt.Fprintf(stdout, "BIOS:        %d\n", bios)
	fmt.Fprintf(stdout, "Devices:     %d\n", devices)
	fmt.Fprintf(stdout, "Nodump:      %d\n", nodump)
	fmt.Fprintf(stdout, "Baddump:     %d\n", baddump)
}

func loadDATDir(dirFlag string, stderr io.Writer) (*dat.DirResult, int) {
	dir, err := resolveDATDir(dirFlag)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return nil, ExitError
	}
	result, err := dat.LoadDir(dir)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return nil, ExitError
	}
	return result, ExitOK
}

func reportDATErrors(result *dat.DirResult, stderr io.Writer) int {
	if result == nil || len(result.Errors) == 0 {
		return ExitOK
	}
	for _, err := range result.Errors {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
	}
	return ExitError
}

func resolveDATDir(override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		f := config.Default()
		f.DATDir = override
		dir, err := f.ResolvedDATDir()
		if err != nil {
			return "", err
		}
		if dir == "" {
			return "", fmt.Errorf("dat directory is empty")
		}
		return dir, nil
	}
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	dir, err := cfg.ResolvedDATDir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", fmt.Errorf("dat directory is not configured; set dat_dir or pass --dir")
	}
	return dir, nil
}

func takeDirFlag(args []string) (string, []string, error) {
	var dir string
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dir":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("--dir requires a path")
			}
			dir = args[i+1]
			i++
		case strings.HasPrefix(arg, "--dir="):
			dir = strings.TrimPrefix(arg, "--dir=")
			if dir == "" {
				return "", nil, fmt.Errorf("--dir requires a path")
			}
		default:
			rest = append(rest, arg)
		}
	}
	return dir, rest, nil
}

func cmdHash(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, hashUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	if args[0] != "inspect" {
		fmt.Fprintf(stderr, "yakipulse hash: unknown subcommand %q\n", args[0])
		fmt.Fprint(stderr, hashUsage())
		return ExitUsage
	}
	if len(args) != 2 {
		fmt.Fprint(stderr, "yakipulse hash inspect: need a file, archive, or directory path\n")
		fmt.Fprint(stderr, hashUsage())
		return ExitUsage
	}
	result, err := hash.HashPath(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if len(result.Items) == 0 && len(result.Errors) == 0 {
		fmt.Fprintf(stdout, "no hashable files in %s\n", result.Root)
	}
	for i, item := range result.Items {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		printHashItem(stdout, item)
	}
	if len(result.Errors) == 0 {
		return ExitOK
	}
	for _, err := range result.Errors {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
	}
	return ExitError
}

func printHashItem(stdout io.Writer, item hash.Item) {
	fmt.Fprintf(stdout, "Path:    %s\n", item.DisplayPath())
	fmt.Fprintf(stdout, "Size:    %d\n", item.Digest.Size)
	fmt.Fprintf(stdout, "CRC32:   %s\n", item.Digest.CRC32)
	fmt.Fprintf(stdout, "MD5:     %s\n", item.Digest.MD5)
	fmt.Fprintf(stdout, "SHA1:    %s\n", item.Digest.SHA1)
	if item.Header.Skip > 0 {
		fmt.Fprintf(stdout, "Header:  %s (%d bytes skipped for payload hash)\n", item.Header.Format, item.Header.Skip)
		fmt.Fprintf(stdout, "Payload: size=%d crc32=%s md5=%s sha1=%s\n", item.Payload.Size, item.Payload.CRC32, item.Payload.MD5, item.Payload.SHA1)
	}
}

func cmdAudit(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, auditUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	switch args[0] {
	case "inspect":
		if len(args) != 2 {
			fmt.Fprint(stderr, "yakipulse audit inspect: need a file, archive, or directory path\n")
			fmt.Fprint(stderr, auditUsage())
			return ExitUsage
		}
		return cmdAuditInspect(args[1], stdout, stderr)
	case "plan":
		if len(args) != 2 {
			fmt.Fprint(stderr, "yakipulse audit plan: need a file, archive, or directory path\n")
			fmt.Fprint(stderr, auditUsage())
			return ExitUsage
		}
		return cmdAuditPlan(args[1], stdout, stderr)
	case "repair":
		return cmdAuditRepair(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "yakipulse audit: unknown subcommand %q\n", args[0])
		fmt.Fprint(stderr, auditUsage())
		return ExitUsage
	}
}

func cmdAuditInspect(path string, stdout, stderr io.Writer) int {
	result, err := header.AuditPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if len(result.Reports) == 0 && len(result.Errors) == 0 {
		fmt.Fprintf(stdout, "no auditable dumps in %s\n", result.Root)
	}
	for i, rep := range result.Reports {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		printAuditReport(stdout, rep)
	}
	clean, headerless, flagged := result.Counts()
	if len(result.Reports) > 0 {
		fmt.Fprintf(stdout, "\n%d dumps  %d clean  %d headerless  %d flagged\n", len(result.Reports), clean, headerless, flagged)
	}
	code := ExitOK
	if flagged > 0 {
		code = ExitError
	}
	if len(result.Errors) == 0 {
		return code
	}
	for _, err := range result.Errors {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
	}
	return ExitError
}

func cmdAuditPlan(path string, stdout, stderr io.Writer) int {
	plans, err := repair.PlanPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if len(plans) == 0 {
		fmt.Fprintf(stdout, "no repairable dumps in %s\n", path)
		return ExitOK
	}
	for i, plan := range plans {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		printRepairPlan(stdout, plan)
	}
	return ExitOK
}

func cmdAuditRepair(args []string, stdout, stderr io.Writer) int {
	apply := false
	var rest []string
	for _, arg := range args {
		switch arg {
		case "--apply":
			apply = true
		case "-h", "--help":
			fmt.Fprint(stdout, auditUsage())
			return ExitOK
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "yakipulse audit repair: unknown flag %q\n", arg)
				return ExitUsage
			}
			rest = append(rest, arg)
		}
	}
	if len(rest) != 1 {
		fmt.Fprint(stderr, "yakipulse audit repair: need a file, archive, or directory path\n")
		fmt.Fprint(stderr, auditUsage())
		return ExitUsage
	}
	plans, err := repair.PlanPath(rest[0])
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	for i, plan := range plans {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		printRepairPlan(stdout, plan)
	}
	if !apply {
		fmt.Fprintln(stdout, "\nplan only: pass --apply to write backups and new repaired files; originals stay unchanged")
		return ExitOK
	}
	opts := repair.DefaultOptions()
	opts.Confirm = true
	results, err := repair.ApplyAll(plans, opts)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	wrote := 0
	for _, res := range results {
		if res.Wrote {
			wrote++
			fmt.Fprintf(stdout, "wrote %s (backup %s); original %s unchanged\n", res.Plan.Dest, emptyDash(res.Plan.Backup), res.Plan.Path)
		}
	}
	fmt.Fprintf(stdout, "\n%d repaired files written\n", wrote)
	return ExitOK
}

func printRepairPlan(stdout io.Writer, plan repair.Plan) {
	path := plan.Path
	if plan.Member != "" {
		path = plan.Path + "!" + plan.Member
	}
	fmt.Fprintf(stdout, "Path:    %s\n", path)
	fmt.Fprintf(stdout, "Before:  %s  crc32=%s sha1=%s\n", emptyDash(plan.BeforeHead), plan.BeforeHash.CRC32, plan.BeforeHash.SHA1)
	fmt.Fprintf(stdout, "After:   %s  crc32=%s sha1=%s\n", emptyDash(plan.AfterHead), plan.AfterHash.CRC32, plan.AfterHash.SHA1)
	if plan.Repairable {
		for _, action := range plan.Actions {
			fmt.Fprintf(stdout, "Action:  %s (%s)\n", action.Kind, action.Summary)
		}
		if plan.Dest != "" {
			fmt.Fprintf(stdout, "Dest:    %s\n", plan.Dest)
		}
		if plan.Backup != "" {
			fmt.Fprintf(stdout, "Backup:  %s\n", plan.Backup)
		}
		return
	}
	fmt.Fprintf(stdout, "Skip:    %s\n", emptyDash(plan.SkipReason))
}

func printAuditReport(stdout io.Writer, rep header.Report) {
	fmt.Fprintf(stdout, "Path:    %s\n", rep.DisplayPath())
	fmt.Fprintf(stdout, "System:  %s\n", emptyDash(rep.System))
	fmt.Fprintf(stdout, "Format:  %s\n", emptyDash(rep.Format))
	fmt.Fprintf(stdout, "Status:  %s\n", rep.Status)
	if rep.Header.Skip > 0 {
		fmt.Fprintf(stdout, "Header:  %s (%d bytes)\n", rep.Header.Format, rep.Header.Skip)
	} else {
		fmt.Fprintf(stdout, "Header:  none\n")
	}
	if rep.Mapping != "" {
		fmt.Fprintf(stdout, "Mapping: %s\n", rep.Mapping)
	}
	if rep.Order != "" {
		fmt.Fprintf(stdout, "Order:   %s\n", rep.Order)
	}
	for _, issue := range rep.Issues {
		fmt.Fprintf(stdout, "Issue:   %s\n", issue.String())
	}
}

func cmdMatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, matchUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	if args[0] != "inspect" {
		fmt.Fprintf(stderr, "yakipulse match: unknown subcommand %q\n", args[0])
		fmt.Fprint(stderr, matchUsage())
		return ExitUsage
	}
	opts, rest, err := takeMatchFlags(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse match inspect: %v\n", err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprint(stderr, "yakipulse match inspect: need a file, archive, or directory path\n")
		fmt.Fprint(stderr, matchUsage())
		return ExitUsage
	}
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	matchOpts := match.DefaultOptions()
	matchOpts.OneG1R = cfg.UseOneG1R()
	matchOpts.AuditHeaders = cfg.AuditHeaders()
	if mode, err := match.ParseSetMode(cfg.SetMode); err == nil {
		matchOpts.SetMode = mode
	}
	if len(cfg.RegionPriority) > 0 {
		matchOpts.Regions = cfg.RegionPriority
	}
	if opts.dir == "" {
		dir, err := cfg.ResolvedDATDir()
		if err != nil {
			fmt.Fprintf(stderr, "yakipulse: %v\n", err)
			return ExitError
		}
		opts.dir = dir
	} else {
		f := config.Default()
		f.DATDir = opts.dir
		dir, err := f.ResolvedDATDir()
		if err != nil {
			fmt.Fprintf(stderr, "yakipulse: %v\n", err)
			return ExitError
		}
		opts.dir = dir
	}
	if opts.dir == "" {
		fmt.Fprintf(stderr, "yakipulse: dat directory is not configured; set dat_dir or pass --dir\n")
		return ExitError
	}
	if opts.mode != "" {
		mode, err := match.ParseSetMode(opts.mode)
		if err != nil {
			fmt.Fprintf(stderr, "yakipulse match inspect: %v\n", err)
			return ExitUsage
		}
		matchOpts.SetMode = mode
	}
	if len(opts.regions) > 0 {
		matchOpts.Regions = opts.regions
	}
	if opts.oneG1R != nil {
		matchOpts.OneG1R = *opts.oneG1R
	}

	out, err := match.MatchDir(opts.dir, rest[0], matchOpts)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if len(out.Results) == 0 && len(out.Errors) == 0 {
		fmt.Fprintf(stdout, "no hashable files in %s\n", out.Root)
	}
	for i, res := range out.Results {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		printMatchResult(stdout, res)
	}
	if len(out.Sets) > 0 {
		fmt.Fprintln(stdout)
		for _, set := range out.Sets {
			printGameSet(stdout, set)
		}
	}
	fmt.Fprintf(stdout, "\n%d dumps  %d matched  %d filtered  %d unmatched\n", len(out.Results), out.Matched, out.Filtered, out.Unmatched)
	if len(out.Errors) == 0 {
		return ExitOK
	}
	for _, err := range out.Errors {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
	}
	return ExitError
}

type matchFlags struct {
	dir     string
	mode    string
	regions []string
	oneG1R  *bool
}

func takeMatchFlags(args []string) (matchFlags, []string, error) {
	var flags matchFlags
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dir":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("--dir requires a path")
			}
			flags.dir = args[i+1]
			i++
		case strings.HasPrefix(arg, "--dir="):
			flags.dir = strings.TrimPrefix(arg, "--dir=")
			if flags.dir == "" {
				return flags, nil, fmt.Errorf("--dir requires a path")
			}
		case arg == "--mode":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("--mode requires a set mode")
			}
			flags.mode = args[i+1]
			i++
		case strings.HasPrefix(arg, "--mode="):
			flags.mode = strings.TrimPrefix(arg, "--mode=")
		case arg == "--regions":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("--regions requires a comma-separated list")
			}
			flags.regions = match.ParseRegions(args[i+1])
			i++
		case strings.HasPrefix(arg, "--regions="):
			flags.regions = match.ParseRegions(strings.TrimPrefix(arg, "--regions="))
		case arg == "--1g1r":
			on := true
			flags.oneG1R = &on
		case arg == "--no-1g1r":
			off := false
			flags.oneG1R = &off
		default:
			rest = append(rest, arg)
		}
	}
	return flags, rest, nil
}

func printMatchResult(stdout io.Writer, res match.Result) {
	fmt.Fprintf(stdout, "Path:    %s\n", res.DisplayPath())
	fmt.Fprintf(stdout, "Status:  %s\n", res.Status)
	fmt.Fprintf(stdout, "Size:    %d\n", res.Digest.Size)
	fmt.Fprintf(stdout, "CRC32:   %s\n", res.Digest.CRC32)
	fmt.Fprintf(stdout, "SHA1:    %s\n", res.Digest.SHA1)
	if res.Header.Skip > 0 {
		fmt.Fprintf(stdout, "Header:  %s (%d bytes; payload hash used for matching, file unchanged)\n", res.Header.Format, res.Header.Skip)
		fmt.Fprintf(stdout, "Payload: size=%d crc32=%s sha1=%s\n", res.Payload.Size, res.Payload.CRC32, res.Payload.SHA1)
	} else {
		fmt.Fprintf(stdout, "Header:  none\n")
	}
	if res.Audit != nil {
		fmt.Fprintf(stdout, "Audit:   %s\n", res.Audit.Status)
		for _, issue := range res.Audit.Issues {
			fmt.Fprintf(stdout, "Issue:   %s\n", issue.String())
		}
	}
	if res.Selected != nil && res.Selected.Game != nil && res.Selected.ROM != nil {
		datName := ""
		if res.Selected.Datafile != nil {
			datName = res.Selected.Datafile.Header.Name
			if datName == "" {
				datName = res.Selected.Datafile.Header.SystemHint
			}
		}
		fmt.Fprintf(stdout, "Match:   %s / %s / %s (%s %s)\n", emptyDash(datName), res.Selected.Game.Name, res.Selected.ROM.Name, res.Selected.HashKind, res.Selected.Algorithm)
	}
	if res.FilterReason != "" {
		fmt.Fprintf(stdout, "Filter:  %s\n", res.FilterReason)
	}
}

func printGameSet(stdout io.Writer, set match.GameSet) {
	name := "-"
	if set.Game != nil {
		name = set.Game.Name
	}
	state := "incomplete"
	if set.Complete {
		state = "complete"
	}
	fmt.Fprintf(stdout, "Set:     %s  mode=%s  %s  required=%d missing=%d\n", name, set.Mode, state, len(set.Required), len(set.Missing))
	for _, miss := range set.Missing {
		fmt.Fprintf(stdout, "Missing: %s %s (%s in %s)\n", miss.Role, miss.Name, miss.Game, miss.Placement)
	}
}

func cmdSort(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, sortUsage())
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	opts, rest, err := takeSortFlags(args)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse sort: %v\n", err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprint(stderr, "yakipulse sort: need a file, archive, or directory path\n")
		fmt.Fprint(stderr, sortUsage())
		return ExitUsage
	}
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	if opts.standard != "" {
		cfg.FolderStandard = opts.standard
	}
	if opts.out != "" {
		cfg.OutputDir = opts.out
	}
	if opts.dir != "" {
		cfg.DATDir = opts.dir
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	datDir, err := cfg.ResolvedDATDir()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	outDir, err := cfg.ResolvedOutputDir()
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		return ExitError
	}
	return runPipeline("Sort", pipeline.Options{
		Config:    cfg,
		Source:    rest[0],
		DATDir:    datDir,
		OutputDir: outDir,
		Action:    opts.action,
		DryRun:    opts.dryRun,
	}, stdout, stderr)
}

func runPipeline(label string, opts pipeline.Options, stdout, stderr io.Writer) int {
	result, err := pipeline.Run(opts)
	if err != nil {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
		notice.Fail(label + " failed: " + err.Error())
		return ExitError
	}
	plan := result.Plan
	if plan.DryRun {
		fmt.Fprintln(stdout, "dry-run: no files written")
	}
	for _, step := range plan.Steps {
		printSortStep(stdout, step)
	}
	for _, list := range result.M3Us {
		action := "m3u"
		if plan.DryRun {
			action = "m3u-plan"
		}
		fmt.Fprintf(stdout, "%s %s  (%d discs)\n", action, list.Path, len(list.Entries))
	}
	for _, list := range result.Playlists {
		action := "playlist"
		if plan.DryRun {
			action = "playlist-plan"
		}
		fmt.Fprintf(stdout, "%s %s  (%d items)\n", action, list.Path, len(list.File.Items))
	}
	fmt.Fprintf(stdout, "\n%d dumps  %d matched  %d filtered  %d unmatched  %d duplicates  %d steps  %d playlists  %d m3u\n",
		len(plan.Match.Results), plan.Matched, plan.Filtered, plan.Unmatched, plan.Duplicates, len(plan.Steps), len(result.Playlists), len(result.M3Us))
	if len(plan.Errors) == 0 {
		notice.Complete(pipelineSummary(label, plan, result.Playlists))
		return ExitOK
	}
	for _, err := range plan.Errors {
		fmt.Fprintf(stderr, "yakipulse: %v\n", err)
	}
	notice.Fail(label + " finished with errors")
	return ExitError
}

func pipelineSummary(label string, plan *romsort.Plan, lists []playlist.Result) string {
	mode := "finished"
	if plan.DryRun {
		mode = "dry-run finished"
	}
	return fmt.Sprintf("%s %s: %d matched, %d playlists", label, mode, plan.Matched, len(lists))
}

type sortFlags struct {
	dir      string
	out      string
	standard string
	action   string
	dryRun   bool
}

func takeSortFlags(args []string) (sortFlags, []string, error) {
	var flags sortFlags
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dir":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("--dir requires a path")
			}
			flags.dir = args[i+1]
			i++
		case strings.HasPrefix(arg, "--dir="):
			flags.dir = strings.TrimPrefix(arg, "--dir=")
			if flags.dir == "" {
				return flags, nil, fmt.Errorf("--dir requires a path")
			}
		case arg == "--out":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("--out requires a path")
			}
			flags.out = args[i+1]
			i++
		case strings.HasPrefix(arg, "--out="):
			flags.out = strings.TrimPrefix(arg, "--out=")
			if flags.out == "" {
				return flags, nil, fmt.Errorf("--out requires a path")
			}
		case arg == "--standard":
			if i+1 >= len(args) {
				return flags, nil, fmt.Errorf("--standard requires batocera, es-de, or onion")
			}
			flags.standard = args[i+1]
			i++
		case strings.HasPrefix(arg, "--standard="):
			flags.standard = strings.TrimPrefix(arg, "--standard=")
		case arg == "--copy":
			flags.action = "copy"
		case arg == "--move":
			flags.action = "move"
		case arg == "--dry-run":
			flags.dryRun = true
		default:
			rest = append(rest, arg)
		}
	}
	return flags, rest, nil
}

func printSortStep(stdout io.Writer, step romsort.Step) {
	dest := step.Dest
	if dest == "" {
		dest = "-"
	}
	fmt.Fprintf(stdout, "%-8s %s -> %s", step.Kind, step.DisplaySource(), dest)
	if step.Reason != "" {
		fmt.Fprintf(stdout, "  (%s)", step.Reason)
	}
	fmt.Fprintln(stdout)
	if step.Header.Skip > 0 {
		fmt.Fprintf(stdout, "         header %s (%d bytes; dump unchanged)\n", step.Header.Format, step.Header.Skip)
	}
	if step.Audit != nil {
		fmt.Fprintf(stdout, "         audit %s\n", step.Audit.Status)
		for _, issue := range step.Audit.Issues {
			fmt.Fprintf(stdout, "         issue %s\n", issue.String())
		}
	}
}

func emptyDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func usage() string {
	return `yakipulse — terminal ROM sorter and auditor

Usage:
  yakipulse                     open the TUI on a terminal, otherwise show this help
  yakipulse tui                 open the Daifuku terminal UI
  yakipulse --headless          serve stdio MCP when mcp.enabled is true
  yakipulse version | --version print version, commit, build date, and license
  yakipulse completion bash|zsh|fish  print a shell completion script
  yakipulse standards           list built-in folder-standard presets
  yakipulse replay list         list saved Replays
  yakipulse replay [--dry-run] <name>  run a saved Replay headlessly
  yakipulse dat list            list DATs in the configured directory
  yakipulse dat inspect <name>  summarize one ingested DAT
  yakipulse hash inspect <path> hash a file, archive, disc image, or directory
  yakipulse audit inspect <path> audit cartridge headers without rewriting them
  yakipulse audit plan <path>   plan header repairs without writing
  yakipulse audit repair [--apply] <path>  write backups and new files after --apply
  yakipulse match inspect <path> match dumps and disc images against DATs and apply 1G1R
  yakipulse sort [--dry-run] <path> copy or move matched dumps into the output directory
  yakipulse help | --help       show this help

Phase 10 groups multi-disc games into .m3u playlists. Discs tagged
(Disc 1), (Disc 2), and similar markers are ordered across .iso, .chd,
.rvz, .cso, .pbp, and .bin/.cue sets. Batocera and ES-DE default to a
<Game>.m3u/ folder; m3u_subfolder = false writes a flat .m3u beside the
discs. RetroArch .lpl entries point at the .m3u. Phase 09 Redump matching
stays in place. Header repair stays explicit. Stdio MCP stays off unless
mcp.enabled is true and the process is started with --headless.
--config / -c selects config.toml. --mouse opts into Daifuku mouse tracking.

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
  yakipulse replay list              list saved Replays under the config directory
  yakipulse replay [--dry-run] NAME  run a saved Replay without the TUI
`
}

func datUsage() string {
	return `Usage:
  yakipulse dat list [--dir DIR]           list DATs in DIR or config dat_dir
  yakipulse dat inspect [--dir DIR] NAME   summarize one DAT by name or path
`
}

func hashUsage() string {
	return `Usage:
  yakipulse hash inspect <path>   hash a file, zip/7z archive, disc image, or directory
`
}

func auditUsage() string {
	return `Usage:
  yakipulse audit inspect <path>          audit headers in a file, zip/7z archive, or directory
  yakipulse audit plan <path>             plan header repairs without writing
  yakipulse audit repair [--apply] <path> write backups and new files only with --apply
`
}

func matchUsage() string {
	return `Usage:
  yakipulse match inspect [--dir DIR] [--mode MODE] [--regions LIST] [--1g1r|--no-1g1r] <path>
      match a file, zip/7z archive, disc image, or directory against ingested DATs
`
}

func sortUsage() string {
	return `Usage:
  yakipulse sort [--dry-run] [--dir DIR] [--out DIR] [--standard NAME] [--copy|--move] <path>
      copy or move matched dumps into the output directory
`
}
