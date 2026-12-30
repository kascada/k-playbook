package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/program"
	"github.com/kascada/k-playbook/installer/internal/project"
)

func assistantFixture(t *testing.T, name string) string {
	t.Helper()
	home := t.TempDir()
	oldFind, oldRun, oldFetch, oldHome := assistantFind, assistantRun, assistantFetch, assistantHome
	t.Cleanup(func() {
		assistantFind, assistantRun, assistantFetch, assistantHome = oldFind, oldRun, oldFetch, oldHome
	})
	assistantHome = func() (string, error) { return home, nil }
	path := filepath.Join(home, ".opencode", "bin", "opencode")
	if name == "claude" {
		path = filepath.Join(home, ".local", "share", "claude", "versions", "2.1.0")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not executable test data"), 0644); err != nil {
		t.Fatal(err)
	}
	if name == "claude" {
		launcher := filepath.Join(home, ".local", "bin", "claude")
		if err := os.MkdirAll(filepath.Dir(launcher), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, launcher); err != nil {
			t.Fatal(err)
		}
		path = launcher
	}
	assistantFind = func(string) (string, error) { return path, nil }
	assistantFetch = func(_ context.Context, url string) ([]byte, error) {
		if url == openCodeInstallerURL {
			return []byte("# simulated installer"), nil
		}
		if url != openCodeReleaseURL {
			t.Fatalf("unerwartete Quelle %s", url)
		}
		return []byte(`{"version":"2.7.0","channel":"latest","active":true,"metadata":{"package":"@opencode/cli"}}`), nil
	}
	assistantRun = func(context.Context, string, string, time.Duration, ...string) (string, error) {
		t.Fatal("nicht simulierter Befehlsaufruf")
		return "", nil
	}
	return path
}

func TestAssistantOpenCodeReleaseUndVersion(t *testing.T) {
	for _, tc := range []struct {
		name, before, after, release, status string
		updates                              int
	}{
		{"Update", "2.6.0", "2.7.0", "2.7.0", "updated", 1},
		{"Gleich", "2.7.0", "", "2.7.0", "skipped", 0},
		{"Neuer", "2.8.0", "", "2.7.0", "skipped", 0},
		{"Vorabrelease", "2.6.0", "", "2.7.0-beta.1", "skipped", 0},
		{"LokalerDevBuild", "dev", "", "2.7.0", "skipped", 0},
		{"MigrationV1", "1.9.0", "", "2.7.0", "skipped", 0},
		{"MigrationV3", "2.6.0", "", "3.0.0", "skipped", 0},
		{"Unverändert", "2.6.0", "2.6.0", "2.7.0", "failed", 1},
		{"Abweichend", "2.6.0", "2.8.0", "2.7.0", "failed", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := assistantFixture(t, "opencode")
			updates, queries := 0, 0
			fetch := assistantFetch
			assistantFetch = func(ctx context.Context, url string) ([]byte, error) {
				data, err := fetch(ctx, url)
				return []byte(strings.ReplaceAll(string(data), "2.7.0", tc.release)), err
			}
			assistantRun = func(_ context.Context, binary, input string, timeout time.Duration, args ...string) (string, error) {
				if binary == "bash" {
					updates++
					if input != "# simulated installer" || timeout != assistantUpdateTimeout || !reflect.DeepEqual(args, []string{"-s", "--", "--version", tc.release, "--no-modify-path"}) {
						t.Fatalf("Installer: %q %v %s", input, args, timeout)
					}
					return "", nil
				}
				if binary != path || !reflect.DeepEqual(args, []string{"--version"}) || timeout != assistantQueryTimeout {
					t.Fatalf("Version: %s %v", binary, args)
				}
				queries++
				if queries == 1 {
					return tc.before, nil
				}
				return tc.after, nil
			}
			r, lines := upgradeOpenCodeCLI(context.Background())
			if r.Status != tc.status || updates != tc.updates {
				t.Fatalf("%+v updates=%d lines=%v", r, updates, lines)
			}
			if r.RestartHint != (tc.status == "updated") {
				t.Fatalf("Neustart-Hinweis: %+v", r)
			}
		})
	}
}

func TestAssistantOpenCodeUngeeigneteInstallation(t *testing.T) {
	for _, mode := range []string{"missing", "unknown", "package", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			path := assistantFixture(t, "opencode")
			switch mode {
			case "missing":
				assistantFind = func(string) (string, error) { return "", os.ErrNotExist }
			case "unknown", "package":
				assistantFind = func(string) (string, error) { return "/usr/bin/sh", nil }
			case "symlink":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("/usr/bin/sh", path); err != nil {
					t.Fatal(err)
				}
			}
			r, _ := upgradeOpenCodeCLI(context.Background())
			if r.Status != "skipped" {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestAssistantClaudeNurNativOhneVersionscheck(t *testing.T) {
	for _, tc := range []struct {
		mode, output, status string
		calls                int
	}{
		{"native", "Successfully updated Claude Code to version 2.1.1\n", "updated", 1},
		{"native", "Claude Code is up to date (2.1.0)", "unchanged", 1},
		{"native", "Updates disabled by policy", "unchanged", 1},
		{"missing", "", "skipped", 0},
		{"package", "", "skipped", 0},
		{"unknown", "", "skipped", 0},
	} {
		t.Run(tc.mode+tc.status+tc.output, func(t *testing.T) {
			path := assistantFixture(t, "claude")
			if tc.mode == "missing" {
				assistantFind = func(string) (string, error) { return "", os.ErrNotExist }
			}
			if tc.mode == "package" || tc.mode == "unknown" {
				assistantFind = func(string) (string, error) { return "/usr/bin/sh", nil }
			}
			calls := 0
			assistantFetch = func(context.Context, string) ([]byte, error) {
				t.Fatal("Claude hat keine eigene Release-Abfrage")
				return nil, nil
			}
			assistantRun = func(_ context.Context, binary, input string, timeout time.Duration, args ...string) (string, error) {
				calls++
				if binary != path || input != "" || timeout != assistantUpdateTimeout || !reflect.DeepEqual(args, []string{"update"}) {
					t.Fatalf("%s %v", binary, args)
				}
				return tc.output, nil
			}
			r, _ := upgradeClaudeCLI(context.Background())
			if r.Status != tc.status || calls != tc.calls || r.RestartHint != (tc.status == "updated") {
				t.Fatalf("%+v calls=%d", r, calls)
			}
		})
	}
}

func TestAssistantFehlerInJedemSchritt(t *testing.T) {
	for _, step := range []string{"version", "release", "installer", "update", "verify", "claude"} {
		for _, failure := range []error{errors.New("simulierter Fehler"), context.DeadlineExceeded} {
			t.Run(step+failure.Error(), func(t *testing.T) {
				name := "opencode"
				if step == "claude" {
					name = "claude"
				}
				assistantFixture(t, name)
				fetch := assistantFetch
				assistantFetch = func(ctx context.Context, url string) ([]byte, error) {
					if (step == "release" && url == openCodeReleaseURL) || (step == "installer" && url == openCodeInstallerURL) {
						return nil, failure
					}
					return fetch(ctx, url)
				}
				queries := 0
				assistantRun = func(_ context.Context, binary, _ string, _ time.Duration, args ...string) (string, error) {
					if binary == "bash" {
						if step == "update" {
							return "", failure
						}
						return "", nil
					}
					queries++
					if step == "claude" || (step == "version" && queries == 1) || (step == "verify" && queries == 2) {
						return "", failure
					}
					return "2.6.0", nil
				}
				f := upgradeOpenCodeCLI
				if name == "claude" {
					f = upgradeClaudeCLI
				}
				r, lines := f(context.Background())
				if r.Status != "failed" || !strings.Contains(strings.Join(lines, " "), failure.Error()) {
					t.Fatalf("%+v %v", r, lines)
				}
			})
		}
	}
}

func TestAssistantAeussererLaufGenauEinmal(t *testing.T) {
	for _, mode := range []string{"normal", "command", "check", "project-only", "reexec"} {
		t.Run(mode, func(t *testing.T) {
			root := upgradeProjectDir(t, "v0.16.8")
			setOwnVersion(t, "v0.16.8")
			beforeOC, beforeClaude := assistantUpgradeOpenCode, assistantUpgradeClaude
			t.Cleanup(func() { assistantUpgradeOpenCode, assistantUpgradeClaude = beforeOC, beforeClaude })
			calls := []string{}
			assistantUpgradeOpenCode = func(context.Context) (assistantUpgradeReport, []string) {
				calls = append(calls, "opencode")
				return assistantUpgradeReport{Status: "failed", Error: "timeout"}, []string{"OpenCode CLI: timeout"}
			}
			assistantUpgradeClaude = func(context.Context) (assistantUpgradeReport, []string) {
				calls = append(calls, "claude")
				return assistantUpgradeReport{Status: "updated", RestartHint: true}, []string{"Claude Code: Assistenten-Hinweis"}
			}
			t.Setenv(viaCommandEnv, "0")
			if mode == "command" {
				t.Setenv(viaCommandEnv, "1")
			}
			options := upgradeOptions{asJSON: true, check: mode == "check", projectOnly: mode == "project-only"}
			if mode == "reexec" {
				setOwnVersion(t, "v0.16.7")
				installTargetInPath(t)
				stubUpgradeSteps(t, func(context.Context, string) (program.Result, error) {
					return program.Result{Installed: true, Target: "/fake/k-playbook"}, nil
				})
				upgradeReexec = func(_ string, dir string, _ bool, out io.Writer) (reexecResult, error) {
					r := upgrade(context.Background(), project.Environment{ProjectDir: dir}, upgradeOptions{projectOnly: true, asJSON: true}, out)
					return reexecResult{Project: r.Project, GitSurgeon: r.GitSurgeon, Messages: r.Messages}, nil
				}
			}
			r := upgrade(context.Background(), project.Environment{ProjectDir: root}, options, io.Discard)
			want := 2
			if mode == "check" || mode == "project-only" {
				want = 0
			}
			if len(calls) != want || r.Project == nil || r.GitSurgeon == nil {
				t.Fatalf("calls=%v report=%+v", calls, r)
			}
			if mode != "reexec" && r.RestartRequired {
				t.Fatal("Assistenten-Hinweis fordert keinen MCP-Neustart")
			}
			if want == 2 && !reflect.DeepEqual(calls, []string{"opencode", "claude"}) {
				t.Fatalf("Reihenfolge: %v", calls)
			}
			if _, err := json.Marshal(r); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAssistantBefehleNichtinteraktivUndMitFrist(t *testing.T) {
	output, err := runAssistantCommand(context.Background(), "sh", "", time.Second, "-c", `read value; printf '%s:%s' "$CI" "$NO_COLOR"`)
	if err != nil || output != "1:1" {
		t.Fatalf("output=%q err=%v", output, err)
	}
	_, err = runAssistantCommand(context.Background(), "sh", "", 20*time.Millisecond, "-c", "sleep 30")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Frist: %v", err)
	}
}

func TestAssistantReleaseHTTPFehlerUndFrist(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wait" {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	if _, err := fetchAssistantResource(context.Background(), server.URL); err == nil {
		t.Fatal("HTTP-Fehler fehlt")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := fetchAssistantResource(ctx, server.URL+"/wait"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Frist: %v", err)
	}
}
