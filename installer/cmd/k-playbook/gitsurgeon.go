package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/kascada/k-playbook/installer/internal/procgroup"
	"github.com/kascada/k-playbook/installer/internal/program"
)

// k-playbook git-surgeon — richtet git-surgeon für den Benutzer ein: die feste
// Version nach ~/.local/bin/git-surgeon und den Skill von git-surgeon für die
// Assistenten (program.EnsureGitSurgeon). Es braucht kein Projekt.
//
// Derselbe Schritt läuft in `k-playbook upgrade` und am Ende von bin/install;
// dieses Subkommando ist der Weg, ihn allein aufzurufen und nachzuholen.

// Exit-Codes von `k-playbook git-surgeon`, wie bei health, github und
// maintain: 1 heißt, der Schritt hat etwas versucht und ist gescheitert, 2 ist
// ein Aufruffehler. Eine fremde Installation und ein übersprungener Schritt
// sind kein Scheitern und enden mit 0. Die Vorschau von --check endet mit 0,
// solange sie nichts findet, woran schon der Lauf vor dem Laden scheiterte:
// ein Verzeichnis am Ziel oder ein Ziel eines anderen Benutzers meldet auch
// sie als gescheitert, mit 1.
const (
	gitSurgeonExitFailed = 1
	gitSurgeonExitUsage  = 2
)

// gitSurgeonEnsure ist der Schritt selbst, für dieses Subkommando und für
// `k-playbook upgrade`. Austauschbar, damit die Ausgabe je Lage ohne Netz und
// ohne ein HOME prüfbar ist und kein Test von upgrade das ~/.local/bin dieses
// Rechners erreicht (TestMain setzt dafür einen Ersatz).
var gitSurgeonEnsure = program.EnsureGitSurgeon

func runGitSurgeon(out io.Writer, args []string) error {
	check, asJSON := false, false
	for _, arg := range args {
		switch arg {
		case "--check":
			check = true
		case "--json":
			asJSON = true
		case "-h", "--help", "help":
			printGitSurgeonUsage(out)
			return nil
		default:
			return exitError{code: gitSurgeonExitUsage, err: fmt.Errorf("unbekannte Option %s — erwartet wird git-surgeon [--check] [--json]", arg)}
		}
	}

	// Ein SIGINT oder SIGTERM bricht den Download ab; das Ziel ist bis zum
	// Umbenennen unberührt.
	ctx, stop := procgroup.NotifyContext(context.Background())
	defer stop()
	report := gitSurgeonEnsure(ctx, check)

	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return err
		}
	} else {
		for _, line := range report.Lines() {
			fmt.Fprintln(out, line)
		}
	}
	if report.Failed() {
		// Die Ausgabe sagt schon alles; main setzt nur den Code.
		return exitError{code: gitSurgeonExitFailed}
	}
	return nil
}

func printGitSurgeonUsage(out io.Writer) {
	fmt.Fprintf(out, `k-playbook git-surgeon — git-surgeon für den Benutzer einrichten

Aufruf:
  k-playbook git-surgeon [--check] [--json]

git-surgeon (github.com/raine/git-surgeon) staged und committet einzelne
Hunks ohne Rückfrage; die Assistenten benutzen es über seinen Skill, wenn ein
Commit nur einen Teil der Änderungen im Arbeitsbaum aufnehmen soll. Dieser
Befehl bringt die Version, die in k-playbook festgeschrieben ist (%[1]s), nach
~/.local/bin/git-surgeon und richtet den Skill ein. Er braucht kein Projekt.
Derselbe Schritt läuft in k-playbook upgrade und am Ende von bin/install.

Vier Lagen, in dieser Reihenfolge geprüft:

  1. Fremde Installation: git-surgeon im PATH ist eine andere Datei als
     ~/.local/bin/git-surgeon (systemweit, Homebrew, cargo), oder dort liegt
     ein Symlink. Nichts wird installiert, ersetzt oder verdoppelt; die
     Meldung nennt Pfad, gefundene und erwartete Version und die beiden Wege:
     dort selbst aktualisieren und den Skill mit
     %[2]s einrichten, oder die Installation
     entfernen, damit k-playbook übernimmt.
  2. ~/.local/bin liegt nicht im PATH: nur der Hinweis darauf, wie bei
     k-playbook selbst; keine Installation, kein Skill.
  3. git-surgeon fehlt: das Release-Archiv dieser Plattform wird von GitHub
     geladen, gegen die im Programm hinterlegte sha256 geprüft, entpackt und
     installiert.
  4. Am Ziel liegt eine Datei: älter oder nicht ausführbar wird sie ersetzt,
     gleich bleibt sie, neuer bleibt sie und wird genannt — zurückgestuft
     wird nie.

Ersetzt wird atomar über eine temporäre Datei neben dem Ziel; ohne sudo und
ohne Schreiben außerhalb von ~/.local/bin.

Der Skill: Nach jedem Installieren und Ersetzen ruft der Befehl
%[2]s über das verwaltete Binary auf, sonst
nur, wenn die Skill-Datei fehlt. Der Skill liegt dann unter
~/.claude/skills/git-surgeon/ in der Benutzerkonfiguration und gilt damit in
allen Projekten dieses Rechners; Claude Code und OpenCode lesen ihn beide von
dort. Liegt er zusätzlich unter ~/.config/opencode/skills/git-surgeon/, nennt
die Meldung den Pfad — entfernt wird nichts.

--check schreibt nichts, lädt nichts und sagt, was ein Lauf täte. --json gibt
den Bericht als JSON aus (state, check, target, path, found, expected, url,
sum, foreignPlatform, sourceNote, skill, hint, error); state ist installed,
replaced, current, newer, foreign, skipped oder failed, mit --check auch
missing und outdated.

Exit-Code 0, wenn git-surgeon eingerichtet ist oder der Schritt hier nichts
zu tun hat (auch fremde Installation, ~/.local/bin nicht im PATH, Plattform
ohne Release-Archiv, abgeschaltete Release-Quelle und eine Vorschau, die
nichts Hinderliches findet); 1, wenn der Schritt gescheitert ist — ohne Netz,
bei falscher Prüfsumme, bei einem Ziel, das ein Verzeichnis ist, nicht
beschreibbar ist oder nicht dem Benutzer gehört, oder wenn sich der Skill
nicht einrichten ließ —, dann nennt die Meldung den Grund; 2
bei Aufruffehlern. Ein Verzeichnis am Ziel und ein Ziel eines anderen
Benutzers meldet auch --check mit 1: Daran scheiterte der Lauf, bevor er
lädt.

K_PLAYBOOK_RELEASE_SOURCE gilt auch hier: off lädt nichts, eine Basis-URL
ersetzt die Quelle (<basis>/git-surgeon/<tag>/<asset>).
`, program.GitSurgeonVersion, program.GitSurgeonSkillCommand())
}
