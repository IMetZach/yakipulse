// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package repair plans and applies user-initiated cartridge header fixes.
// Audit and sort never call Apply. A repair writes a backup of the original
// and a new repaired file. The original path is never opened for writing
// and is never rewritten or stripped in place.
package repair

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/hash"
	"github.com/IMetZach/yakipulse/internal/header"
)

const (
	// ActionNESCleanPadding zeros dirty iNES bytes 7-15.
	ActionNESCleanPadding = "nes_clean_padding"
	// ActionFDSCleanPadding zeros dirty fwNES bytes 5-15.
	ActionFDSCleanPadding = "fds_clean_padding"
	// ActionSNESStripCopier copies a headerless SNES payload.
	ActionSNESStripCopier = "snes_strip_copier"
	// ActionPCEStripCopier copies a headerless PC Engine payload.
	ActionPCEStripCopier = "pce_strip_copier"
	// ActionN64ToZ64 converts v64 or n64 dumps to canonical z64 order.
	ActionN64ToZ64 = "n64_to_z64"
)

// Options control Apply. Confirm must be true; Apply never runs implicitly.
type Options struct {
	Confirm bool
	Backup  bool
}

// DefaultOptions writes a backup and a new file. Confirm stays false so
// callers must set it explicitly.
func DefaultOptions() Options {
	return Options{Backup: true}
}

// Action is one planned header change for a single dump.
type Action struct {
	Kind    string
	Summary string
}

// Plan is the before/after description of one dump. Plan never writes.
type Plan struct {
	Path       string
	Member     string
	System     string
	Format     string
	Repairable bool
	SkipReason string
	Actions    []Action
	Before     header.Report
	After      header.Report
	BeforeHash hash.Digest
	AfterHash  hash.Digest
	BeforeHead string
	AfterHead  string
	Dest       string
	Backup     string
	repaired   []byte
}

// Result is the outcome of one confirmed Apply.
type Result struct {
	Plan     Plan
	Wrote    bool
	Verified bool
}

// PlanBytes inspects data and returns a repair plan. The input is not modified.
func PlanBytes(data []byte, name string) Plan {
	before := header.AuditBytes(data, name)
	item := hash.HashBytes(data, name)
	plan := Plan{
		Path:       name,
		System:     before.System,
		Format:     before.Format,
		Before:     before,
		BeforeHash: item.Digest,
		BeforeHead: hexPreview(data, headerPreviewLen(before)),
	}
	repaired, actions, reason := propose(data, name, before)
	if reason != "" {
		plan.SkipReason = reason
		plan.After = before
		plan.AfterHash = item.Digest
		plan.AfterHead = plan.BeforeHead
		return plan
	}
	if len(actions) == 0 {
		plan.SkipReason = "no header repair needed"
		plan.After = before
		plan.AfterHash = item.Digest
		plan.AfterHead = plan.BeforeHead
		return plan
	}
	afterName := repairedName(name)
	after := header.AuditBytes(repaired, afterName)
	afterItem := hash.HashBytes(repaired, afterName)
	plan.Repairable = true
	plan.Actions = actions
	plan.After = after
	plan.AfterHash = afterItem.Digest
	plan.AfterHead = hexPreview(repaired, headerPreviewLen(after))
	plan.repaired = repaired
	return plan
}

// PlanFile reads path and plans a repair. Archive members are listed but
// not repaired in place.
func PlanFile(path string) (Plan, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Plan{}, err
	}
	if !info.Mode().IsRegular() {
		return Plan{}, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, err
	}
	plan := PlanBytes(data, path)
	plan.Path = path
	if plan.Repairable {
		plan.Dest = uniquePath(repairedPath(path))
		plan.Backup = uniquePath(path + ".bak")
	}
	return plan, nil
}

// PlanPath plans every recognized dump under a file, archive, or directory.
// Archive members are not repairable from this path.
func PlanPath(path string) ([]Plan, error) {
	result, err := header.AuditPath(path)
	if err != nil {
		return nil, err
	}
	var plans []Plan
	seen := map[string]bool{}
	for _, rep := range result.Reports {
		if rep.Member != "" {
			plans = append(plans, Plan{
				Path:       rep.Path,
				Member:     rep.Member,
				System:     rep.System,
				Format:     rep.Format,
				Before:     rep,
				SkipReason: "archive members are not repaired in place; extract first",
			})
			continue
		}
		if seen[rep.Path] {
			continue
		}
		seen[rep.Path] = true
		plan, err := PlanFile(rep.Path)
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

// Apply writes a backup and a new repaired file. The original path is left
// unchanged. Confirm must be true.
func Apply(plan Plan, opts Options) (Result, error) {
	out := Result{Plan: plan}
	if !opts.Confirm {
		return out, fmt.Errorf("header repair requires an explicit confirm; YakiPulse never silently strips or rewrites headers")
	}
	if plan.Member != "" {
		return out, fmt.Errorf("%s!%s: archive members are not repaired in place", plan.Path, plan.Member)
	}
	if !plan.Repairable {
		reason := plan.SkipReason
		if reason == "" {
			reason = "no header repair needed"
		}
		return out, fmt.Errorf("%s: %s", plan.Path, reason)
	}
	original, err := os.ReadFile(plan.Path)
	if err != nil {
		return out, err
	}
	fresh := PlanBytes(original, plan.Path)
	if !fresh.Repairable {
		return out, fmt.Errorf("%s: dump changed and is no longer repairable", plan.Path)
	}
	if opts.Backup {
		backup := plan.Backup
		if backup == "" {
			backup = uniquePath(plan.Path + ".bak")
		}
		if err := writeNewFile(backup, original); err != nil {
			return out, fmt.Errorf("backup %s: %w", backup, err)
		}
		plan.Backup = backup
	}
	dest := plan.Dest
	if dest == "" {
		dest = uniquePath(repairedPath(plan.Path))
	}
	if sameFile(dest, plan.Path) {
		return out, fmt.Errorf("refusing to write repaired bytes over the original %s", plan.Path)
	}
	if err := writeNewFile(dest, fresh.repaired); err != nil {
		return out, err
	}
	after, err := os.ReadFile(plan.Path)
	if err != nil {
		return out, err
	}
	if string(after) != string(original) {
		return out, fmt.Errorf("%s: original dump changed during repair", plan.Path)
	}
	written, err := os.ReadFile(dest)
	if err != nil {
		return out, err
	}
	got := hash.HashBytes(written, dest)
	if got.Digest.SHA1 != fresh.AfterHash.SHA1 || got.Digest.Size != fresh.AfterHash.Size {
		return out, fmt.Errorf("%s: repaired file hash did not match the plan", dest)
	}
	plan.Dest = dest
	plan.AfterHash = got.Digest
	out.Plan = plan
	out.Wrote = true
	out.Verified = true
	return out, nil
}

// ApplyAll applies every repairable plan. Originals are never clobbered.
func ApplyAll(plans []Plan, opts Options) ([]Result, error) {
	var results []Result
	for _, plan := range plans {
		if !plan.Repairable {
			results = append(results, Result{Plan: plan})
			continue
		}
		res, err := Apply(plan, opts)
		results = append(results, res)
		if err != nil {
			return results, err
		}
	}
	return results, nil
}

func propose(data []byte, name string, before header.Report) ([]byte, []Action, string) {
	if len(data) == 0 {
		return nil, nil, "empty dump"
	}
	switch before.System {
	case "nes":
		return proposeNES(data, before)
	case "fds":
		return proposeFDS(data, before)
	case "snes":
		return proposeCopier(data, before, ActionSNESStripCopier, "strip SNES copier header")
	case "pcengine", "supergrafx":
		return proposeCopier(data, before, ActionPCEStripCopier, "strip PC Engine copier header")
	case "n64":
		return proposeN64(data, before)
	default:
		if before.Status == header.StatusFlagged {
			return nil, nil, "no safe automatic repair for this dump"
		}
		return nil, nil, ""
	}
}

func proposeNES(data []byte, before header.Report) ([]byte, []Action, string) {
	if before.Format != "iNES" || len(data) < 16 {
		return nil, nil, skipOrClean(before)
	}
	if !hasIssue(before, header.IssueDirtyBytes) {
		return nil, nil, skipOrClean(before)
	}
	out := append([]byte(nil), data...)
	for i := 7; i < 16; i++ {
		out[i] = 0
	}
	return out, []Action{{Kind: ActionNESCleanPadding, Summary: "zero iNES padding bytes 7-15"}}, ""
}

func proposeFDS(data []byte, before header.Report) ([]byte, []Action, string) {
	if before.Format != "fwNES" || len(data) < 16 {
		return nil, nil, skipOrClean(before)
	}
	if !hasIssue(before, header.IssueDirtyBytes) {
		return nil, nil, skipOrClean(before)
	}
	// Only clean padding when the payload still looks like an FDS disk.
	if len(data) > 16 && data[16] != 0x01 {
		return nil, nil, "fwNES payload is not a disk info block"
	}
	out := append([]byte(nil), data...)
	for i := 5; i < 16; i++ {
		out[i] = 0
	}
	return out, []Action{{Kind: ActionFDSCleanPadding, Summary: "zero fwNES padding bytes 5-15"}}, ""
}

func proposeCopier(data []byte, before header.Report, kind, summary string) ([]byte, []Action, string) {
	if before.Header.Skip != 512 || len(data) <= 512 {
		return nil, nil, skipOrClean(before)
	}
	out := append([]byte(nil), data[512:]...)
	return out, []Action{{Kind: kind, Summary: summary + "; original dump is kept"}}, ""
}

func proposeN64(data []byte, before header.Report) ([]byte, []Action, string) {
	order := before.Order
	if order != "v64" && order != "n64" {
		return nil, nil, skipOrClean(before)
	}
	if len(data)%2 != 0 && order == "v64" {
		return nil, nil, "v64 dump size is not a multiple of 2"
	}
	if len(data)%4 != 0 && order == "n64" {
		return nil, nil, "n64 dump size is not a multiple of 4"
	}
	out := toZ64(data, order)
	return out, []Action{{Kind: ActionN64ToZ64, Summary: "convert " + order + " byte order to z64"}}, ""
}

func toZ64(data []byte, order string) []byte {
	out := append([]byte(nil), data...)
	switch order {
	case "v64":
		for i := 0; i+1 < len(out); i += 2 {
			out[i], out[i+1] = out[i+1], out[i]
		}
	case "n64":
		for i := 0; i+3 < len(out); i += 4 {
			out[i], out[i+3] = out[i+3], out[i]
			out[i+1], out[i+2] = out[i+2], out[i+1]
		}
	}
	return out
}

func skipOrClean(before header.Report) string {
	if before.Status == header.StatusFlagged {
		return "no safe automatic repair for the flagged issues"
	}
	return ""
}

func hasIssue(rep header.Report, code string) bool {
	for _, issue := range rep.Issues {
		if issue.Code == code {
			return true
		}
	}
	return false
}

func headerPreviewLen(rep header.Report) int {
	if rep.Header.Skip > 0 {
		if rep.Header.Skip > 32 {
			return 32
		}
		return rep.Header.Skip
	}
	if rep.System == "n64" {
		return 4
	}
	if len(rep.Path) > 0 && rep.Format == "iNES" {
		return 16
	}
	return 16
}

func hexPreview(data []byte, n int) string {
	if n > len(data) {
		n = len(data)
	}
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%02x", data[i])
	}
	return b.String()
}

func repairedPath(path string) string {
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	if ext == "" {
		return path + ".repaired"
	}
	return stem + ".repaired" + ext
}

func repairedName(name string) string {
	return repairedPath(name)
}

func uniquePath(path string) string {
	if _, err := os.Stat(path); err != nil {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 1; i < 1000; i++ {
		candidate := fmt.Sprintf("%s.%d%s", stem, i, ext)
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
	}
	return path + ".new"
}

func writeNewFile(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(path)
		return writeErr
	}
	return closeErr
}

func sameFile(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	return aa == bb
}
