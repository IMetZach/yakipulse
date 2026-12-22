// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package mcp is the stdio Model Context Protocol server.
// The SDK is github.com/modelcontextprotocol/go-sdk (Apache-2.0, residual MIT).
// The server stays off unless config mcp.enabled is true. Tools inspect,
// plan, and dry-run. They never strip, rewrite, or apply a header repair,
// and they never run a destructive sort.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/dat"
	"github.com/IMetZach/yakipulse/internal/disc"
	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/header"
	"github.com/IMetZach/yakipulse/internal/match"
	"github.com/IMetZach/yakipulse/internal/pipeline"
	"github.com/IMetZach/yakipulse/internal/repair"
	"github.com/IMetZach/yakipulse/internal/version"
)

// ErrDisabled means a headless launch was asked for while [mcp] enabled is false.
var ErrDisabled = errors.New("MCP is disabled")

// Check reports whether a headless launch may start.
func Check(enabled bool) error {
	if !enabled {
		return ErrDisabled
	}
	return nil
}

type bridge struct {
	cfg        config.File
	configPath string
}

// Serve speaks MCP on stdin and stdout until ctx ends. Logs stay with logger.
func Serve(ctx context.Context, cfg config.File, configPath, ver string, logger *slog.Logger) error {
	if ver == "" {
		ver = version.String()
	}
	b := &bridge{cfg: cfg, configPath: configPath}
	server := mcp.NewServer(&mcp.Implementation{Name: "yakipulse", Version: ver}, &mcp.ServerOptions{
		Logger:       logger,
		Instructions: "YakiPulse inspect, plan, dry-run, and Replay tools. Header repair is plan-only; originals are never rewritten. Sort and Replay run as dry-run.",
	})
	b.register(server)
	return server.Run(ctx, &mcp.StdioTransport{})
}

func (b *bridge) register(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "status", Description: "Version, theme, directories, and whether MCP is enabled."}, b.status)
	mcp.AddTool(server, &mcp.Tool{Name: "list_dats", Description: "List DAT files in dat_dir or the given directory."}, b.listDATs)
	mcp.AddTool(server, &mcp.Tool{Name: "inspect_dat", Description: "Summarize one DAT by name or path."}, b.inspectDAT)
	mcp.AddTool(server, &mcp.Tool{Name: "hash_inspect", Description: "Hash a file, archive, disc image, or directory. Compressed discs are decoded to raw tracks. Files are not modified."}, b.hashInspect)
	mcp.AddTool(server, &mcp.Tool{Name: "audit_inspect", Description: "Audit cartridge headers without rewriting them."}, b.auditInspect)
	mcp.AddTool(server, &mcp.Tool{Name: "match_inspect", Description: "Match dumps against DATs and apply 1G1R. Disc images (.bin/.cue, .iso, .chd, .rvz, .cso, .pbp) are decoded to raw tracks before hashing. Multi-disc games are grouped in disc order."}, b.matchInspect)
	mcp.AddTool(server, &mcp.Tool{Name: "plan_sort", Description: "Dry-run a sort, including multi-disc .m3u playlists. Nothing is written."}, b.planSort)
	mcp.AddTool(server, &mcp.Tool{Name: "repair_plan", Description: "Plan header repairs with before/after hashes. Nothing is written."}, b.repairPlan)
	mcp.AddTool(server, &mcp.Tool{Name: "replay_list", Description: "List saved Replay names."}, b.replayList)
	mcp.AddTool(server, &mcp.Tool{Name: "replay_dry_run", Description: "Dry-run a saved Replay. Nothing is written."}, b.replayDryRun)
}

type statusOut struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Theme     string `json:"theme"`
	Source    string `json:"source"`
	DATDir    string `json:"dat_dir"`
	OutputDir string `json:"output_dir"`
	MCP       bool   `json:"mcp_enabled"`
}

func (b *bridge) status(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, statusOut, error) {
	src, _ := b.cfg.ResolvedSource()
	datDir, _ := b.cfg.ResolvedDATDir()
	outDir, _ := b.cfg.ResolvedOutputDir()
	out := statusOut{
		Name:      "YakiPulse",
		Version:   version.String(),
		Theme:     b.cfg.Theme,
		Source:    src,
		DATDir:    datDir,
		OutputDir: outDir,
		MCP:       b.cfg.MCPEnabled(),
	}
	return textResult(out), out, nil
}

type dirIn struct {
	Dir string `json:"dir,omitempty" jsonschema:"DAT directory; empty uses config dat_dir"`
}

type datSummary struct {
	Name   string `json:"name"`
	Format string `json:"format"`
	Path   string `json:"path"`
	Games  int    `json:"games"`
	ROMs   int    `json:"roms"`
}

type listDATsOut struct {
	Dir   string       `json:"dir"`
	Files []datSummary `json:"files"`
}

func (b *bridge) listDATs(_ context.Context, _ *mcp.CallToolRequest, in dirIn) (*mcp.CallToolResult, listDATsOut, error) {
	dir, err := b.resolveDATDir(in.Dir)
	if err != nil {
		return toolErr[listDATsOut](err)
	}
	result, err := dat.LoadDir(dir)
	if err != nil {
		return toolErr[listDATsOut](err)
	}
	out := listDATsOut{Dir: result.Dir}
	for _, df := range result.Datafiles {
		name := df.Header.Name
		if name == "" {
			name = df.Header.SystemHint
		}
		out.Files = append(out.Files, datSummary{
			Name: name, Format: string(df.Header.Format), Path: df.DisplayPath(),
			Games: df.GameCount(), ROMs: df.ROMCount(),
		})
	}
	if out.Files == nil {
		out.Files = []datSummary{}
	}
	return textResult(out), out, nil
}

type inspectDATIn struct {
	Dir   string `json:"dir,omitempty"`
	Query string `json:"query" jsonschema:"DAT name or path"`
}

func (b *bridge) inspectDAT(_ context.Context, _ *mcp.CallToolRequest, in inspectDATIn) (*mcp.CallToolResult, datSummary, error) {
	if strings.TrimSpace(in.Query) == "" {
		return toolErr[datSummary](fmt.Errorf("query is required"))
	}
	dir, err := b.resolveDATDir(in.Dir)
	if err != nil {
		return toolErr[datSummary](err)
	}
	result, err := dat.LoadDir(dir)
	if err != nil {
		return toolErr[datSummary](err)
	}
	df := dat.FindDatafile(result.Datafiles, in.Query)
	if df == nil {
		return toolErr[datSummary](fmt.Errorf("no DAT matching %q in %s", in.Query, dir))
	}
	name := df.Header.Name
	if name == "" {
		name = df.Header.SystemHint
	}
	out := datSummary{Name: name, Format: string(df.Header.Format), Path: df.DisplayPath(), Games: df.GameCount(), ROMs: df.ROMCount()}
	return textResult(out), out, nil
}

type pathIn struct {
	Path string `json:"path" jsonschema:"file, archive, or directory"`
}

type hashItemOut struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	CRC32   string `json:"crc32"`
	SHA1    string `json:"sha1"`
	Header  string `json:"header,omitempty"`
	Payload string `json:"payload_sha1,omitempty"`
}

type hashOut struct {
	Root  string        `json:"root"`
	Items []hashItemOut `json:"items"`
}

func (b *bridge) hashInspect(_ context.Context, _ *mcp.CallToolRequest, in pathIn) (*mcp.CallToolResult, hashOut, error) {
	if strings.TrimSpace(in.Path) == "" {
		return toolErr[hashOut](fmt.Errorf("path is required"))
	}
	result, err := hash.HashPath(in.Path)
	if err != nil {
		return toolErr[hashOut](err)
	}
	out := hashOut{Root: result.Root}
	for _, item := range result.Items {
		row := hashItemOut{Path: item.DisplayPath(), Size: item.Digest.Size, CRC32: item.Digest.CRC32, SHA1: item.Digest.SHA1}
		if item.Header.Skip > 0 {
			row.Header = item.Header.Format
			row.Payload = item.Payload.SHA1
		}
		out.Items = append(out.Items, row)
	}
	if out.Items == nil {
		out.Items = []hashItemOut{}
	}
	return textResult(out), out, nil
}

type auditItemOut struct {
	Path   string   `json:"path"`
	Status string   `json:"status"`
	Format string   `json:"format"`
	Issues []string `json:"issues,omitempty"`
}

type auditOut struct {
	Root    string         `json:"root"`
	Reports []auditItemOut `json:"reports"`
}

func (b *bridge) auditInspect(_ context.Context, _ *mcp.CallToolRequest, in pathIn) (*mcp.CallToolResult, auditOut, error) {
	if strings.TrimSpace(in.Path) == "" {
		return toolErr[auditOut](fmt.Errorf("path is required"))
	}
	result, err := header.AuditPath(in.Path)
	if err != nil {
		return toolErr[auditOut](err)
	}
	out := auditOut{Root: result.Root}
	for _, rep := range result.Reports {
		row := auditItemOut{Path: rep.DisplayPath(), Status: string(rep.Status), Format: rep.Format}
		for _, issue := range rep.Issues {
			row.Issues = append(row.Issues, issue.String())
		}
		out.Reports = append(out.Reports, row)
	}
	if out.Reports == nil {
		out.Reports = []auditItemOut{}
	}
	return textResult(out), out, nil
}

type matchIn struct {
	Path string `json:"path"`
	Dir  string `json:"dir,omitempty"`
}

type matchItemOut struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Game   string `json:"game,omitempty"`
}

type matchOut struct {
	Matched   int            `json:"matched"`
	Unmatched int            `json:"unmatched"`
	Results   []matchItemOut `json:"results"`
	MultiDisc []multiDiscOut `json:"multi_disc"`
}

type multiDiscOut struct {
	Title string   `json:"title"`
	Discs []string `json:"discs"`
}

func (b *bridge) matchInspect(_ context.Context, _ *mcp.CallToolRequest, in matchIn) (*mcp.CallToolResult, matchOut, error) {
	if strings.TrimSpace(in.Path) == "" {
		return toolErr[matchOut](fmt.Errorf("path is required"))
	}
	dir, err := b.resolveDATDir(in.Dir)
	if err != nil {
		return toolErr[matchOut](err)
	}
	opts := match.DefaultOptions()
	opts.OneG1R = b.cfg.UseOneG1R()
	opts.AuditHeaders = b.cfg.AuditHeaders()
	if mode, err := match.ParseSetMode(b.cfg.SetMode); err == nil {
		opts.SetMode = mode
	}
	if len(b.cfg.RegionPriority) > 0 {
		opts.Regions = b.cfg.RegionPriority
	}
	result, err := match.MatchDir(dir, in.Path, opts)
	if err != nil {
		return toolErr[matchOut](err)
	}
	out := matchOut{Matched: result.Matched, Unmatched: result.Unmatched}
	for _, res := range result.Results {
		row := matchItemOut{Path: res.DisplayPath(), Status: string(res.Status)}
		if res.Selected != nil && res.Selected.Game != nil {
			row.Game = res.Selected.Game.Name
		}
		out.Results = append(out.Results, row)
	}
	if out.Results == nil {
		out.Results = []matchItemOut{}
	}
	out.MultiDisc = groupMatchDiscs(result)
	if out.MultiDisc == nil {
		out.MultiDisc = []multiDiscOut{}
	}
	return textResult(out), out, nil
}

type planSortIn struct {
	Source    string `json:"source,omitempty"`
	DATDir    string `json:"dat_dir,omitempty"`
	OutputDir string `json:"output_dir,omitempty"`
}

type planSortOut struct {
	DryRun    bool     `json:"dry_run"`
	Matched   int      `json:"matched"`
	Steps     []string `json:"steps"`
	Playlists int      `json:"playlists"`
	M3Us      []m3uOut `json:"m3u"`
}

type m3uOut struct {
	Path    string   `json:"path"`
	Title   string   `json:"title"`
	Entries []string `json:"entries"`
}

func (b *bridge) planSort(_ context.Context, _ *mcp.CallToolRequest, in planSortIn) (*mcp.CallToolResult, planSortOut, error) {
	src := strings.TrimSpace(in.Source)
	if src == "" {
		src, _ = b.cfg.ResolvedSource()
	}
	datDir, err := b.resolveDATDir(in.DATDir)
	if err != nil {
		return toolErr[planSortOut](err)
	}
	outDir := strings.TrimSpace(in.OutputDir)
	if outDir == "" {
		outDir, _ = b.cfg.ResolvedOutputDir()
	}
	if src == "" || outDir == "" {
		return toolErr[planSortOut](fmt.Errorf("source and output_dir are required"))
	}
	result, err := pipeline.Run(pipeline.Options{
		Config: b.cfg, Source: src, DATDir: datDir, OutputDir: outDir, Action: b.cfg.Action, DryRun: true,
	})
	if err != nil {
		return toolErr[planSortOut](err)
	}
	out := planSortResult(result)
	return textResult(out), out, nil
}

func planSortResult(result *pipeline.Result) planSortOut {
	out := planSortOut{DryRun: true}
	if result == nil {
		out.Steps = []string{}
		out.M3Us = []m3uOut{}
		return out
	}
	out.Playlists = len(result.Playlists)
	if result.Plan != nil {
		out.Matched = result.Plan.Matched
		for _, step := range result.Plan.Steps {
			out.Steps = append(out.Steps, step.Kind+" "+step.DisplaySource()+" -> "+step.Dest)
		}
	}
	for _, list := range result.M3Us {
		out.M3Us = append(out.M3Us, m3uOut{Path: list.Path, Title: list.Title, Entries: append([]string{}, list.Entries...)})
	}
	if out.Steps == nil {
		out.Steps = []string{}
	}
	if out.M3Us == nil {
		out.M3Us = []m3uOut{}
	}
	return out
}

type repairPlanItem struct {
	Path       string   `json:"path"`
	Repairable bool     `json:"repairable"`
	SkipReason string   `json:"skip_reason,omitempty"`
	Actions    []string `json:"actions,omitempty"`
	BeforeCRC  string   `json:"before_crc32"`
	AfterCRC   string   `json:"after_crc32"`
	BeforeHead string   `json:"before_header"`
	AfterHead  string   `json:"after_header"`
}

type repairPlanOut struct {
	Plans []repairPlanItem `json:"plans"`
}

func (b *bridge) repairPlan(_ context.Context, _ *mcp.CallToolRequest, in pathIn) (*mcp.CallToolResult, repairPlanOut, error) {
	if strings.TrimSpace(in.Path) == "" {
		return toolErr[repairPlanOut](fmt.Errorf("path is required"))
	}
	plans, err := repair.PlanPath(in.Path)
	if err != nil {
		return toolErr[repairPlanOut](err)
	}
	out := repairPlanOut{}
	for _, plan := range plans {
		row := repairPlanItem{
			Path: plan.Path, Repairable: plan.Repairable, SkipReason: plan.SkipReason,
			BeforeCRC: plan.BeforeHash.CRC32, AfterCRC: plan.AfterHash.CRC32,
			BeforeHead: plan.BeforeHead, AfterHead: plan.AfterHead,
		}
		if plan.Member != "" {
			row.Path = plan.Path + "!" + plan.Member
		}
		for _, action := range plan.Actions {
			row.Actions = append(row.Actions, action.Kind)
		}
		out.Plans = append(out.Plans, row)
	}
	if out.Plans == nil {
		out.Plans = []repairPlanItem{}
	}
	return textResult(out), out, nil
}

type replayListOut struct {
	Names []string `json:"names"`
}

func (b *bridge) replayList(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, replayListOut, error) {
	names, err := config.ListReplays()
	if err != nil {
		return toolErr[replayListOut](err)
	}
	out := replayListOut{Names: names}
	return textResult(out), out, nil
}

type replayIn struct {
	Name string `json:"name"`
}

func (b *bridge) replayDryRun(_ context.Context, _ *mcp.CallToolRequest, in replayIn) (*mcp.CallToolResult, planSortOut, error) {
	if strings.TrimSpace(in.Name) == "" {
		return toolErr[planSortOut](fmt.Errorf("name is required"))
	}
	replay, err := config.LoadReplay(in.Name)
	if err != nil {
		return toolErr[planSortOut](err)
	}
	src, err := replay.File.ResolvedSource()
	if err != nil {
		return toolErr[planSortOut](err)
	}
	datDir, err := replay.File.ResolvedDATDir()
	if err != nil {
		return toolErr[planSortOut](err)
	}
	outDir, err := replay.File.ResolvedOutputDir()
	if err != nil {
		return toolErr[planSortOut](err)
	}
	result, err := pipeline.Run(pipeline.Options{
		Config: replay.File, Source: src, DATDir: datDir, OutputDir: outDir, Action: replay.File.Action, DryRun: true,
	})
	if err != nil {
		return toolErr[planSortOut](err)
	}
	out := planSortResult(result)
	return textResult(out), out, nil
}

func (b *bridge) resolveDATDir(override string) (string, error) {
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
	dir, err := b.cfg.ResolvedDATDir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", fmt.Errorf("dat directory is not configured")
	}
	return dir, nil
}

func groupMatchDiscs(result *match.Outcome) []multiDiscOut {
	if result == nil {
		return []multiDiscOut{}
	}
	type discHit struct {
		number int
		path   string
	}
	groups := map[string][]discHit{}
	titles := map[string]string{}
	order := []string{}
	seen := map[string]bool{}
	for _, res := range result.Results {
		if res.Status != match.StatusMatched {
			continue
		}
		name := res.Path
		if res.Selected != nil && res.Selected.Game != nil && res.Selected.Game.Name != "" {
			name = res.Selected.Game.Name
		}
		marker, ok := disc.ParseMarker(name)
		if !ok {
			marker, ok = disc.ParseMarker(res.Path)
		}
		if !ok {
			continue
		}
		key := disc.GroupKey(marker.Title)
		if _, exists := groups[key]; !exists {
			order = append(order, key)
			titles[key] = marker.Title
		}
		id := key + "\x00" + res.Path
		if seen[id] {
			continue
		}
		seen[id] = true
		groups[key] = append(groups[key], discHit{number: marker.Number, path: res.Path})
	}
	var out []multiDiscOut
	for _, key := range order {
		hits := groups[key]
		if len(hits) < 2 {
			continue
		}
		// insertion order is fine; sort by disc number
		for i := 0; i < len(hits); i++ {
			for j := i + 1; j < len(hits); j++ {
				if hits[j].number < hits[i].number || (hits[j].number == hits[i].number && hits[j].path < hits[i].path) {
					hits[i], hits[j] = hits[j], hits[i]
				}
			}
		}
		row := multiDiscOut{Title: titles[key]}
		seenDisc := map[int]bool{}
		for _, hit := range hits {
			if seenDisc[hit.number] {
				continue
			}
			seenDisc[hit.number] = true
			row.Discs = append(row.Discs, hit.path)
		}
		if len(row.Discs) >= 2 {
			out = append(out, row)
		}
	}
	if out == nil {
		return []multiDiscOut{}
	}
	return out
}

func textResult(out any) *mcp.CallToolResult {
	raw, err := json.Marshal(out)
	if err != nil {
		raw = []byte("{}")
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}
}

func toolErr[Out any](err error) (*mcp.CallToolResult, Out, error) {
	var zero Out
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}, zero, nil
}
