package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/health"
	"github.com/kascada/k-playbook/installer/internal/modelconfig"
	"github.com/kascada/k-playbook/installer/internal/project"
)

func TestModelsShow(t *testing.T) {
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
			var out bytes.Buffer
			if err := runModels(&out, []string{"show", "--json"}); err != nil {
				t.Fatal(err)
			}
			var r modelconfig.Report
			if err := json.Unmarshal(out.Bytes(), &r); err != nil {
				t.Fatal(err)
			}
			if r.File != path || r.Present != (tt.body != "") || len(r.Warnings) != tt.warnings || len(r.Problems) != tt.problems || r.Assistants["opencode"]["klein"] != (modelconfig.Assignment{Agent: "k-klein", Reason: tt.reason}) {
				t.Fatalf("report: %+v", r)
			}
			out.Reset()
			if err := runModels(&out, []string{"show"}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "opencode k-klein: erbt ("+string(tt.reason)+")") {
				t.Fatal(out.String())
			}
		})
	}
}

func TestModelOverridesAcrossWorkingDirectories(t *testing.T) {
	cliDir, mcpDir, xdg := t.TempDir(), t.TempDir(), t.TempDir()
	const relative = "relative-fixture.yaml"
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", xdg)
	mustWriteMCPFile(t, project.ConfigPath(cliDir), "schema_version: 3\nproject:\n  repo_root: .\n  vcs: none\n")
	absolute := filepath.Join(t.TempDir(), "models.yaml")
	for path, model := range map[string]string{
		filepath.Join(cliDir, relative):                 "cli-relative",
		filepath.Join(mcpDir, relative):                 "mcp-relative",
		filepath.Join(xdg, "k-playbook", "models.yaml"): "xdg-fallback",
		absolute: "absolute-model",
	} {
		mustWriteMCPFile(t, path, "assistants: {opencode: {tiers: {klein: "+model+"}}}\n")
	}

	for _, override := range []string{relative, absolute} {
		t.Run(filepath.Base(override), func(t *testing.T) {
			t.Setenv(modelconfig.EnvConfig, override)
			cliJSON, code := modelsTestCLI(t, cliDir, "models", "show", "--json")
			if code != 0 {
				t.Fatalf("models Exit-Code: %d", code)
			}
			var cli modelconfig.Report
			if err := json.Unmarshal(cliJSON, &cli); err != nil {
				t.Fatal(err)
			}
			args := map[string]any{"projectDir": cliDir}
			responses := decodeResponses(t, speak(t, mcpDir, 3, initialize(1), initialized,
				callTool(2, "k_playbook_models", args), callTool(3, "k_playbook_health", args)), 1, 2, 3)
			var mcp struct {
				OK     bool
				Models modelconfig.Report
			}
			if err := json.Unmarshal([]byte(toolText(t, responses[1])), &mcp); err != nil {
				t.Fatal(err)
			}
			if !mcp.OK || result(t, responses[1])["isError"] == true || !reflect.DeepEqual(cli, mcp.Models) {
				t.Fatalf("CLI- und MCP-Bericht weichen ab: %+v / %+v", cli, mcp)
			}
			healthJSON, healthCode := modelsTestCLI(t, cliDir, "health", "--json")
			var cliHealth health.Report
			var mcpHealth struct{ Health *health.Report }
			if err := json.Unmarshal(healthJSON, &cliHealth); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(toolText(t, responses[2])), &mcpHealth); err != nil {
				t.Fatal(err)
			}
			if mcpHealth.Health == nil {
				t.Fatal("MCP-Health-Bericht fehlt")
			}
			for _, h := range []health.Report{cliHealth, *mcpHealth.Health} {
				var findings []health.Problem
				for _, p := range h.Problems {
					if p.Area == health.AreaModels {
						findings = append(findings, p)
					}
				}
				if override == absolute {
					if len(findings) != 0 {
						t.Errorf("Absoluter Override: Health: %+v", findings)
					}
				} else if h.OK || len(findings) != 1 || findings[0].Level != health.LevelError || findings[0].Message != modelconfig.AbsoluteOverrideMessage || !strings.Contains(findings[0].Hint, "absoluten Pfad") || strings.Contains(findings[0].Hint, relative) {
					t.Errorf("Relativer Override: Health: %+v", h)
				}
			}
			if override == absolute {
				if !cli.Present || cli.File != absolute || len(cli.Problems) != 0 || cli.Assistants["opencode"]["klein"].Model != "absolute-model" {
					t.Fatalf("Absoluter Override: %+v", cli)
				}
				return
			}
			if healthCode != healthExitProblems || cli.Present || cli.File != "" || len(cli.Problems) != 1 || cli.Problems[0].Path != modelconfig.EnvConfig || cli.Problems[0].Message != modelconfig.AbsoluteOverrideMessage {
				t.Fatalf("Relativer Override: %+v; Health Exit-Code: %d", cli, healthCode)
			}
			for _, name := range []string{"claude-code", "cursor", "opencode"} {
				for _, tier := range []string{"klein", "standard", "stark"} {
					if a := cli.Assistants[name][tier]; a.Model != "" || a.Reason != modelconfig.FileInvalid {
						t.Errorf("%s/%s: %+v", name, tier, a)
					}
				}
			}
			text, code := modelsTestCLI(t, cliDir, "models", "show")
			if code != 0 || !strings.Contains(string(text), modelconfig.AbsoluteOverrideMessage) {
				t.Fatalf("CLI-Klartext: %s (Exit-Code %d)", text, code)
			}
		})
	}
}

func modelsTestCLI(t *testing.T, dir string, args ...string) ([]byte, int) {
	t.Helper()
	encoded, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), mainArgsEnv+"="+string(encoded))
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if len(exit.Stderr) > 0 {
			t.Fatalf("%v: %v: %s", args, err, exit.Stderr)
		}
		return out, exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out, 0
}
