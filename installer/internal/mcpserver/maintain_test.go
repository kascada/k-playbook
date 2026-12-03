package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

func decodeMaintain(t *testing.T, result *mcp.CallToolResult) maintainEnvelope {
	t.Helper()
	var envelope maintainEnvelope
	if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}

// stubMaintenance ersetzt den Lauf, merkt sich die Optionen und schreibt auf
// beide Ausgaben, wie Fortschritt und Export es tun.
func stubMaintenance(t *testing.T, result project.MaintenanceResult) *project.MaintenanceOptions {
	t.Helper()
	got := &project.MaintenanceOptions{}
	original := runMaintenance
	runMaintenance = func(_ context.Context, _ string, options project.MaintenanceOptions) (project.MaintenanceResult, error) {
		*got = options
		fmt.Fprintln(options.Out, "docs-backup: Export vm:proj docs/ → keph-backup/docs")
		fmt.Fprintln(options.ErrOut, "Hinweis von Kephalaion")
		return result, nil
	}
	t.Cleanup(func() { runMaintenance = original })
	return got
}

// Ohne only läuft das Tagesprogramm: keine Auswahl, kein dryRun, kein
// Commit; Ergebnis je Schritt im Umschlag, Fortschritt und Ausgabe des
// Exports im Feld log statt auf stdout.
func TestMaintainWerkzeugTagesprogramm(t *testing.T) {
	root := newDocProject(t)
	got := stubMaintenance(t, project.MaintenanceResult{Selection: "maintenance.daily",
		Steps: []project.MaintenanceStepResult{{Step: "docs-backup", Status: project.MaintenanceOK, Reason: "exportiert"}}})

	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if result.IsError || !envelope.OK || envelope.Tool != maintainTool || envelope.ProjectDir != root {
		t.Fatalf("Umschlag: %+v", envelope)
	}
	if got.Only != nil || got.DryRun || got.Commit {
		t.Errorf("Optionen: %+v", got)
	}
	if envelope.MaintenanceResult == nil || envelope.Selection != "maintenance.daily" || len(envelope.Steps) != 1 ||
		envelope.Steps[0].Status != project.MaintenanceOK || envelope.Failed {
		t.Errorf("Ergebnis: %+v", envelope.MaintenanceResult)
	}
	if !strings.Contains(envelope.Log, "docs-backup: Export") || !strings.Contains(envelope.Log, "Hinweis von Kephalaion") {
		t.Errorf("log: %q", envelope.Log)
	}
}

// Ein gescheiterter Schritt ist kein Werkzeugfehler: failed im Ergebnis.
func TestMaintainWerkzeugSchrittFehler(t *testing.T) {
	root := newDocProject(t)
	stubMaintenance(t, project.MaintenanceResult{Selection: "--only", Failed: true,
		Steps: []project.MaintenanceStepResult{{Step: "docs-backup", Status: project.MaintenanceFailed, Reason: "partiell"}}})

	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root, Only: []string{"docs-backup"}})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if result.IsError || !envelope.OK || !envelope.Failed || envelope.Steps[0].Reason != "partiell" {
		t.Fatalf("Umschlag: %+v", envelope)
	}
}

// only, dryRun und commit gehen unverändert an den Lauf, und der Umschlag
// trägt dryRun. Der Test läuft gegen den Stub und prüft nur dieses
// Weiterreichen, nicht dass eine Vorschau nichts schreibt: Das belegt
// TestDocsBackupVorschau im Paket project mit der echten Funktion und einem
// gefälschten Export (Ziel, Git und Konfiguration unverändert).
func TestMaintainWerkzeugReichtSchalterWeiter(t *testing.T) {
	root := newDocProject(t)
	got := stubMaintenance(t, project.MaintenanceResult{Selection: "--only",
		Steps: []project.MaintenanceStepResult{{Step: "docs-backup", Status: project.MaintenanceOK, Reason: "Vorschau: nichts geschrieben"}}})

	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root,
		Only: []string{"docs-backup"}, DryRun: true, Commit: true})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if result.IsError || !envelope.OK || !envelope.DryRun {
		t.Fatalf("Umschlag: %+v", envelope)
	}
	if !got.DryRun || !got.Commit || len(got.Only) != 1 || got.Only[0] != "docs-backup" {
		t.Errorf("Optionen: %+v", got)
	}
}

// Ein unbekannter Schritt ist invalid_selection, vor jedem Schreiben — mit
// der echten Funktion.
func TestMaintainWerkzeugUnbekannterSchritt(t *testing.T) {
	root := newDocProject(t)
	before := snapshotTree(t, root)

	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root, Only: []string{"gibt-es-nicht"}})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if !result.IsError || envelope.OK || envelope.Error == nil || envelope.Error.Code != "invalid_selection" ||
		!strings.Contains(envelope.Error.Message, "gibt-es-nicht") || !strings.Contains(envelope.Error.Message, "docs-backup") {
		t.Fatalf("Umschlag: %+v", envelope)
	}
	if after := snapshotTree(t, root); after != before {
		t.Errorf("Projekt geändert")
	}
}

// Eine wörtlich leere Liste ist ein Aufruffehler: invalid_input, bevor der
// Lauf startet.
func TestMaintainWerkzeugLeereAuswahl(t *testing.T) {
	root := newDocProject(t)
	called := false
	original := runMaintenance
	runMaintenance = func(context.Context, string, project.MaintenanceOptions) (project.MaintenanceResult, error) {
		called = true
		return project.MaintenanceResult{}, nil
	}
	t.Cleanup(func() { runMaintenance = original })

	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root, Only: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if !result.IsError || envelope.Error == nil || envelope.Error.Code != "invalid_input" ||
		!strings.Contains(envelope.Error.Message, "nichts ausgeführt") || called {
		t.Fatalf("Umschlag: %+v, gelaufen %v", envelope, called)
	}

	// Über JSON: "only": [] kommt als leere Liste an, nicht als fehlendes Feld.
	var input maintainInput
	if err := json.Unmarshal([]byte(`{"projectDir":"x","only":[]}`), &input); err != nil {
		t.Fatal(err)
	}
	if input.Only == nil {
		t.Error(`"only": [] kommt als nil an und liefe als Tagesprogramm`)
	}
}

// Ohne Block maintenance oder mit abgeschalteter Sicherung ist der Schritt
// übersprungen — mit der echten Funktion, ohne Export.
func TestMaintainWerkzeugSicherungAbgeschaltet(t *testing.T) {
	for name, block := range map[string]string{
		"ohne Block":  "",
		"deaktiviert": "\nmaintenance:\n  backup:\n    enabled: false\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := newDocProject(t)
			path := project.ConfigPath(root)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			config := removeMaintenanceBlock(string(data)) + block
			if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}

			result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root})
			if err != nil {
				t.Fatal(err)
			}
			envelope := decodeMaintain(t, result)
			if result.IsError || !envelope.OK || envelope.Failed || len(envelope.Steps) != 1 ||
				envelope.Steps[0].Status != project.MaintenanceSkipped || !strings.Contains(envelope.Steps[0].Reason, "deaktiviert") {
				t.Fatalf("Umschlag: %+v", envelope)
			}
			if _, err := os.Stat(filepath.Join(root, "keph-backup")); !os.IsNotExist(err) {
				t.Errorf("Ziel angelegt: %v", err)
			}
		})
	}
}

// Ein Fehler von RunMaintenance, der keine ungültige Auswahl ist, wird
// config_invalid — mit der echten Funktion und einem Block maintenance:, der
// sich nicht lesen lässt.
func TestMaintainWerkzeugKonfigurationUnlesbar(t *testing.T) {
	root := newDocProject(t)
	path := project.ConfigPath(root)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config := removeMaintenanceBlock(string(data)) + "\nmaintenance:\n  backup:\n    enabled: yes\n"
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, root)

	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: root})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if !result.IsError || envelope.OK || envelope.Error == nil || envelope.Error.Code != "config_invalid" ||
		!strings.Contains(envelope.Error.Message, "nicht lesbar") || envelope.MaintenanceResult != nil {
		t.Fatalf("Umschlag: %+v", envelope)
	}
	if after := snapshotTree(t, root); after != before {
		t.Errorf("Projekt geändert")
	}
}

func TestMaintainWerkzeugOhneProjekt(t *testing.T) {
	result, _, err := maintainHandler(context.Background(), nil, maintainInput{ProjectDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeMaintain(t, result)
	if !result.IsError || envelope.Error == nil || envelope.Error.Code != "project_not_found" {
		t.Fatalf("ohne Projekt: %+v", envelope)
	}
}

// removeMaintenanceBlock schneidet den Block maintenance: aus der
// Konfiguration, die CreateConfig schreibt.
func removeMaintenanceBlock(config string) string {
	var kept []string
	inBlock := false
	for _, line := range strings.Split(config, "\n") {
		switch {
		case strings.HasPrefix(line, "maintenance:"):
			inBlock = true
			continue
		case inBlock && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "#") || line == ""):
			continue
		default:
			inBlock = false
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n") + "\n"
}

// snapshotTree beschreibt Pfade, Größen und Zeiten unter root.
func snapshotTree(t *testing.T, root string) string {
	t.Helper()
	var entries []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		entries = append(entries, fmt.Sprintf("%s %d %d", rel, info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(entries, "\n")
}
