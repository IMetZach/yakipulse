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

func dirtyNES() []byte {
	payload := append(bytes.Repeat([]byte{0x11}, 16384), bytes.Repeat([]byte{0x22}, 8192)...)
	clean := append([]byte{'N', 'E', 'S', 0x1a, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, payload...)
	copy(clean[7:], []byte("DiskDude!"))
	return clean
}
