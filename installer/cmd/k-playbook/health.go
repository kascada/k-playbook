package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/health"
	"github.com/kascada/k-playbook/installer/internal/procgroup"
)

// Exit-Codes von `k-playbook health`: 0 ohne Fehler — Warnungen zählen nicht —,
// 1 mit mindestens einem Fehler, 2 bei Aufruffehlern (unbekannte Option, kein
// Projekt).
const (
	healthExitProblems = 1
	healthExitUsage    = 2
)

// runHealth gibt die Umgebungsprüfung aus — dieselbe Fachlogik, die das
// MCP-Werkzeug k_playbook_health als Hülle anbietet und die das Briefing als
// Abschnitt health trägt: Fehler und Warnungen über die Umgebung des
// Projekts, je Eintrag Stufe, Bereich, Satz und Abhilfe. Ohne --json der
// Klartext, derselbe Block wie im Briefing; mit --json der Report.
func runHealth(args []string) error {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "-h", "--help", "help":
			printHealthUsage(os.Stdout)
			return nil
		default:
			return exitError{code: healthExitUsage, err: fmt.Errorf("unbekannte Option %s — erwartet wird health [--json]", arg)}
		}
	}

	projectDir, err := todoProjectDir()
	if err != nil {
		return exitError{code: healthExitUsage, err: err}
	}
	ctx, stop := procgroup.NotifyContext(context.Background())
	defer stop()
	report := health.Check(ctx, projectDir)

	if asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return err
		}
	} else if err := writeHealthText(os.Stdout, report); err != nil {
		return err
	}
	if !report.OK {
		// Die Liste steht schon auf stdout; der Exit-Code sagt es dem Skript.
		return exitError{code: healthExitProblems}
	}
	return nil
}

// writeHealthText rendert den Report zum Lesen: ohne Problem eine Zeile,
// sonst eine Zeile je Eintrag mit Stufe, Bereich, Satz und Abhilfe. Dieselbe
// Form steht im Klartext des Briefings.
func writeHealthText(out io.Writer, report health.Report) error {
	_, err := io.WriteString(out, healthText(report))
	return err
}

func healthText(report health.Report) string {
	if len(report.Problems) == 0 {
		return "Umgebung: keine Probleme\n"
	}
	var b strings.Builder
	b.WriteString("Umgebung:\n")
	for _, problem := range report.Problems {
		fmt.Fprintf(&b, "  [%s] %s: %s", problem.Level, problem.Area, problem.Message)
		if problem.Hint != "" {
			fmt.Fprintf(&b, " — %s", problem.Hint)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// exitError trägt einen Exit-Code zu einem Fehler. Ohne err schweigt main und
// setzt nur den Code — für den Fall, dass die Ausgabe schon alles sagt.
type exitError struct {
	code int
	err  error
}

func (e exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e exitError) Unwrap() error { return e.err }

// exitCodeOf nennt den Exit-Code zu einem Fehler von run: den eines
// exitError, sonst 1.
func exitCodeOf(err error) int {
	var coded exitError
	if errors.As(err, &coded) {
		return coded.code
	}
	return 1
}

func printHealthUsage(out io.Writer) {
	fmt.Fprint(out, `k-playbook health — Fehler und Warnungen über die Umgebung des Projekts

Aufruf:
  k-playbook health [--json]

Prüft die Umgebung des Projekts und nennt alles, was nicht stimmt — nicht nur
das erste Problem. Je Eintrag Stufe (error oder warning), Bereich, ein Satz
und die Abhilfe; nie ein Token oder ein Wert aus einer Datei (Dienst- und
Schlüsselnamen dürfen vorkommen). Repariert und geschrieben wird nichts —
auch keine fehlende GitHub-Zugangsdatei; die legt k-playbook github init an.
Die Bereiche heute:

  kephalaion      jede nicht bereite Anbindung: error, auch eine nicht
                  eingetragene; ein account: im Block kephalaion: von
                  K-PLAYBOOK.yaml, den k-playbook nicht liest: warning
  baseTools       je fehlendem Basis-Werkzeug eine warning
  versionSources  keph:/k-playbook/inventory.md da, aber nicht lesbar, von
                  unbekannter Fassung oder mit roots: error; Kephalaion
                  bereit, das Dokument aber nicht erreichbar: error (nicht
                  bereit meldet schon kephalaion)
  github          die persönliche GitHub-Zugangsdatei ~/.config/k-playbook/
                  github.yaml sagt etwas Falsches: je Problem ein error mit
                  dem Pfad in der Datei vorn im Satz; je Dienst ohne
                  verfügbaren Zugang eine warning; eine fehlende Datei ist
                  kein Eintrag. Dazu die Berechtigungen der Clients für
                  GitHub über run: fehlen sie trotz Dienst, stehen sie ohne
                  Dienst noch da, lassen sie sich nicht eintragen oder
                  widerspricht ihnen ein Eintrag, je eine warning
  models          Warnungen oder Fehler der persönlichen Modellzuordnung;
                  eine fehlende Datei ist kein Eintrag
  share           das Verzeichnis der mitgelieferten Dateien ist unbekannt,
                  oder ein Container teilt den Projektordner mit dem Host,
                  ohne dass K_PLAYBOOK_SHARE_DIR gesetzt ist: warning
  anchor          .k-playbook/K-PLAYBOOK.yaml liegt in einem Git-Worktree
                  und ist weder versioniert noch ignoriert: warning
  frontmatter     je Command oder Skill, dessen Frontmatter kein gültiges
                  YAML ist: error
  tasks           verwaiste oder inkonsistente subtasks oder nicht prüfbare
                  Task-Verbünde: warning; eine nicht bereite Collection
                  meldet schon kephalaion
  program         das Programm ist älter als das neueste Release: warning

Ohne --json der Klartext: ohne Problem die Zeile „Umgebung: keine Probleme“,
sonst „Umgebung:“ und je Eintrag „[stufe] bereich: satz — abhilfe“ — derselbe
Block, den das Briefing trägt. Mit --json der Report {ok, problems}, je Eintrag
level, area, message, hint; ok ist false, sobald ein Eintrag error trägt.

Exit-Code 0 ohne Fehler (Warnungen zählen nicht), 1 mit mindestens einem
Fehler, 2 bei Aufruffehlern. Gesucht wird das Projekt ab dem
Arbeitsverzeichnis aufwärts. Dasselbe wie das MCP-Werkzeug k_playbook_health.
`)
}
