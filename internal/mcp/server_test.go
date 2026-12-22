// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMetZach/yakipulse/internal/config"
	"github.com/IMetZach/yakipulse/internal/hash"
)

func TestCheckDisabled(t *testing.T) {
	if err := Check(false); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if err := Check(true); err != nil {
		t.Fatal(err)
	}
}

func TestStatusAndRepairPlanHandlers(t *testing.T) {
	root := t.TempDir()
	rom := filepath.Join(root, "dirty.nes")
	original := dirtyNES()
	if err := os.WriteFile(rom, original, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	on := true
	cfg.MCP.Enabled = &on
	cfg.Source = root

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()
	t.Cleanup(func() {
		clientRead.Close()
		serverWrite.Close()
		serverRead.Close()
		clientWrite.Close()
	})

	b := &bridge{cfg: cfg}
	server := mcp.NewServer(&mcp.Implementation{Name: "yakipulse", Version: "test"}, nil)
	b.register(server)
	go func() {
		_ = server.Run(ctx, &mcp.IOTransport{Reader: serverRead, Writer: serverWrite})
	}()

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, &mcp.IOTransport{
		Reader: clientRead,
		Writer: clientWrite,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "status"})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || len(res.Content) == 0 {
		t.Fatalf("status: %+v", res)
	}

	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "repair_plan",
		Arguments: map[string]any{"path": rom},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("repair_plan: %+v", res)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content %T", res.Content[0])
	}
	var out repairPlanOut
	if err := json.Unmarshal([]byte(text.Text), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Plans) != 1 || !out.Plans[0].Repairable {
		t.Fatalf("plan = %+v", out)
	}
	got, err := os.ReadFile(rom)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("MCP repair_plan modified the original dump")
	}

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "repair_apply" || tool.Name == "sort" {
			t.Fatalf("unsafe tool exposed: %s", tool.Name)
		}
	}
}

func TestMatchInspectAndPlanSortMultiDisc(t *testing.T) {
	root := t.TempDir()
	roms := filepath.Join(root, "roms")
	dats := filepath.Join(root, "dats")
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(roms, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dats, 0o755); err != nil {
		t.Fatal(err)
	}
	one := []byte("MCP-DISC-ONE")
	two := []byte("MCP-DISC-TWO")
	if err := os.WriteFile(filepath.Join(roms, "MCP (USA) (Disc 1).iso"), one, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roms, "MCP (USA) (Disc 2).iso"), two, 0o644); err != nil {
		t.Fatal(err)
	}
	item1 := hash.HashBytes(one, "MCP (USA) (Disc 1).iso")
	item2 := hash.HashBytes(two, "MCP (USA) (Disc 2).iso")
	datXML := `<?xml version="1.0"?>
<datafile>
	<header><name>Sony - PlayStation</name></header>
	<game name="MCP (USA) (Disc 1)"><description>MCP (USA) (Disc 1)</description>
		<rom name="MCP (USA) (Disc 1).iso" size="` + itoaMCP(item1.Digest.Size) + `" crc="` + item1.Digest.CRC32 + `" sha1="` + item1.Digest.SHA1 + `"/>
	</game>
	<game name="MCP (USA) (Disc 2)"><description>MCP (USA) (Disc 2)</description>
		<rom name="MCP (USA) (Disc 2).iso" size="` + itoaMCP(item2.Digest.Size) + `" crc="` + item2.Digest.CRC32 + `" sha1="` + item2.Digest.SHA1 + `"/>
	</game>
</datafile>`
	if err := os.WriteFile(filepath.Join(dats, "psx.dat"), []byte(datXML), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	on := true
	off := false
	cfg.MCP.Enabled = &on
	cfg.OneGameOneROM = &off
	cfg.Source = roms
	cfg.DATDir = dats
	cfg.OutputDir = out
	cfg.FolderStandard = "batocera"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()
	t.Cleanup(func() {
		clientRead.Close()
		serverWrite.Close()
		serverRead.Close()
		clientWrite.Close()
	})
	b := &bridge{cfg: cfg}
	server := mcp.NewServer(&mcp.Implementation{Name: "yakipulse", Version: "test"}, nil)
	b.register(server)
	go func() {
		_ = server.Run(ctx, &mcp.IOTransport{Reader: serverRead, Writer: serverWrite})
	}()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, &mcp.IOTransport{
		Reader: clientRead,
		Writer: clientWrite,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "match_inspect",
		Arguments: map[string]any{"path": roms, "dir": dats},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("match_inspect: %+v", res)
	}
	text := res.Content[0].(*mcp.TextContent)
	var matched matchOut
	if err := json.Unmarshal([]byte(text.Text), &matched); err != nil {
		t.Fatal(err)
	}
	if len(matched.MultiDisc) != 1 || len(matched.MultiDisc[0].Discs) != 2 {
		t.Fatalf("multi_disc = %+v", matched.MultiDisc)
	}

	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "plan_sort",
		Arguments: map[string]any{"source": roms, "dat_dir": dats, "output_dir": out},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("plan_sort: %+v", res)
	}
	text = res.Content[0].(*mcp.TextContent)
	var plan planSortOut
	if err := json.Unmarshal([]byte(text.Text), &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.DryRun || len(plan.M3Us) != 1 || len(plan.M3Us[0].Entries) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("MCP plan_sort wrote output")
	}
}

func itoaMCP(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func dirtyNES() []byte {
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(clean[7:], []byte("DiskDude!"))
	return clean
}
