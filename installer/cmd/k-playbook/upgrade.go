package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/guiproc"
	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/procgroup"
	"github.com/kascada/k-playbook/installer/internal/program"
	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/kascada/k-playbook/installer/internal/release"
	"github.com/kascada/k-playbook/installer/internal/version"
)

// k-playbook upgrade — der eine Nachzug für Kephalaion, Programm, Projekt und
// git-surgeon, den /k-upgrade aufruft.
//
// Schritte mit unabhängigen Meldungen; nach Kephalaion laufen zusätzlich die
// Assistenten-Upgrades (upgrade_assistants.go) ausschließlich im äußeren Lauf:
//
// (0) Kephalaion — zuerst, weil k-playbook von Kephalaion abhängt und nicht
// umgekehrt: neue k-playbook-Releases setzen neue Kephalaion-Fähigkeiten
// voraus, Projektschritt und /k-upgrade brauchen den Node, und ein Neustart
// des Nodes ist so am Anfang erledigt und von Kephalaion selbst geprüft. Fehlt
// kephalaion, lädt der Schritt das install.sh des neuesten Kephalaion-Releases
// und führt es aus (program.InstallKephalaion). Liegt es da, ruft der Schritt
// `kephalaion upgrade --auto --json` auf und meldet allein nach dessen Antwort; ob ein Upgrade gefahrlos
// ist (Hub, globale Installation, dev build, zu alter Hub, DevContainer),
// entscheidet Kephalaion. Kennt das Binary --auto nicht (Exit 2), meldet der
// Schritt den Report von `upgrade --check --json`. Bei `upgraded` oder einem
// Neustart des Nodes verlangt der Lauf den Neustart der Sitzung. Der Schritt
// läuft im aufrufenden Prozess, vor Schritt (1); das neue Programm nach einem
// Binärwechsel fasst Kephalaion nicht noch einmal an.
//
// (1) das Programm — der Vergleich der eigenen Version mit dem neuesten
// Release-Tag auf GitHub (program.CheckStatus) und — nur bei „älter" — das
// Release-Binary dieses Tags, geprüft gegen die SHA256SUMS des Tags
// (program.Install über release.Install). Nie „ungleich", sonst stufte ein
// Build über dem neuesten Tag sich herab. Ohne eigene Version wird der Tag
// nicht abgerufen; ist er unbekannt (ohne Netz, ohne veröffentlichtes Release,
// Zeitüberschreitung), sagt die Meldung das, und das Projekt wird trotzdem
// nachgezogen.
//
// (2) das Projekt — ApplyAssistantSetup, also Einordnen von
// CLAUDE.md/AGENTS.md, Anstoß anlegen oder anhängen, Verlinkung und die
// fehlenden Felder des Blocks maintenance; danach immer die
// MCP-Einträge
// (project.RepairMCPReport im Umfang des Starts,
// MCPWriteUnversioned), danach die Berechtigungen der Clients für
// GitHub (project.ApplyGitHubPermissions, Task 190): in einem Projekt mit
// Dienst die eigenen Einträge in .claude/settings.local.json und
// .opencode/opencode.jsonc, ohne Dienst ihr Entfernen; Widersprüche des
// Projekts werden mit Vorschlag gemeldet.
// Am Ende der Hinweis auf den Neustart der Sitzung, wenn das Binary
// gewechselt hat — der MCP-Server der Sitzung behält das alte Programm — und
// ein eigener, wenn Kephalaion aktualisiert oder sein Node neu gestartet
// wurde.
// Hat das Binary gewechselt, lädt der Lauf davor die MCP-Server eines
// laufenden OpenCode-2-Dienstes neu (reloadOpenCode, Task 165): erst
// `opencode service status`, und nur nach einer URL `opencode reload`. Nach
// einem erfolgreichen Reload bezieht sich der Neustart-Hinweis ausdrücklich
// auf Claude Code.
//
// (3) git-surgeon — program.EnsureGitSurgeon: die im Programm
// festgeschriebene Version nach ~/.local/bin/git-surgeon und der Skill von
// git-surgeon für die Assistenten (Task 212). Der Schritt gehört wie (2) zu
// dem Teil, den das neue Programm ausführt, und läuft deshalb auch unter
// `--project-only`: Die feste Version steht im Binary, und liefe der Schritt
// im alten Prozess, hinkte sie immer einen Lauf hinterher. Er braucht das
// Projekt nicht, steht aber hinter (2), damit ein langsamer Download den
// Nachzug des Projekts nicht aufhält. Scheitert er, ist das eine Meldung mit
// Grund und kein Abbruch.
//
// Hat Schritt (1) das Binary ersetzt, führt dieser — noch alte — Prozess
// die Schritte (2) und (3) nicht selbst aus: er hätte alte Vorlagen, alte
// Erkennung und die alte feste Version von git-surgeon.
// Er startet dafür das neu installierte Programm mit `upgrade --project-only`
// (reexecProjectStep). Die Oberfläche braucht das nicht, weil sie neu startet;
// upgrade hat keinen Neustart.
//
// `--check` schreibt nichts: es meldet den Kephalaion-Stand (nur
// `upgrade --check --json`, nie --auto), den Programm-Stand gegenüber dem
// neuesten Release-Tag
// — der Tag ist auch hier bekannt — und baut die Projektprüfung aus den
// Check-Funktionen — es meldet, was ein Lauf täte, auch die MCP-Einträge, die
// ein Lauf in einer nicht von git erfassten Datei ergänzte
// (project.PlanMCPRepair, dieselbe Messung der Versionierung wie beim
// Schreiben), und die Berechtigungen der Clients für GitHub. Für git-surgeon
// meldet es die Vorschau des Schritts, ohne zu laden.
//
// Hinweis auf /k-upgrade: Hat ein Lauf das Binary ersetzt, sagt die letzte
// Zeile, dass /k-upgrade in einer Sitzung die Umstellungen nachzieht, die eine
// Beurteilung brauchen. `--check` sagt in einer eigenen Vorschauzeile, dass
// ein Lauf Neues holt. Beide entfallen, wenn
// K_PLAYBOOK_VIA_COMMAND=1 gesetzt ist: so ruft /k-upgrade selbst das
// Programm auf (Hülle und Ersatzaufruf in der Shell), und dort stünde der
// Hinweis mitten im Command. Eine Variable statt eines Schalters, weil ein
// altes Binary einen unbekannten Schalter abweist und damit die Einbettung
// der Hülle scheitern ließe; die Variable übergeht es. Der Hinweis kommt nur
// vom aufrufenden Prozess, nie von `--project-only`.

// upgradeSchemaVersion ist die Fassung der JSON-Antwort. Fassung 2 (Task 149):
// program.status trägt latest statt clone (dazu latestError),
// program.versionChanged und program.mcpRepaired entfallen, project trägt
// mcpRepairedPortable und mcpMessage. Fassung 3 (Task 156): program.update,
// program.pulled, program.pullOutput und program.remoteSwitched entfallen.
// Fassung 4 (Task 192): project.mcpRepairedPortable entfällt.
//
// Der Schlüssel gitSurgeon (Task 212) kommt hinzu, ohne dass die Fassung
// steigt. Gestiegen ist sie bisher nur, wenn ein Feld entfiel oder seine Form
// änderte — wenn also ein Leser der alten Fassung etwas Falsches läse. Hier
// kommt nur etwas dazu: Ein Leser, der den Schlüssel nicht kennt, übergeht
// ihn, und kein vorhandenes Feld ändert Namen, Form oder Bedeutung. Das gilt
// auch für den einen Leser im Programm selbst: Ein altes Elternteil liest die
// Antwort seines neuen Kinds (`upgrade --project-only --json`) in seine
// eigene Struktur, prüft die Fassung nicht und lässt gitSurgeon weg; die
// Zeilen des Schritts erreichen es trotzdem über messages. Mit einer neuen
// Fassung wäre für diesen Vertrag nichts gewonnen.
const upgradeSchemaVersion = "4"

// viaCommandEnv ist die Umgebungsvariable, die Hülle und Ersatzaufruf von
// /k-upgrade auf 1 setzen.
const viaCommandEnv = "K_PLAYBOOK_VIA_COMMAND"

// Austauschbar, damit die Abfolge ohne Netz und echtes Binary prüfbar ist: die
// Installation des Release-Binaries und der Aufruf des neu installierten
// Programms.
var (
	upgradeInstall = program.Install
	upgradeReexec  = reexecProjectStep
	// Der Schritt git-surgeon ist gitSurgeonEnsure (gitsurgeon.go), dieselbe
	// Funktion wie im Subkommando `k-playbook git-surgeon`.
	// upgradeViaCommand sagt, ob /k-upgrade den Lauf ausführt; die eine
	// Stelle, an der K_PLAYBOOK_VIA_COMMAND gelesen wird.
	upgradeViaCommand = func() bool { return os.Getenv(viaCommandEnv) == "1" }
	// Die Suche nach kephalaion, seine Installation und die Aufrufe von
	// kephalaion upgrade --auto bzw. --check.
	upgradeFindKephalaion    = kephalaion.FindBinary
	upgradeInstallKephalaion = program.InstallKephalaion
	upgradeAutoKephalaion    = program.KephalaionAutoUpgrade
	upgradeCheckKephalaion   = program.KephalaionCheckUpgrade
)

// upgradeOptions sind die Schalter des Aufrufs.
type upgradeOptions struct {
	check  bool
	asJSON bool
	// projectOnly: nur die Schritte (2) und (3) — der Aufruf, mit dem ein
	// alter Prozess das neu installierte Programm für Projekt und git-surgeon
	// arbeiten lässt.
	projectOnly bool
}

// upgradeReport ist die Antwort, als JSON oder — Zeile für Zeile aus Messages
// — als Klartext.
type upgradeReport struct {
	SchemaVersion string `json:"schemaVersion"`
	Check         bool   `json:"check"`
	// Program ist Schritt (1); fehlt bei --project-only.
	Program *upgradeProgramReport `json:"program,omitempty"`
	// Kephalaion ist der erste Schritt, vor (1); fehlt bei --project-only.
	Kephalaion *upgradeKephalaionReport `json:"kephalaion,omitempty"`
	// Project ist Schritt (2): upgradeProjectReport, oder — nach einem
	// Binärwechsel — die Antwort des neuen Programms, so wie sie kam.
	Project any `json:"project,omitempty"`
	// GitSurgeon ist Schritt (3): program.GitSurgeonReport, oder — nach einem
	// Binärwechsel — der Bericht des neuen Programms, so wie er kam. Fehlt,
	// wenn das neu installierte Programm den Schritt noch nicht kennt.
	GitSurgeon any `json:"gitSurgeon,omitempty"`
	// OpenCode ist das Neuladen des OpenCode-2-Dienstes nach einem
	// Binärwechsel (upgrade_opencode.go); fehlt ohne Binärwechsel, bei
	// --check und --project-only und ohne opencode im PATH.
	OpenCode    *upgradeOpenCodeReport  `json:"openCode,omitempty"`
	OpenCodeCLI *assistantUpgradeReport `json:"openCodeCLI,omitempty"`
	ClaudeCode  *assistantUpgradeReport `json:"claudeCode,omitempty"`
	// RestartRequired: das Binary hat gewechselt, oder Kephalaion wurde
	// aktualisiert bzw. sein Node neu gestartet — die Sitzung muss neu
	// gestartet werden.
	RestartRequired bool `json:"restartRequired"`
	// Messages sind die Meldungen je Schritt, in der Reihenfolge des Laufs.
	Messages []string `json:"messages"`
}

func (r *upgradeReport) say(format string, args ...any) {
	r.Messages = append(r.Messages, fmt.Sprintf(format, args...))
}

// upgradeProgramReport ist Schritt (1).
type upgradeProgramReport struct {
	// Status vergleicht das laufende Programm mit dem neuesten Release-Tag.
	Status *program.Status `json:"status,omitempty"`
	// Installed: das Release-Binary des neuesten Tags hat das Binary ersetzt.
	Installed     bool   `json:"installed,omitempty"`
	InstallOutput string `json:"installOutput,omitempty"`
	// Error nennt, was in diesem Schritt scheiterte; die weiteren Schritte
	// laufen trotzdem.
	Error string `json:"error,omitempty"`

	// fetchesNew (nur --check): das laufende Programm ist älter als der
	// neueste Release-Tag und installierbar — ein Lauf holt Neues.
	fetchesNew bool
}

// upgradeKephalaionReport ist der Schritt Kephalaion.
type upgradeKephalaionReport struct {
	// Present: kephalaion liegt im PATH — vorher oder nach der Installation.
	Present bool   `json:"present"`
	Path    string `json:"path,omitempty"`
	// Installed: das install.sh von Kephalaion ist gelaufen (nicht bei
	// --check).
	Installed bool   `json:"installed,omitempty"`
	Output    string `json:"output,omitempty"`
	// Auto ist die Antwort von `kephalaion upgrade --auto --json`.
	Auto *program.KephalaionAuto `json:"auto,omitempty"`
	// AutoUnsupported: das installierte kephalaion kennt --auto noch nicht
	// (Exit 2); Check ist dann der Report von --check.
	AutoUnsupported bool `json:"autoUnsupported,omitempty"`
	// Check ist der Report von `kephalaion upgrade --check --json` — bei
	// --check und wo --auto fehlt.
	Check *program.KephalaionCheck `json:"check,omitempty"`
	// OutcomeUnknown: der Aufruf wurde nach Fristablauf beendet; was er
	// getan hat, ist offen.
	OutcomeUnknown bool `json:"outcomeUnknown,omitempty"`
	// RestartRequired: Kephalaion wurde aktualisiert oder der Node neu
	// gestartet.
	RestartRequired bool   `json:"restartRequired,omitempty"`
	Error           string `json:"error,omitempty"`
}

// upgradeProjectReport ist Schritt (2).
type upgradeProjectReport struct {
	Root project.RootInstructionsState `json:"root"`
	// Setup ist das Ergebnis von ApplyAssistantSetup (nicht bei --check).
	Setup *project.AssistantSetup `json:"setup,omitempty"`
	// Links ist die Bilanz der Verlinkung: bei --check, was ein Lauf täte,
	// sonst, was er getan hat.
	Links project.LinkChanges `json:"links"`
	// LinksCreated: die Verlinkung stand vorher gar nicht und steht jetzt.
	LinksCreated bool `json:"linksCreated,omitempty"`
	// MCPRepaired nennt die MCP-Dateien, die dieser Schritt geschrieben hat.
	// MCPMessage sagt, was an der Reparatur nicht gelang.
	MCPRepaired []string `json:"mcpRepaired,omitempty"`
	MCPMessage  string   `json:"mcpMessage,omitempty"`
	// GitHubPermissions sind die Meldungen zu den Berechtigungen der Clients
	// für GitHub (Task 190): was geschrieben, entfernt oder aus git
	// ausgenommen wurde, was unberührt bleibt, und jeder Widerspruch des
	// Projekts mit Vorschlag.
	GitHubPermissions []string `json:"githubPermissions,omitempty"`
	// GitHubPermissionsError meldet nur Fehler beim Ausführen der
	// Berechtigungsreparatur, unabhängig von Error und Changed.
	GitHubPermissionsError string `json:"githubPermissionsError,omitempty"`
	// Pending nennt bei --check, was ein Lauf an AGENTS.md, CLAUDE.md, am
	// Block maintenance, an Verlinkung, MCP-Einträgen und den Berechtigungen
	// der Clients für GitHub täte.
	Pending []string `json:"pending,omitempty"`
	// Changed: der Lauf hat etwas geschrieben.
	Changed bool   `json:"changed"`
	Error   string `json:"error,omitempty"`
}

func runUpgrade(args []string) error {
	options := upgradeOptions{}
	for _, arg := range args {
		switch arg {
		case "--check":
			options.check = true
		case "--json":
			options.asJSON = true
		case "--project-only":
			options.projectOnly = true
		case "-h", "--help", "help":
			printUpgradeUsage(os.Stdout)
			return nil
		default:
			return fmt.Errorf("unbekannte Option %s — erwartet wird upgrade [--check] [--json] oder upgrade --project-only [--json]", arg)
		}
	}
	if options.check && options.projectOnly {
		return errors.New("--check und --project-only schließen sich aus")
	}

	environment := project.Detect()
	if !environment.Installed {
		return fmt.Errorf("keine %s gefunden — gesucht ab %s aufwärts",
			project.ConfigFileName, project.DisplayPath(environment.SearchedFrom))
	}

	// Ein SIGINT oder SIGTERM beendet erst die Prozessgruppe eines laufenden
	// install.sh von Kephalaion und dann das Programm; ohne laufende Gruppe
	// endet das Programm sofort, wie ohne Handler (Task 152).
	ctx, stop := procgroup.NotifyContext(context.Background())
	defer stop()
	report := upgrade(ctx, environment, options, os.Stdout)
	if options.asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	return nil
}

// upgrade führt den Lauf aus und schreibt im Klartextmodus jede Meldung sofort
// nach out — so steht Schritt (1) schon da, bevor das neue Programm für Schritt
// (2) seine eigenen Zeilen schreibt. Im JSON-Modus sammelt der Bericht alles
// und wird am Ende ausgegeben.
func upgrade(ctx context.Context, environment project.Environment, options upgradeOptions, out io.Writer) upgradeReport {
	report := upgradeReport{SchemaVersion: upgradeSchemaVersion, Check: options.check, Messages: []string{}}
	emit := func(lines []string) {
		if options.asJSON {
			return
		}
		for _, line := range lines {
			fmt.Fprintln(out, line)
		}
	}

	// gitSurgeon ist Schritt (3) in diesem Prozess: der Lauf oder, mit check,
	// seine Vorschau. Die Zeilen stehen im Bericht unter gitSurgeon und
	// zusätzlich in messages — so kommen sie auch bei einem alten Elternteil
	// an, das den Schlüssel nicht kennt.
	gitSurgeon := func(check bool) {
		result := gitSurgeonEnsure(ctx, check)
		report.GitSurgeon = &result
		report.Messages = append(report.Messages, result.Lines()...)
		emit(result.Lines())
	}

	if options.projectOnly {
		result := upgradeProject(environment.ProjectDir)
		report.Project = &result
		report.Messages = append(report.Messages, result.messages()...)
		emit(result.messages())
		gitSurgeon(false)
		return report
	}

	if options.check {
		kephalaionReport, lines := checkUpgradeKephalaion()
		report.Kephalaion = &kephalaionReport
		report.Messages = append(report.Messages, lines...)
		emit(lines)

		programReport, lines := checkUpgradeProgram(ctx)
		report.Program = &programReport
		report.Messages = append(report.Messages, lines...)
		emit(lines)

		result := checkUpgradeProject(environment.ProjectDir)
		report.Project = &result
		report.Messages = append(report.Messages, result.messages()...)
		emit(result.messages())
		gitSurgeon(true)

		if programReport.fetchesNew && !upgradeViaCommand() {
			line := "Ein Lauf holt Neues; bringt er eine neue Version, zieht danach /k-upgrade in einer Sitzung des Assistenten die Umstellungen nach, die eine Beurteilung brauchen."
			report.Messages = append(report.Messages, line)
			emit([]string{line})
		}
		return report
	}

	// Kephalaion zuerst: k-playbook hängt von Kephalaion ab, nicht umgekehrt,
	// und Programm- wie Projektschritt brauchen den Node. Ein Neustart des
	// Nodes ist so am Anfang erledigt und von --auto selbst geprüft.
	kephalaionReport, lines := upgradeKephalaion(ctx)
	report.Kephalaion = &kephalaionReport
	report.Messages = append(report.Messages, lines...)
	emit(lines)

	// Nur im äußeren Lauf, vor einem möglichen Binary-Wechsel; Fehler bleiben lokal.
	openCodeCLI, lines := assistantUpgradeOpenCode(ctx)
	report.OpenCodeCLI = &openCodeCLI
	report.Messages = append(report.Messages, lines...)
	emit(lines)
	claudeCode, lines := assistantUpgradeClaude(ctx)
	report.ClaudeCode = &claudeCode
	report.Messages = append(report.Messages, lines...)
	emit(lines)

	programReport, lines, target := upgradeProgram(ctx)
	report.Program = &programReport
	report.Messages = append(report.Messages, lines...)
	emit(lines)

	if programReport.Installed && target != "" {
		// Das neue Programm zieht das Projekt nach — mit seinen Vorlagen und
		// seiner Erkennung, nicht mit denen dieses Prozesses. Die MCP-Einträge
		// repariert es dabei selbst, und es richtet git-surgeon in seiner
		// festen Version ein.
		child, err := upgradeReexec(target, environment.ProjectDir, options.asJSON, out)
		report.Project = child.Project
		report.GitSurgeon = child.GitSurgeon
		lines := child.Messages
		if err != nil {
			lines = append(lines, "Projekt: das neue Programm konnte das Projekt nicht nachziehen — "+err.Error()+
				". Nachholen: "+target+" upgrade.")
			emit(lines[len(lines)-1:])
		}
		report.Messages = append(report.Messages, lines...)
	} else {
		result := upgradeProject(environment.ProjectDir)
		report.Project = &result
		report.Messages = append(report.Messages, result.messages()...)
		emit(result.messages())
		gitSurgeon(false)
	}

	if programReport.Installed {
		// Der OpenCode-2-Dienst hält das alte Programm in seinen MCP-Servern;
		// ein laufender Dienst wird neu geladen, ein gestoppter nie gestartet.
		openCode, lines := reloadOpenCode(ctx)
		report.OpenCode = openCode
		report.Messages = append(report.Messages, lines...)
		emit(lines)

		// restartRequired bleibt true: upgrade weiß nicht, welcher Client
		// fragt, und in Claude Code behält die Sitzung das alte Programm.
		report.RestartRequired = true
		line := "Das Programm hat gewechselt: die Sitzung neu starten — der MCP-Server der Sitzung behält das alte Programm, bis der Assistent ihn neu startet."
		if openCode != nil && openCode.Reloaded {
			line = "Das Programm hat gewechselt: in Claude Code die Sitzung neu starten bzw. /mcp — der MCP-Server der Sitzung behält das alte Programm, bis der Assistent ihn neu startet."
		}
		report.Messages = append(report.Messages, line)
		emit([]string{line})
	}
	if kephalaionReport.RestartRequired {
		report.RestartRequired = true
		line := "Kephalaion wurde aktualisiert oder sein Node neu gestartet: die Sitzung neu starten. Auch andere offene Sitzungen an diesem Node können ihre Verbindung zu Kephalaion verloren haben."
		report.Messages = append(report.Messages, line)
		emit([]string{line})
	}
	if programReport.Installed && !upgradeViaCommand() {
		session := "in einer Sitzung"
		if report.RestartRequired {
			session = "in einer neuen Sitzung"
		}
		line := "Neue Version geholt: die Umstellungen, die eine Beurteilung brauchen, zieht /k-upgrade nach — " + session + " des Assistenten aufrufen."
		report.Messages = append(report.Messages, line)
		emit([]string{line})
	}
	return report
}

// upgradeProgram ist Schritt (1): der Vergleich mit dem neuesten Release-Tag
// und — nur bei „älter" — das Binary. Das dritte Ergebnis ist das
// Installationsziel, wenn das Binary gewechselt hat; damit läuft Schritt (2) im
// neuen Programm.
//
// Scheitert Download oder Install, ist das eine eigene Meldung mit dem Weg im
// Terminal und kein Abbruch: Das Projekt wird trotzdem nachgezogen.
func upgradeProgram(ctx context.Context) (upgradeProgramReport, []string, string) {
	report := upgradeProgramReport{}
	lines := []string{}
	running := guiproc.OwnVersion()

	status := program.CheckStatus(ctx, running, program.Fresh)
	report.Status = status
	lines = append(lines, releaseSourceLines()...)
	switch {
	case !version.Valid(running):
		lines = append(lines, "Programm: dieses Programm trägt keine Version (ohne Build-Flags gebaut); installiert wird nicht.")
	case status.Latest == "":
		lines = append(lines, "Programm-Stand: der neueste Release-Tag ist unbekannt — "+status.LatestError+
			". Verglichen und installiert wird nicht; das Projekt wird mit dem laufenden Programm nachgezogen.")
	case !status.Outdated:
		lines = append(lines, fmt.Sprintf("Programm-Stand: nichts zu tun — laufend %s, neuestes Release %s (%s).",
			displayVersion(status.Running), displayVersion(status.Latest), status.Order))
	case !status.Installable:
		report.Error = status.Hint
		lines = append(lines, "Programm: "+status.Hint)
	default:
		result, err := upgradeInstall(ctx, status.Latest)
		report.InstallOutput = result.Output
		if err != nil {
			report.Error = err.Error()
			// Der Ausweg ist hier nicht `k-playbook upgrade` — das ist eben
			// gescheitert —, sondern die Erstinstallation.
			lines = append(lines, "Programm nicht aktualisiert — Download/Install nicht möglich: "+strings.TrimSuffix(err.Error(), ".")+
				". Das Projekt wird mit dem laufenden Programm nachgezogen. Nachholen im Terminal: "+project.FirstInstallCommand)
			if result.Output != "" {
				lines = append(lines, indent(result.Output))
			}
			break
		}
		if result.Installed {
			report.Installed = true
			lines = append(lines, fmt.Sprintf("Programm: %s installiert nach %s (vorher lief %s).",
				displayVersion(result.Expected), result.Target, displayVersion(running)))
			if result.Output != "" {
				lines = append(lines, indent(result.Output))
			}
			return report, lines, result.Target
		}
		lines = append(lines, fmt.Sprintf("Programm: am Installationsziel %s liegt schon %s; dieses Programm (%s) lief von woanders. Der nächste Aufruf nimmt das installierte.",
			result.Target, displayVersion(result.Expected), displayVersion(running)))
	}
	return report, lines, ""
}

// releaseSourceLines nennt eine ersetzte oder abgeschaltete Release-Quelle
// (K_PLAYBOOK_RELEASE_SOURCE). Die Variable ist die Testnaht des Pakets
// release und wirkt auch im ausgelieferten Programm; wer sie gesetzt hat,
// liest hier, dass nicht GitHub gefragt wurde. Im Normalfall keine Zeile.
func releaseSourceLines() []string {
	if note := release.CurrentSource().Note(); note != "" {
		return []string{"Programm: " + note + "."}
	}
	return nil
}

// checkUpgradeProgram meldet den Programm-Stand ohne zu schreiben: der
// Vergleich der laufenden Version mit dem neuesten Release-Tag.
func checkUpgradeProgram(ctx context.Context) (upgradeProgramReport, []string) {
	report := upgradeProgramReport{}
	lines := []string{}

	running := guiproc.OwnVersion()
	status := program.CheckStatus(ctx, running, program.Fresh)
	report.Status = status
	lines = append(lines, releaseSourceLines()...)
	switch {
	case !version.Valid(running):
		lines = append(lines, "Programm-Stand: dieses Programm trägt keine Version (ohne Build-Flags gebaut); ein Lauf installierte nicht.")
	case status.Latest == "":
		lines = append(lines, "Programm-Stand: der neueste Release-Tag ist unbekannt — "+status.LatestError+
			"; ein Lauf vergliche und installierte nicht.")
	case !status.Outdated:
		lines = append(lines, fmt.Sprintf("Programm-Stand: nichts zu tun — laufend %s, neuestes Release %s (%s).",
			displayVersion(status.Running), displayVersion(status.Latest), status.Order))
	case !status.Installable:
		lines = append(lines, "Programm-Stand: älter als das neueste Release ("+displayVersion(status.Latest)+"), aber "+status.Hint)
	default:
		report.fetchesNew = true
		lines = append(lines, fmt.Sprintf("Programm-Stand: %s ist älter als das neueste Release (%s); ein Lauf installierte das Programm nach %s, danach wäre die Sitzung neu zu starten.",
			displayVersion(status.Running), displayVersion(status.Latest), status.Target))
	}
	return report, lines
}

// upgradeKephalaion ist der Schritt Kephalaion, drei Wege:
//
//  1. kephalaion fehlt: das install.sh des neuesten Kephalaion-Releases
//     (program.InstallKephalaion); danach kein --auto.
//  2. kephalaion da: `kephalaion upgrade --auto --json`; je outcome eine
//     Meldung. Was gefahrlos ist, entscheidet Kephalaion, nicht k-playbook.
//  3. kephalaion kennt --auto nicht (Exit 2): `upgrade --check --json` und
//     die Meldung, ob ein neueres Release da ist.
//
// Keiner hält den Lauf auf.
func upgradeKephalaion(ctx context.Context) (upgradeKephalaionReport, []string) {
	path, ok := upgradeFindKephalaion()
	if !ok {
		return installKephalaion(ctx)
	}

	report := upgradeKephalaionReport{Present: true, Path: path}
	auto, err := upgradeAutoKephalaion(path)
	if errors.Is(err, program.ErrKephalaionAutoUnsupported) {
		report.AutoUnsupported = true
		check, lines := checkKephalaionRelease(path, &report)
		report.Check = check
		if check != nil {
			lines = describeKephalaionWithoutAuto(*check)
		}
		return report, lines
	}
	if err != nil {
		return report, kephalaionCallFailed(&report, err)
	}
	report.Auto = &auto
	report.RestartRequired = auto.Outcome == program.KephalaionUpgraded || auto.NodeRestarted()
	return report, describeKephalaionAuto(auto)
}

// installKephalaion ist Weg 1: das install.sh des neuesten
// Kephalaion-Releases. Scheitert es, nennt die Meldung die Installation von
// Hand (kephalaion.InstallCommand) — dasselbe Skript ohne k-playbook.
func installKephalaion(ctx context.Context) (upgradeKephalaionReport, []string) {
	report := upgradeKephalaionReport{}
	result, err := upgradeInstallKephalaion(ctx)
	report.Path, report.Installed, report.Output = result.Path, result.Installed, result.Output
	report.Present = result.Path != ""
	switch {
	case err != nil:
		report.Error = err.Error()
		lines := []string{"Kephalaion: nicht installiert — " + strings.TrimSuffix(err.Error(), ".") +
			". Nachholen im Terminal: " + kephalaion.InstallCommand}
		if result.Output != "" {
			lines = append(lines, indent(result.Output))
		}
		return report, lines
	case result.Installed:
		lines := []string{"Kephalaion: installiert nach " + result.Path + "."}
		if result.Output != "" {
			lines = append(lines, indent(result.Output))
		}
		return report, lines
	}
	return report, []string{"Kephalaion: vorhanden (" + result.Path + ")."}
}

// checkUpgradeKephalaion meldet, was ein Lauf versuchen würde, ohne etwas zu
// ändern: fehlt kephalaion, die Installation; sonst der Report von
// `upgrade --check --json`. --auto ruft es nie auf.
func checkUpgradeKephalaion() (upgradeKephalaionReport, []string) {
	path, ok := upgradeFindKephalaion()
	if !ok {
		return upgradeKephalaionReport{}, []string{"Kephalaion: fehlt im PATH; ein Lauf installiert es über das install.sh des neuesten Kephalaion-Releases (von Hand: " +
			kephalaion.InstallCommand + ")."}
	}
	report := upgradeKephalaionReport{Present: true, Path: path}
	check, lines := checkKephalaionRelease(path, &report)
	report.Check = check
	if check == nil {
		return report, lines
	}
	switch {
	case check.State != "ok":
		return report, describeKephalaionCheckFailed(*check)
	case check.DevBuild:
		return report, []string{"Kephalaion: " + check.Version + " ist ein selbst gebautes Binary; ein Lauf ruft kephalaion upgrade --auto auf, das es nicht ersetzt."}
	case check.UpdateAvailable:
		line := "Kephalaion: " + check.Version + " installiert, " + check.Latest + " verfügbar"
		if check.Hint != "" {
			line += " — " + check.Hint
		}
		return report, []string{line + "; ein Lauf ruft kephalaion upgrade --auto auf, ob es aktualisiert, entscheidet Kephalaion."}
	}
	return report, []string{"Kephalaion: " + check.Version + " ist aktuell."}
}

// checkKephalaionRelease ruft `upgrade --check --json` auf. Ohne Report
// kommen die Zeilen zum Fehlschlag zurück, und report trägt den Fehler.
func checkKephalaionRelease(path string, report *upgradeKephalaionReport) (*program.KephalaionCheck, []string) {
	check, err := upgradeCheckKephalaion(path)
	if err != nil {
		return nil, kephalaionCallFailed(report, err)
	}
	return &check, nil
}

// kephalaionNextStep ist der Prüfschritt von Hand nach einem Aufruf ohne
// verwertbare Antwort.
const kephalaionNextStep = "Nächster Schritt: kephalaion status, dann kephalaion upgrade --check von Hand."

// kephalaionCallFailed meldet einen Aufruf ohne verwertbare Antwort: kein
// JSON, nicht startbar oder nach Fristablauf beendet. Kein Abbruch.
func kephalaionCallFailed(report *upgradeKephalaionReport, err error) []string {
	report.Error = err.Error()
	var unknown *program.KephalaionUnknownOutcomeError
	if errors.As(err, &unknown) {
		report.OutcomeUnknown = true
		return []string{"Kephalaion: " + strings.TrimSuffix(err.Error(), ".") +
			". Prüfen: kephalaion status — wurde der Node neu gestartet, die Sitzung neu starten."}
	}
	return []string{"Kephalaion: " + strings.TrimSuffix(err.Error(), ".") + ". " + kephalaionNextStep}
}

// describeKephalaionAuto formuliert die Antwort von --auto.
func describeKephalaionAuto(auto program.KephalaionAuto) []string {
	lines := []string{}
	switch auto.Outcome {
	case program.KephalaionUpgraded:
		line := "Kephalaion: von " + auto.From + " auf " + auto.To + " aktualisiert"
		if auto.Restarted {
			line += ", Dienst neu gestartet"
		}
		lines = append(lines, line+".")
	case program.KephalaionCurrent:
		version := auto.From
		if version == "" && auto.Check != nil {
			version = auto.Check.Version
		}
		lines = append(lines, "Kephalaion: "+displayVersion(version)+" ist aktuell.")
	case program.KephalaionSkipped:
		line := "Kephalaion: "
		if auto.To != "" {
			line += auto.To + " verfügbar, "
		}
		line += "nicht automatisch aktualisiert (" + auto.Reason + ")"
		if auto.Hint != "" {
			line += " — " + auto.Hint
		}
		lines = append(lines, strings.TrimSuffix(line, ".")+".")
	case program.KephalaionFailed:
		line := "Kephalaion: Upgrade gescheitert (" + auto.Reason + ")"
		if auto.Error != "" {
			line += " — " + auto.Error
		}
		lines = append(lines, strings.TrimSuffix(line, ".")+".")
		if auto.Reason == program.KephalaionReasonRestart {
			switch {
			case auto.RolledBack != nil && *auto.RolledBack:
				lines = append(lines, "  Der Node wurde neu gestartet; das alte Binary ist zurück und läuft wieder.")
			default:
				lines = append(lines, "  Der Node wurde neu gestartet; das alte Binary ist nicht zurückgesetzt.")
			}
		}
		if auto.Hint != "" {
			lines = append(lines, "  "+auto.Hint)
		}
	default:
		lines = append(lines, "Kephalaion: unbekannter Ausgang „"+auto.Outcome+"“ von kephalaion upgrade --auto. "+kephalaionNextStep)
	}
	for _, warning := range auto.Warnings {
		lines = append(lines, "  "+warning)
	}
	return lines
}

// describeKephalaionWithoutAuto ist Weg 3: der Report von --check eines
// kephalaion, das --auto noch nicht kennt.
func describeKephalaionWithoutAuto(check program.KephalaionCheck) []string {
	switch {
	case check.State != "ok":
		return describeKephalaionCheckFailed(check)
	case check.UpdateAvailable:
		line := "Kephalaion: " + check.Version + " installiert, " + check.Latest + " verfügbar"
		if check.Hint != "" {
			line += " — " + check.Hint
		}
		return []string{line + "; dieses Kephalaion aktualisiert sich noch nicht selbst über k-playbook."}
	case check.DevBuild:
		return []string{"Kephalaion: " + check.Version + " ist ein selbst gebautes Binary; k-playbook aktualisiert es nicht."}
	}
	return []string{"Kephalaion: " + check.Version + " ist aktuell."}
}

// describeKephalaionCheckFailed: --check hat geantwortet, die Frage an
// GitHub ist gescheitert.
func describeKephalaionCheckFailed(check program.KephalaionCheck) []string {
	reason := check.Error
	if reason == "" {
		reason = "state " + check.State
	}
	return []string{"Kephalaion: Prüfung auf ein neueres Release gescheitert — " + strings.TrimSuffix(reason, ".") + ". " + kephalaionNextStep}
}

// upgradeProject ist Schritt (2): derselbe Ablauf wie „Einrichten" in der
// Oberfläche, danach immer die MCP-Einträge und die Berechtigungen der
// Clients für GitHub.
//
// Die MCP-Reparatur läuft auch unter --project-only, immer im Umfang des
// Starts (MCPWriteUnversioned): Ein Lauf ergänzt einen fehlenden Eintrag bzw.
// eine fehlende Datei, wenn die Zieldatei nicht von git erfasst ist.
//
// Versteht das Programm die Fassung von K-PLAYBOOK.yaml nicht, schreibt der
// Schritt nichts und meldet das mit derselben Meldung wie das Briefing
// (project.AcceptedConfig); Error trägt sie, Setup bleibt leer.
func upgradeProject(projectDir string) upgradeProjectReport {
	report := upgradeProjectReport{}
	if err := project.AcceptedConfig(projectDir); err != nil {
		report.Root = project.CheckRootInstructions(projectDir)
		report.Error = err.Error()
		return report
	}
	before := project.CheckLinks(projectDir)
	pending := project.PendingLinkChanges(before)

	setup, err := project.ApplyAssistantSetup(projectDir)
	report.Setup = &setup
	report.Root = setup.Root
	report.Links = pending
	if err != nil {
		report.Error = err.Error()
	}
	// Ein Ziel, das es vorher gar nicht gab, zählt in der Bilanz nicht
	// (PendingLinkChanges); da ist keine Registrierung verändert, da ist eine
	// entstanden.
	report.LinksCreated = !project.LinksOK(before) && pending.Empty() && project.LinksOK(setup.Links)
	report.Changed = setup.RootCreated || setup.RootExtended ||
		setup.Instructions.Renamed || setup.Instructions.RemovedLink || !pending.Empty() || report.LinksCreated ||
		setup.Maintenance.Changed || setup.Readmes.Changed()

	repair := project.RepairMCPReport(projectDir, project.MCPWriteUnversioned)
	report.MCPRepaired, report.MCPMessage = repair.Repaired, repair.Message
	if len(repair.Repaired) > 0 {
		report.Changed = true
	}

	permissions := project.ApplyGitHubPermissions(projectDir)
	report.GitHubPermissions = permissions.Lines()
	report.GitHubPermissionsError = permissions.Error
	if len(permissions.Written)+len(permissions.Removed)+len(permissions.Excluded) > 0 {
		report.Changed = true
	}
	return report
}

// messages formuliert Schritt (2) als Zeilen.
func (r upgradeProjectReport) messages() []string {
	lines := []string{}
	if len(r.Pending) > 0 {
		for _, line := range r.Pending {
			lines = append(lines, "Projekt: "+line)
		}
		return lines
	}
	if r.Setup != nil {
		setup := r.Setup
		if detail := setup.Instructions.Detail; detail != "" && (setup.Instructions.Renamed || setup.Instructions.RemovedLink || setup.Instructions.Outcome == project.InstructionsConflict) {
			lines = append(lines, "Projekt: "+detail)
		}
		switch {
		case setup.RootCreated:
			lines = append(lines, "Projekt: "+project.RootInstructionsFile+" aus der Vorlage angelegt.")
		case setup.RootExtended:
			lines = append(lines, "Projekt: der Anstoß steht jetzt in "+project.RootInstructionsFile+".")
		}
		if note := project.DescribeMaintenanceBlock(setup.Maintenance, false); note != "" {
			lines = append(lines, "Projekt: "+note)
		}
	}
	switch {
	case !r.Links.Empty():
		lines = append(lines, "Projekt: Verlinkung nachgezogen — "+describeLinkCounts(r.Links)+".")
	case r.LinksCreated:
		lines = append(lines, "Projekt: Verlinkung eingerichtet.")
	}
	if len(r.MCPRepaired) > 0 {
		lines = append(lines, "Projekt: MCP-Registrierung nachgezogen: "+strings.Join(r.MCPRepaired, ", ")+". Der Assistent liest den Eintrag erst nach einem Neustart.")
	}
	if r.MCPMessage != "" {
		lines = append(lines, "Projekt: "+r.MCPMessage)
	}
	for _, line := range r.GitHubPermissions {
		lines = append(lines, "Projekt: "+line)
	}
	switch {
	case r.Error != "" && r.Setup == nil:
		// Abgelehnt, bevor etwas geschrieben wurde (AcceptedConfig).
		lines = append(lines, "Projekt: nicht nachgezogen — "+r.Error)
	case r.Error != "":
		lines = append(lines, "Projekt: nicht vollständig nachgezogen — "+r.Error)
	}
	if len(lines) == 0 {
		lines = append(lines, "Projekt: nichts zu tun.")
	}
	// Der README-Schritt steht immer da, als Hinweis: Er ist kein Teil von
	// „nichts zu tun“, und ein Fehler darin bricht den Lauf nicht ab.
	if r.Setup != nil {
		if note := project.DescribeSetupReadmes(r.Setup.Readmes); note != "" {
			lines = append(lines, "Projekt: "+note)
		}
	}
	return lines
}

// checkUpgradeProject meldet aus den Check-Funktionen, was ein Lauf am Projekt
// täte — kein Trockenlauf von ApplyAssistantSetup, den es nicht gibt. Die
// README unter keph:/docs/ übergeht es: fehlende und abweichende meldet
// /k-docs (k-playbook docs readme --check).
func checkUpgradeProject(projectDir string) upgradeProjectReport {
	report := upgradeProjectReport{}
	root := project.CheckRootInstructions(projectDir)
	report.Root = root
	// Wie der Lauf (upgradeProject): Bei einer Fassung, die das Programm
	// nicht versteht, schriebe er nichts.
	if err := project.AcceptedConfig(projectDir); err != nil {
		report.Pending = []string{"ein Lauf zöge nichts nach — " + err.Error()}
		return report
	}

	switch {
	case !root.Present:
		report.Pending = append(report.Pending, project.RootInstructionsFile+" fehlt; ein Lauf legte sie aus der Vorlage an, sofern die Einordnung von "+
			project.ClaudeInstructionsFile+"/"+project.RootInstructionsFile+" keinen Konflikt meldet.")
	case !root.HasMarker:
		report.Pending = append(report.Pending, "der Anstoß würde an "+project.RootInstructionsFile+" angehängt.")
	}
	if maintenance, err := project.PlanMaintenanceBlock(projectDir); err != nil {
		report.Pending = append(report.Pending, "der Block "+project.MaintenanceBlockName+" ist nicht prüfbar — "+err.Error())
	} else if note := project.DescribeMaintenanceBlock(maintenance, true); note != "" {
		report.Pending = append(report.Pending, note)
	}

	statuses := project.CheckLinks(projectDir)
	report.Links = project.PendingLinkChanges(statuses)
	for _, status := range statuses {
		if status.IsInclude && status.NeedsAction() {
			report.Pending = append(report.Pending, status.Path+" würde als Include-Datei mit "+project.ClaudeIncludeLine+
				" angelegt oder nachgezogen (heute: "+status.Detail+").")
		}
	}
	switch {
	case !report.Links.Empty():
		report.Pending = append(report.Pending, "Verlinkung würde nachgezogen — "+describeLinkCounts(report.Links)+".")
	case !project.LinksOK(statuses):
		report.Pending = append(report.Pending, "Verlinkung würde eingerichtet.")
	}
	for _, path := range project.PlanMCPRepair(projectDir, project.MCPWriteUnversioned) {
		report.Pending = append(report.Pending, "MCP-Registrierung würde in "+path+" ergänzt (Eintrag oder Datei fehlt, die Datei ist nicht von git erfasst).")
	}
	permissions := project.CheckGitHubPermissions(projectDir)
	for _, status := range permissions.Statuses {
		switch {
		case status.State == project.GitHubPermissionsMissing:
			report.Pending = append(report.Pending, "GitHub-Berechtigungen für "+status.Assistant+" würden in "+status.Path+" eingetragen ("+status.Detail+").")
		case status.State == project.GitHubPermissionsStale:
			report.Pending = append(report.Pending, "GitHub-Berechtigungen von k-playbook würden aus "+status.Path+" entfernt: dem Projekt ist kein Dienst zugeordnet.")
		case status.Unexcluded:
			report.Pending = append(report.Pending, status.Path+" würde in .git/info/exclude eingetragen.")
		}
	}
	for _, conflict := range permissions.Conflicts {
		report.Pending = append(report.Pending, conflict.Sentence())
	}
	if len(report.Pending) == 0 {
		report.Pending = []string{"nichts zu tun."}
	}
	return report
}

// reexecResult ist, was das neu installierte Programm aus
// `upgrade --project-only` zurückgibt.
type reexecResult struct {
	// Project und GitSurgeon sind die Berichte des neuen Programms, so wie sie
	// kamen. GitSurgeon ist nil, wenn es den Schritt nicht kennt — oder im
	// Klartextmodus, wo seine Zeilen direkt nach out gingen.
	Project    any
	GitSurgeon any
	// Messages sind die Zeilen für den Bericht dieses Prozesses.
	Messages []string
}

// reexecProjectStep lässt das neu installierte Programm die Schritte (2) und
// (3) ausführen. Im Klartextmodus schreibt es direkt nach out; im JSON-Modus
// kommt seine Antwort zurück, so wie sie kam — ein neueres Programm darf mehr
// Felder kennen als dieses.
//
// Der Vertrag zwischen Eltern- und Kindprozess: die Argumente
// `upgrade --project-only [--json]` und in der Antwort die Schlüssel project,
// messages und — seit Task 212 — gitSurgeon. Ein Kind, das gitSurgeon nicht
// nennt, kennt den Schritt nicht; dieser Prozess holt ihn dann nicht nach,
// weil das installierte Programm maßgeblich ist und nicht das abgelöste.
func reexecProjectStep(target string, projectDir string, asJSON bool, out io.Writer) (reexecResult, error) {
	args := []string{"upgrade", "--project-only"}
	if asJSON {
		args = append(args, "--json")
	}
	cmd := exec.Command(target, args...)
	cmd.Dir = projectDir
	cmd.Env = withoutEnv(os.Environ(), guiproc.ServeEnv)
	cmd.Stderr = os.Stderr

	if !asJSON {
		// Die Zeilen des neuen Programms gehen direkt nach out; im Bericht
		// steht nur, wer sie geschrieben hat.
		cmd.Stdout = out
		if err := cmd.Run(); err != nil {
			return reexecResult{}, err
		}
		return reexecResult{
			Project:  map[string]string{"program": target},
			Messages: []string{"Projekt: nachgezogen vom neuen Programm " + target + "."},
		}, nil
	}

	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return reexecResult{}, err
	}
	var child upgradeReport
	if err := json.Unmarshal(stdout.Bytes(), &child); err != nil {
		return reexecResult{}, fmt.Errorf("Antwort des neuen Programms nicht lesbar: %w", err)
	}
	return reexecResult{Project: child.Project, GitSurgeon: child.GitSurgeon, Messages: child.Messages}, nil
}

func withoutEnv(environ []string, name string) []string {
	result := make([]string, 0, len(environ))
	for _, entry := range environ {
		if strings.HasPrefix(entry, name+"=") {
			continue
		}
		result = append(result, entry)
	}
	return result
}

func describeLinkCounts(changes project.LinkChanges) string {
	parts := []string{}
	for _, part := range []struct {
		names []string
		label string
	}{
		{changes.Added, "dazugekommen"},
		{changes.Removed, "entfernt"},
		{changes.Repointed, "auf eine andere Quelle umgesetzt"},
	} {
		if len(part.names) > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", len(part.names), part.label))
		}
	}
	return strings.Join(parts, ", ")
}

func displayVersion(version string) string {
	if version == "" {
		return "ohne Version"
	}
	return version
}

func indent(text string) string {
	return "  " + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n  ")
}

func printUpgradeUsage(out io.Writer) {
	fmt.Fprint(out, `k-playbook upgrade — Kephalaion und Programm aktualisieren, das Projekt nachziehen, git-surgeon einrichten

Aufruf:
  k-playbook upgrade [--check] [--json]

Vier Schritte, je Schritt eine Meldung, in dieser Reihenfolge:

  0. Kephalaion: zuerst, weil k-playbook von Kephalaion abhängt und die
     Schritte danach den Node brauchen. Liegt kein kephalaion im PATH, lädt
     der Schritt das install.sh des neuesten Kephalaion-Releases und führt
     es aus. Liegt
     es da, ruft der Schritt kephalaion upgrade --auto --json auf:
     Kephalaion aktualisiert sich selbst und startet seinen Node neu, wenn
     es das für gefahrlos hält; einen Hub, eine globale Installation, einen
     dev build oder einen Node vor einem zu alten Hub fasst es nicht an und
     nennt den Weg von Hand. Kennt das installierte kephalaion --auto noch
     nicht, meldet der Schritt nach kephalaion upgrade --check --json, ob ein
     neueres Release da ist. Scheitert der Schritt, eine Meldung, und die
     Schritte danach laufen trotzdem.
  1. Programm: der Vergleich der eigenen Version mit dem neuesten Release
     auf GitHub (die Weiterleitung von releases/latest, über HTTPS und
     anonym, immer frisch gefragt) und, nur wenn das laufende Programm
     älter ist, das Release-Binary dieses Tags: direkt von GitHub geladen,
     gegen die SHA256SUMS des Tags geprüft und nach ~/.local/bin/k-playbook
     gelegt; gleich oder neuer bleibt stehen. Ist der neueste Tag unbekannt
     (ohne Netz, ohne veröffentlichtes Release, Zeitüberschreitung) oder
     trägt das Programm keine Version, eine Meldung, kein Abbruch; scheitert
     Download oder Install, eine eigene Meldung, und Schritt 2 läuft mit dem
     laufenden Programm. Hat das Binary gewechselt, führt das neu
     installierte Programm die Schritte 2 und 3 aus.
  2. Projekt: AGENTS.md (Anstoß anlegen oder anhängen), CLAUDE.md als
     Include-Datei,
     die Verlinkung der Commands und Skills, in K-PLAYBOOK.yaml die fehlenden
     Felder des Blocks maintenance mit den Vorgaben (Doku-Sicherung aus,
     vorhandene Werte bleiben), danach immer die MCP-Einträge: ein
     fehlender wird ergänzt, wenn die Zieldatei nicht von git erfasst ist.
     Zuletzt die Berechtigungen der Clients für GitHub: in einem Projekt mit
     GitHub-Dienst die Einträge von k-playbook in .claude/settings.local.json
     und .opencode/opencode.jsonc (nur in einer nicht von git erfassten
     Datei, die dann in .git/info/exclude kommt), ohne Dienst ihr Entfernen;
     Widersprüche des Projekts werden mit Vorschlag gemeldet. Projekt-Prosa
     in AGENTS.md bleibt unangetastet.
  3. git-surgeon: die in k-playbook festgeschriebene Version nach
     ~/.local/bin/git-surgeon, geprüft gegen eine im Programm hinterlegte
     Prüfsumme, und der Skill von git-surgeon für Claude Code und OpenCode
     — derselbe Schritt wie k-playbook git-surgeon, dessen Hilfe die Lagen
     nennt. Eine ältere Version wird ersetzt, eine neuere bleibt, eine
     Installation an anderem Ort bleibt unangetastet und wird mit Pfad,
     Version und Weg genannt. Scheitert der Schritt (ohne Netz, falsche
     Prüfsumme, Ziel nicht beschreibbar), eine Meldung mit dem Grund, kein
     Abbruch; nachholen mit k-playbook git-surgeon.

Hat das Binary gewechselt und liegt opencode im PATH, fragt der Lauf
opencode service status; meldet der eine URL, lädt opencode reload alle
MCP-Server des OpenCode-Dienstes neu (auch die anderer Projekte und
Sitzungen). Einen gestoppten Dienst startet der Lauf nie. Ein unklarer
Status oder ein gescheiterter Reload ist eine Meldung, kein Abbruch.

Am Ende der Hinweis, die Sitzung neu zu starten: wenn das Binary gewechselt
hat — der MCP-Server der Sitzung behält das alte Programm; nach einem
erfolgreichen Reload bezogen auf Claude Code —, und wenn
Kephalaion aktualisiert oder sein Node neu gestartet wurde; das kann auch
andere offene Sitzungen an diesem Node treffen. Hat der Lauf das Binary
ersetzt, sagt die letzte Zeile, dass /k-upgrade in einer Sitzung die
Umstellungen nachzieht, die eine Beurteilung brauchen.

--check schreibt nichts: es meldet nach kephalaion upgrade --check --json, ob
ein neueres Kephalaion da ist (--auto ruft es nie auf), den Stand des
laufenden Programms gegenüber dem neuesten Release-Tag und, was ein Lauf am
Projekt und an git-surgeon täte. Holte ein Lauf Neues, sagt
eine letzte Zeile, dass danach /k-upgrade die Umstellungen nachzieht. --json
gibt den Bericht als JSON aus (schemaVersion, check, kephalaion, program,
project, gitSurgeon, openCode, restartRequired, messages).

Mit K_PLAYBOOK_VIA_COMMAND=1 — so rufen Hülle und Ersatzaufruf von
/k-upgrade das Programm auf — entfallen beide Hinweise auf /k-upgrade.
`)
}
