package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/githubaccess/accesstest"
	"github.com/kascada/k-playbook/installer/internal/program"
	"github.com/kascada/k-playbook/installer/internal/project"
)

func TestUpgradeGitHubBerechtigungsfehlerImJSON(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("kein git im Pfad")
	}
	const (
		claude        = ".claude/settings.local.json"
		openCode      = ".opencode/opencode.jsonc"
		exclude       = ".git/info/exclude"
		projectIgnore = ".k-playbook/.gitignore"
	)
	for _, tc := range []struct {
		name, hint                                         string
		check, tracked, conflict, excludeError, setupError bool
	}{
		{name: "Fehler beim Ausschluss trotz erfolgreicher Einträge", hint: "GitHub-Berechtigungen nicht vollständig nachgezogen:", excludeError: true},
		{name: "zwei unabhängige Fehler", hint: "GitHub-Berechtigungen nicht vollständig nachgezogen:", excludeError: true, setupError: true},
		{name: "Erfolg", hint: "GitHub-Berechtigungen in " + claude + " eingetragen"},
		{name: "Vorschau", hint: "GitHub-Berechtigungen für Claude Code würden", check: true, excludeError: true},
		{name: "erfasstes Ziel", hint: claude + " bleibt unberührt", tracked: true},
		{name: "Konflikthinweis", hint: "Widerspruch in .claude/settings.json", conflict: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := upgradeProjectDir(t, "v0.17.0")
			setOwnVersion(t, "v0.17.0")
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			runRepairTestGit(t, root, "init", "-q")
			runRepairTestGit(t, root, "remote", "add", "origin", "https://github.com/example/upgrade-test.git")
			writeRepairTestFile(t, project.ConfigPath(root), "schema_version: "+project.SchemaVersion+"\nproject:\n  repo_root: .\n  vcs: git\n", 0o644)
			writeRepairTestFile(t, accesstest.Empty(t), `services:
  test:
    repo: example/upgrade-test
    access:
      - type: public
`, 0o600)
			if tc.tracked {
				writeRepairTestFile(t, filepath.Join(root, claude), "{}\n", 0o644)
				runRepairTestGit(t, root, "add", "-f", "--", claude)
			}
			if tc.conflict {
				writeRepairTestFile(t, filepath.Join(root, ".claude/settings.json"), `{"permissions":{"deny":["Bash(k-playbook github run * -- gh issue*)"]}}`, 0o644)
			}
			if tc.excludeError {
				// Git sieht keine Ausschlussdatei, beim Schreiben fehlt aber
				// das Elternverzeichnis des Symlink-Ziels. chmod wäre als root
				// wirkungslos; ein Verzeichnis statt der Datei lehnt schon Git ab.
				path := filepath.Join(root, exclude)
				// Ohne Git-Template gibt es weder die Datei noch zwingend ihr Verzeichnis.
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err := os.Symlink("fehlt/exclude", path); err != nil {
					t.Fatal(err)
				}
			}
			var wantProjectError string
			if tc.setupError {
				path := filepath.Join(root, projectIgnore)
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
				_, err := os.ReadFile(path)
				wantProjectError = path + " lesen: " + err.Error()
			}

			args := []string{"--project-only", "--json"}
			if tc.check {
				args[0] = "--check"
			}
			stdout := runUpgradeText(t, args...)
			var report struct {
				SchemaVersion string                     `json:"schemaVersion"`
				Project       map[string]json.RawMessage `json:"project"`
				Messages      []string                   `json:"messages"`
			}
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatal(err)
			}
			if report.SchemaVersion != "4" || report.Project == nil {
				t.Fatalf("Bericht ohne Schema 4 oder Projektschritt: %s", stdout)
			}
			if !strings.Contains(strings.Join(report.Messages, "\n"), tc.hint) {
				t.Errorf("Meldung %q fehlt: %v", tc.hint, report.Messages)
			}
			if value, present := report.Project["error"]; tc.setupError {
				var got string
				if err := json.Unmarshal(value, &got); err != nil || got != wantProjectError {
					t.Errorf("project.error = %s, erwartet %q", value, wantProjectError)
				}
			} else if present {
				t.Errorf("unerwartetes project.error = %s", value)
			}
			value, present := report.Project["githubPermissionsError"]
			if tc.excludeError && !tc.check {
				var got string
				if err := json.Unmarshal(value, &got); err != nil || !strings.Contains(got, exclude+" schreiben:") {
					t.Errorf("project.githubPermissionsError = %s, Schreibfehler für %s erwartet", value, exclude)
				}
				if !strings.Contains(string(report.Project["githubPermissions"]), tc.hint) {
					t.Error("bisherige Berechtigungsfehlermeldung fehlt in project.githubPermissions")
				}
			} else if present {
				t.Errorf("unerwartetes project.githubPermissionsError = %s", value)
			}
			var changed bool
			if err := json.Unmarshal(report.Project["changed"], &changed); err != nil || changed == tc.check {
				t.Errorf("project.changed = %s bei check = %v", report.Project["changed"], tc.check)
			}
			if data, err := os.ReadFile(filepath.Join(root, openCode)); tc.check {
				if !os.IsNotExist(err) {
					t.Errorf("Vorschau hat OpenCode-Datei nicht unangetastet gelassen: %v", err)
				}
			} else if err != nil || !strings.Contains(string(data), "k-playbook github run") {
				t.Errorf("OpenCode-Berechtigungen wurden nicht geschrieben: %v", err)
			}
		})
	}
}

func TestUpgradeReexecReichtGitHubBerechtigungsfehlerDurch(t *testing.T) {
	upgradeProjectDir(t, "v0.17.0")
	installTargetInPath(t)
	setOwnVersion(t, "v0.16.8")

	// Der alte Elternprozess liest project nicht als upgradeProjectReport.
	// Auch eine Eigenschaft, die kein Projektschritt dieses Prozesses kennt,
	// muss zusammen mit githubPermissionsError im äußeren JSON ankommen.
	const childProject = `{"changed":true,"error":"Setup fehlgeschlagen","githubPermissionsError":"Schreiben fehlgeschlagen\nEntfernen fehlgeschlagen","unbekannt":{"wert":"unverändert"}}`
	stub := filepath.Join(t.TempDir(), "k-playbook-neu")
	writeRepairTestFile(t, stub, `#!/bin/sh
[ "$#" = 3 ] && [ "$1" = upgrade ] && [ "$2" = --project-only ] && [ "$3" = --json ] || exit 7
cat <<'JSON'
{"schemaVersion":"4","project":`+childProject+`,"messages":["Zeile des Kinds"]}
JSON
`, 0o755)
	stubUpgradeSteps(t, func(context.Context, string) (program.Result, error) {
		return program.Result{Target: stub, Expected: "v0.17.0", Installed: true}, nil
	})

	report := runUpgradeJSON(t)
	var want any
	if err := json.Unmarshal([]byte(childProject), &want); err != nil {
		t.Fatal(err)
	}
	if !report.Program.Installed || !reflect.DeepEqual(report.Project, want) {
		t.Errorf("project = %#v, erwartet unveränderten Bericht des Kinds %#v", report.Project, want)
	}
}
