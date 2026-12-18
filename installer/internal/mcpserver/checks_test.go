package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestChecksMCP(t *testing.T) {
	ctx := context.Background()
	root := newDocProject(t)
	t.Setenv("HOME", t.TempDir())
	path := ".k-playbook/checks/schnell/status.md"
	file := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("---\ntitle: Status\n---\nPrüfe lesend.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "server", Version: "v1"}, nil)
	addChecksTools(server)
	ct, st := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "v1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	call := func(tool string, args map[string]any) checksReply {
		t.Helper()
		args["projectDir"] = root
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "k_playbook_checks_" + tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		out := checksReply{}
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if reply := call("list", map[string]any{}); !reply.OK || len(reply.Catalog.Checks) != 1 {
		t.Fatalf("list: %+v", reply)
	}
	if reply := call("run", map[string]any{"grade": "schnell"}); reply.OK {
		t.Fatal("keine Freigabe")
	}
	if _, err := project.SetChecksTrust(root, true); err != nil {
		t.Fatal(err)
	}
	reply := call("run", map[string]any{"grade": "schnell"})
	if !reply.OK || reply.Batch.ExitCode() != 3 {
		t.Fatalf("run: %+v", reply)
	}
	id := reply.Batch.Attempts[0].Run.ID
	if reply := call("show", map[string]any{"selection": id}); !reply.OK || reply.Run.Completed != nil {
		t.Fatalf("show: %+v", reply)
	}
	if reply := call("report", map[string]any{"run": id, "check": path, "status": "ok", "text": "Gelesen."}); reply.OK || reply.Run != nil || reply.Error == nil {
		t.Fatalf("MCP-Meldung nicht abgewiesen: %+v", reply)
	}
	if reply := call("finish", map[string]any{"run": id}); !reply.OK || reply.Run.Status != project.CheckUnknown {
		t.Fatalf("finish: %+v", reply)
	}
	bad := "2026-01-02-000000-schnell"
	if err := os.Mkdir(filepath.Join(root, ".k-playbook", "work", "checks", bad), 0700); err != nil {
		t.Fatal(err)
	}
	if reply := call("show", map[string]any{}); !reply.OK || reply.Run == nil || reply.Run.ID != id || len(reply.Problems) != 1 || reply.Problems[0].ID != bad {
		t.Fatalf("show mit Laufartefakt: %+v", reply)
	}
	if reply := call("run", map[string]any{"grade": "schnell"}); !reply.OK || reply.Batch.ExitCode() != 3 || len(reply.Batch.Problems) != 1 || reply.Batch.Problems[0].ID != bad {
		t.Fatalf("run mit Laufartefakt: %+v", reply)
	}
}
