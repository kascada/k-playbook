package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/modelconfig"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestModelsTool(t *testing.T) {
	root := newDocProject(t)
	for _, tt := range []struct {
		name, body         string
		reason             modelconfig.Reason
		warnings, problems int
	}{
		{"missing", "", modelconfig.FileMissing, 0, 0},
		{"warning", "unknown: true", modelconfig.AssistantMissing, 1, 0},
		{"error", "enabled: []", modelconfig.FileInvalid, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(modelconfig.EnvConfig, path)
			if tt.body != "" {
				if err := os.WriteFile(path, []byte(tt.body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			reply, _, err := modelsToolHandler(context.Background(), nil, modelsInput{ProjectDir: root})
			if err != nil || reply.IsError {
				t.Fatalf("reply: %+v; %v", reply, err)
			}
			var e modelsEnvelope
			if err := json.Unmarshal([]byte(reply.Content[0].(*mcp.TextContent).Text), &e); err != nil {
				t.Fatal(err)
			}
			r := e.Models
			if !e.OK || r == nil || r.File != path || r.Present != (tt.body != "") || len(r.Warnings) != tt.warnings || len(r.Problems) != tt.problems || r.Assistants["opencode"]["klein"].Reason != tt.reason {
				t.Fatalf("report: %+v", r)
			}
		})
	}
}
