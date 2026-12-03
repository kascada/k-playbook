package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// k_playbook_maintain ist die Hülle über project.RunMaintenance, der Funktion
// hinter `k-playbook maintain` (Task 207): der Wartungslauf ohne KI, den
// /k-maintenance als ersten Schritt ruft.
const maintainTool = "k_playbook_maintain"

// runMaintenance ist austauschbar, damit Tests den Export nicht anstoßen.
var runMaintenance = project.RunMaintenance

type maintainInput struct {
	ProjectDir string   `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Only       []string `json:"only,omitempty" jsonschema:"Die Schritte, die laufen sollen, wie --only. Fehlt das Feld, läuft das Tagesprogramm aus maintenance.daily (ohne Feld die Vorgabe). Eine leere Liste ist ein Aufruffehler."`
	DryRun     bool     `json:"dryRun,omitempty" jsonschema:"Vorschau wie --dry-run: zeigt, was geschähe, ohne zu schreiben."`
	Commit     bool     `json:"commit,omitempty" jsonschema:"Git-Sicherung anfordern wie --commit; schaltet eine deaktivierte Sicherung nicht ein. Nie ein Push."`
}

// maintainEnvelope ist die Antwortform: das Ergebnis des Laufs eingebettet,
// dazu log mit Fortschritt und Ausgabe des Exports.
type maintainEnvelope struct {
	OK         bool   `json:"ok"`
	Tool       string `json:"tool"`
	ProjectDir string `json:"projectDir"`
	DryRun     bool   `json:"dryRun,omitempty"`
	*project.MaintenanceResult
	Log   string         `json:"log,omitempty"`
	Error *errorEnvelope `json:"error,omitempty"`
}

// lockedBuffer sammelt Fortschritt und Ausgabe des Export-Unterprozesses. Der
// Server spricht JSON-RPC über stdout; nichts aus dem Lauf darf dorthin. exec
// kopiert stdout und stderr des Kindprozesses in eigenen Goroutinen, deshalb
// die Sperre.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

const maintainToolDescription = "Der Wartungslauf des Projekts ohne KI, dieselbe Funktion wie `k-playbook maintain`. " +
	"Ohne only läuft das Tagesprogramm aus maintenance.daily in K-PLAYBOOK.yaml (fehlt das Feld, die Vorgabe); only " +
	"wählt Schritte gezielt (Schritte heute: docs-backup — sichert keph:/docs/ nach maintenance.backup.target), eine " +
	"leere Liste ist invalid_input, ein unbekannter Schritt invalid_selection, beides vor jedem Schreiben. dryRun zeigt, " +
	"was geschähe, ohne zu schreiben; commit fordert die Git-Sicherung nur des Ziels an, nie einen Push. Antwort: " +
	"selection (woher die Auswahl kam), steps (je Schritt step, status — erfolgreich, übersprungen oder Fehler —, " +
	"reason und notes), failed (mindestens ein Schritt gescheitert; das ist kein Werkzeugfehler) und log (Fortschritt " +
	"und Ausgabe des Exports, die die CLI auf stdout und stderr schreibt). Die KI-Schritte der Wartung — Befunde " +
	"einordnen, Code-Doku — übernimmt /k-maintenance."

func addMaintainTool(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: maintainTool, Description: maintainToolDescription}, maintainHandler)
}

func maintainHandler(ctx context.Context, _ *mcp.CallToolRequest, input maintainInput) (*mcp.CallToolResult, any, error) {
	fail := func(dir, code, message string) *mcp.CallToolResult {
		return jsonToolResult(maintainEnvelope{OK: false, Tool: maintainTool, ProjectDir: dir,
			Error: &errorEnvelope{Code: code, Message: message}}, true)
	}
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return fail(projectDir, projectDirErrorCode(err), err.Error()), nil, nil
	}
	// Eine wörtlich leere Liste (only: []) ist etwas anderes als ein fehlendes
	// Feld: Wer only nennt, will eine Auswahl, und ohne Schritt gibt es keine.
	// RunMaintenance wiese sie selbst als MaintenanceSelectionError ab, das wäre
	// invalid_selection. Gemeint ist aber kein falscher Schrittname, sondern ein
	// fehlerhafter Aufruf; deshalb meldet das Werkzeug sie vorher als
	// invalid_input.
	if input.Only != nil && len(input.Only) == 0 {
		return fail(projectDir, "invalid_input", "only ist eine leere Liste — nichts ausgeführt. Ohne only läuft das "+
			"Tagesprogramm; sonst mindestens einen Schritt nennen (gültig: "+strings.Join(project.MaintenanceStepNames(), ", ")+")."), nil, nil
	}

	var log lockedBuffer
	result, err := runMaintenance(ctx, projectDir, project.MaintenanceOptions{
		Only: input.Only, DryRun: input.DryRun, Commit: input.Commit, Out: &log, ErrOut: &log,
	})
	var selection *project.MaintenanceSelectionError
	switch {
	case errors.As(err, &selection):
		return fail(projectDir, "invalid_selection", err.Error()), nil, nil
	case err != nil:
		return fail(projectDir, "config_invalid", err.Error()), nil, nil
	}
	return jsonToolResult(maintainEnvelope{OK: true, Tool: maintainTool, ProjectDir: projectDir, DryRun: input.DryRun,
		MaintenanceResult: &result, Log: log.String()}, false), nil, nil
}
