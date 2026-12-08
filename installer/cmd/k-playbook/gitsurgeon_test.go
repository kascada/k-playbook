package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/program"
	"github.com/kascada/k-playbook/installer/internal/release/releasetest"
)

// stubbedGitSurgeonCurrent ist der Ersatz, den TestMain für alle Tests setzt:
// „aktuell“, ohne das HOME dieses Rechners zu lesen.
func stubbedGitSurgeonCurrent(_ context.Context, check bool) program.GitSurgeonReport {
	return program.GitSurgeonReport{State: program.GitSurgeonCurrent, Check: check, Expected: program.GitSurgeonVersion,
		Target: "/test/.local/bin/git-surgeon", Path: "/test/.local/bin/git-surgeon", Found: program.GitSurgeonVersion}
}

// stubGitSurgeon ersetzt den Schritt für einen Test durch einen festen
// Bericht und merkt sich, ob mit check gerufen wurde.
func stubGitSurgeon(t *testing.T, report program.GitSurgeonReport) *bool {
	t.Helper()
	before := gitSurgeonEnsure
	calledWithCheck := new(bool)
	gitSurgeonEnsure = func(_ context.Context, check bool) program.GitSurgeonReport {
		*calledWithCheck = check
		report.Check = check
		return report
	}
	t.Cleanup(func() { gitSurgeonEnsure = before })
	return calledWithCheck
}

// Die Ausgabe je Lage: Jede beginnt mit „git-surgeon: “, und nur „gescheitert“
// — an git-surgeon selbst oder am Skill — endet mit Exit-Code 1. Eine fremde
// Installation, ein übersprungener Schritt und die Vorschau enden mit 0.
func TestGitSurgeonAusgabeJeLage(t *testing.T) {
	const target = "/home/x/.local/bin/git-surgeon"
	const skill = "/home/x/.claude/skills/git-surgeon/SKILL.md"
	for _, fall := range []struct {
		name   string
		report program.GitSurgeonReport
		code   int
		want   []string
	}{
		{
			name: "installiert",
			report: program.GitSurgeonReport{State: program.GitSurgeonInstalled, Target: target, Path: target, Expected: "0.1.17",
				URL: "https://example.invalid/git-surgeon.tar.gz", Sum: "abc", Skill: &program.GitSurgeonSkill{Installed: true, Paths: []string{skill}}},
			want: []string{"git-surgeon: 0.1.17 installiert nach " + target + ".", "  Geladen: https://example.invalid/git-surgeon.tar.gz",
				"sha256 abc", "git-surgeon: Skill eingerichtet: " + skill},
		},
		{
			name:   "ersetzt",
			report: program.GitSurgeonReport{State: program.GitSurgeonReplaced, Target: target, Path: target, Found: "0.1.3", Expected: "0.1.17", ForeignPlatform: "macOS"},
			want:   []string{"installiert nach " + target + " (vorher: 0.1.3).", "Ersetzt wurde ein macOS-Binary"},
		},
		{
			name:   "aktuell",
			report: program.GitSurgeonReport{State: program.GitSurgeonCurrent, Target: target, Path: target, Found: "0.1.17", Expected: "0.1.17", Skill: &program.GitSurgeonSkill{Paths: []string{skill}}},
			want:   []string{"git-surgeon: 0.1.17 ist aktuell (" + target + ")."},
		},
		{
			name:   "neuer",
			report: program.GitSurgeonReport{State: program.GitSurgeonNewer, Target: target, Path: target, Found: "0.2.0", Expected: "0.1.17"},
			want:   []string{target + " trägt 0.2.0, neuer als die erwartete 0.1.17", "zurückgestuft wird nie"},
		},
		{
			name: "fremd",
			report: program.GitSurgeonReport{State: program.GitSurgeonForeign, Target: target, Path: "/usr/local/bin/git-surgeon", Found: "0.1.3", Expected: "0.1.17",
				Hint: "git-surgeon ist außerhalb von k-playbook installiert und bleibt unangetastet"},
			want: []string{"git-surgeon: fremde Installation /usr/local/bin/git-surgeon (gefunden: 0.1.3, erwartet: 0.1.17) — git-surgeon ist außerhalb"},
		},
		{
			name:   "übersprungen",
			report: program.GitSurgeonReport{State: program.GitSurgeonSkipped, Target: target, Expected: "0.1.17", Hint: "/home/x/.local/bin liegt nicht im PATH"},
			want:   []string{"git-surgeon: nicht eingerichtet — /home/x/.local/bin liegt nicht im PATH."},
		},
		{
			name:   "gescheitert",
			report: program.GitSurgeonReport{State: program.GitSurgeonFailed, Target: target, Path: target, Expected: "0.1.17", Error: "die Prüfsumme weicht ab"},
			code:   1,
			want:   []string{"git-surgeon: nicht eingerichtet — die Prüfsumme weicht ab. Nachholen: k-playbook git-surgeon"},
		},
		{
			name: "Skill gescheitert",
			report: program.GitSurgeonReport{State: program.GitSurgeonInstalled, Target: target, Path: target, Expected: "0.1.17",
				Skill: &program.GitSurgeonSkill{Paths: []string{skill}, Error: "kein Platz"}},
			code: 1,
			want: []string{"installiert nach " + target, "git-surgeon: Skill nicht eingerichtet — kein Platz. Nachholen: k-playbook git-surgeon"},
		},
		{
			name: "Skill am anderen Ort",
			report: program.GitSurgeonReport{State: program.GitSurgeonCurrent, Target: target, Path: target, Found: "0.1.17", Expected: "0.1.17",
				Skill: &program.GitSurgeonSkill{Paths: []string{skill}, Other: []string{"/home/x/.config/opencode/skills/git-surgeon/SKILL.md"}}},
			want: []string{"der Skill liegt auch unter /home/x/.config/opencode/skills/git-surgeon/SKILL.md", "das Verzeichnis /home/x/.config/opencode/skills/git-surgeon selbst entfernen"},
		},
	} {
		t.Run(fall.name, func(t *testing.T) {
			stubGitSurgeon(t, fall.report)
			var out bytes.Buffer
			err := runGitSurgeon(&out, nil)
			if code := exitCodeOfOrZero(err); code != fall.code {
				t.Errorf("Exit-Code %d, erwartet %d (%v)", code, fall.code, err)
			}
			if err != nil && err.Error() != "" {
				t.Errorf("ein gescheiterter Lauf sagt alles in der Ausgabe, der Fehler trägt trotzdem Text: %q", err.Error())
			}
			for _, want := range fall.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("%q fehlt in:\n%s", want, out.String())
				}
			}
			for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
				if !strings.HasPrefix(line, "git-surgeon: ") && !strings.HasPrefix(line, "  ") {
					t.Errorf("Zeile ohne Schrittnamen: %q", line)
				}
			}
		})
	}
}

func exitCodeOfOrZero(err error) int {
	if err == nil {
		return 0
	}
	return exitCodeOf(err)
}

// --check reicht die Vorschau durch und endet mit 0, auch wenn ein Lauf etwas
// täte; --json gibt den Bericht aus, und der Exit-Code bleibt derselbe.
func TestGitSurgeonCheckUndJSON(t *testing.T) {
	const target = "/home/x/.local/bin/git-surgeon"
	check := stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonMissing, Target: target, Path: target, Expected: "0.1.17",
		Skill: &program.GitSurgeonSkill{Pending: true, Paths: []string{"/home/x/.claude/skills/git-surgeon/SKILL.md"}}})

	var out bytes.Buffer
	if err := runGitSurgeon(&out, []string{"--check"}); err != nil {
		t.Fatalf("--check: %v", err)
	}
	if !*check {
		t.Errorf("--check kam beim Schritt nicht an")
	}
	for _, want := range []string{"git-surgeon: fehlt; ein Lauf installierte 0.1.17 nach " + target, "ein Lauf richtete den Skill ein"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q fehlt in:\n%s", want, out.String())
		}
	}

	out.Reset()
	if err := runGitSurgeon(&out, []string{"--json", "--check"}); err != nil {
		t.Fatalf("--json --check: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("kein JSON: %v\n%s", err, out.String())
	}
	if report["state"] != program.GitSurgeonMissing || report["check"] != true || report["expected"] != "0.1.17" || report["target"] != target {
		t.Errorf("Bericht = %v", report)
	}
	if skill, ok := report["skill"].(map[string]any); !ok || skill["pending"] != true {
		t.Errorf("skill = %v", report["skill"])
	}

	// Gescheitert bleibt auch mit --json Exit-Code 1, und der Bericht steht da.
	stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonFailed, Expected: "0.1.17", Error: "kein Netz"})
	out.Reset()
	err := runGitSurgeon(&out, []string{"--json"})
	if exitCodeOfOrZero(err) != gitSurgeonExitFailed || !strings.Contains(out.String(), `"error": "kein Netz"`) {
		t.Errorf("Exit-Code %d, Ausgabe:\n%s", exitCodeOfOrZero(err), out.String())
	}

	// Auch die Vorschau endet mit 1, wenn sie findet, woran der Lauf vor dem
	// Laden scheiterte; der Hilfetext sagt das.
	stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonFailed, Check: true, Target: target, Path: target, Expected: "0.1.17",
		Error: target + " ist ein Verzeichnis, keine Datei; nichts wurde ersetzt"})
	out.Reset()
	err = runGitSurgeon(&out, []string{"--check"})
	if exitCodeOfOrZero(err) != gitSurgeonExitFailed || !strings.Contains(out.String(), "ist ein Verzeichnis") {
		t.Errorf("--check bei einem Verzeichnis am Ziel: Exit-Code %d, Ausgabe:\n%s", exitCodeOfOrZero(err), out.String())
	}
	out.Reset()
	printGitSurgeonUsage(&out)
	if want := "meldet auch --check mit 1"; !strings.Contains(out.String(), want) {
		t.Errorf("%q fehlt im Hilfetext:\n%s", want, out.String())
	}
}

// Eine unbekannte Option ist ein Aufruffehler (Exit-Code 2) vor jedem Schritt;
// der Hilfetext nennt die Lagen, den Skill und die Exit-Codes.
func TestGitSurgeonAufrufUndHilfe(t *testing.T) {
	called := false
	before := gitSurgeonEnsure
	gitSurgeonEnsure = func(context.Context, bool) program.GitSurgeonReport {
		called = true
		return program.GitSurgeonReport{State: program.GitSurgeonCurrent}
	}
	t.Cleanup(func() { gitSurgeonEnsure = before })

	var out bytes.Buffer
	err := runGitSurgeon(&out, []string{"--force"})
	if exitCodeOfOrZero(err) != gitSurgeonExitUsage || !strings.Contains(err.Error(), "git-surgeon [--check] [--json]") || called || out.Len() != 0 {
		t.Errorf("unbekannte Option: %v (Code %d), gerufen %v, Ausgabe %q", err, exitCodeOfOrZero(err), called, out.String())
	}

	if err := runGitSurgeon(&out, []string{"--help"}); err != nil || called {
		t.Fatalf("--help: %v, gerufen %v", err, called)
	}
	for _, want := range []string{
		"k-playbook git-surgeon [--check] [--json]",
		"festgeschrieben ist (" + program.GitSurgeonVersion + ")",
		"Fremde Installation",
		"~/.local/bin liegt nicht im PATH",
		"zurückgestuft",
		program.GitSurgeonSkillCommand(),
		"~/.claude/skills/git-surgeon/",
		"Exit-Code 0",
		"1, wenn",
		"2\nbei Aufruffehlern",
		"K_PLAYBOOK_RELEASE_SOURCE",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q fehlt im Hilfetext:\n%s", want, out.String())
		}
	}
}

// Das Subkommando braucht kein Projekt: Aus einem Verzeichnis ohne
// K-PLAYBOOK.yaml läuft der echte Schritt durch. Mit abgeschalteter
// Release-Quelle und leerem HOME ist das „übersprungen“ mit Exit-Code 0, und
// nichts wird geschrieben.
func TestGitSurgeonLaeuftOhneProjekt(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	t.Chdir(t.TempDir())
	releasetest.Off(t)
	// Der echte Schritt, nicht der Ersatz aus TestMain.
	before := gitSurgeonEnsure
	gitSurgeonEnsure = program.EnsureGitSurgeon
	t.Cleanup(func() { gitSurgeonEnsure = before })

	for _, args := range [][]string{{"git-surgeon"}, {"git-surgeon", "--check"}} {
		if err := run(args); err != nil {
			t.Errorf("%v: %v (Code %d)", args, err, exitCodeOf(err))
		}
	}
	var out bytes.Buffer
	if err := runGitSurgeon(&out, nil); err != nil {
		t.Fatalf("Fehler: %v", err)
	}
	if !strings.Contains(out.String(), "git-surgeon: nicht eingerichtet — geladen wird nichts, solange die Release-Quelle abgeschaltet ist.") {
		t.Errorf("Ausgabe:\n%s", out.String())
	}
	if entries, _ := os.ReadDir(bin); len(entries) != 0 {
		t.Errorf("unter %s wurde geschrieben: %v", bin, entries)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
		t.Errorf("der Skill wurde eingerichtet, obwohl git-surgeon fehlt")
	}
}

// Schritt (3) von upgrade ohne Binärwechsel: Der laufende Prozess richtet
// git-surgeon selbst ein, nach dem Projekt. Die Zeilen stehen im Klartext und
// in messages, der Bericht unter gitSurgeon.
func TestUpgradeGitSurgeonOhneBinaerwechsel(t *testing.T) {
	upgradeProjectDir(t, "v0.17.0")
	setOwnVersion(t, "v0.17.0")
	const target = "/home/x/.local/bin/git-surgeon"
	check := stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonInstalled, Target: target, Path: target, Expected: "0.1.17",
		URL: "https://example.invalid/a.tar.gz", Sum: "abc"})

	stdout := runUpgradeText(t)
	assertOrder(t, stdout, "Programm-Stand: nichts zu tun", "Projekt: ", "git-surgeon: 0.1.17 installiert nach "+target)
	if *check {
		t.Errorf("ein Lauf hat den Schritt als Vorschau gerufen")
	}

	report := runUpgradeJSON(t)
	gitSurgeon, ok := report.GitSurgeon.(map[string]any)
	if !ok || gitSurgeon["state"] != program.GitSurgeonInstalled || gitSurgeon["target"] != target {
		t.Errorf("gitSurgeon = %v", report.GitSurgeon)
	}
	if messages := strings.Join(report.Messages, "\n"); !strings.Contains(messages, "git-surgeon: 0.1.17 installiert nach "+target) {
		t.Errorf("die Zeilen des Schritts fehlen in messages:\n%s", messages)
	}
	if report.SchemaVersion != "4" {
		t.Errorf("schemaVersion = %q — der zusätzliche Schlüssel gitSurgeon hebt die Fassung nicht", report.SchemaVersion)
	}
}

// Scheitert der Schritt, läuft upgrade weiter und nennt den Grund; --check
// reicht die Vorschau durch und schreibt nichts.
func TestUpgradeGitSurgeonScheiternUndCheck(t *testing.T) {
	upgradeProjectDir(t, "v0.17.0")
	setOwnVersion(t, "v0.17.0")
	stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonFailed, Expected: "0.1.17", Error: "die Prüfsumme weicht ab"})
	stdout := runUpgradeText(t)
	if !strings.Contains(stdout, "git-surgeon: nicht eingerichtet — die Prüfsumme weicht ab. Nachholen: k-playbook git-surgeon") {
		t.Errorf("der Grund fehlt:\n%s", stdout)
	}

	check := stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonMissing, Target: "/home/x/.local/bin/git-surgeon", Expected: "0.1.17"})
	report := runUpgradeJSON(t, "--check")
	if !*check {
		t.Errorf("--check hat den Schritt nicht als Vorschau gerufen")
	}
	messages := strings.Join(report.Messages, "\n")
	assertOrder(t, messages, "Programm-Stand:", "Projekt: ", "git-surgeon: fehlt; ein Lauf installierte 0.1.17")
	if gitSurgeon, ok := report.GitSurgeon.(map[string]any); !ok || gitSurgeon["state"] != program.GitSurgeonMissing || gitSurgeon["check"] != true {
		t.Errorf("gitSurgeon = %v", report.GitSurgeon)
	}
}

// Schritt (3) nach einem Binärwechsel: Das neu installierte Programm führt ihn
// unter `upgrade --project-only` aus, nicht der abgelöste Prozess — sonst
// hinkte die feste Version einen Lauf hinterher. Das Elternteil übernimmt den
// Schlüssel gitSurgeon des Kinds, so wie er kam, und dessen Zeilen. Nennt das
// Kind den Schlüssel nicht (ein Programm vor Task 212), fehlt er im Bericht,
// und der abgelöste Prozess holt den Schritt nicht nach.
func TestUpgradeGitSurgeonMitKind(t *testing.T) {
	for _, fall := range []struct {
		name      string
		childJSON string
		wantState any
		wantLine  bool
	}{
		{
			name: "Kind mit dem Schlüssel",
			childJSON: `{"schemaVersion":"4","check":false,"project":{"changed":false},"gitSurgeon":{"state":"replaced","expected":"9.9.9","nochUnbekannt":true},` +
				`"restartRequired":false,"messages":["Projekt: nichts zu tun.","git-surgeon: 9.9.9 installiert vom Kind."]}`,
			wantState: "replaced",
			wantLine:  true,
		},
		{
			name:      "Kind ohne den Schlüssel",
			childJSON: `{"schemaVersion":"4","check":false,"project":{"changed":false},"restartRequired":false,"messages":["Projekt: nichts zu tun."]}`,
		},
	} {
		t.Run(fall.name, func(t *testing.T) {
			upgradeProjectDir(t, "v0.17.0")
			installTargetInPath(t)
			setOwnVersion(t, "v0.16.8")
			before := gitSurgeonEnsure
			gitSurgeonEnsure = func(context.Context, bool) program.GitSurgeonReport {
				t.Error("der abgelöste Prozess hat den Schritt selbst ausgeführt")
				return program.GitSurgeonReport{}
			}
			t.Cleanup(func() { gitSurgeonEnsure = before })

			// Das neue Programm: Es bekommt genau upgrade --project-only
			// [--json] und antwortet im JSON-Modus mit seinem Bericht.
			stub := filepath.Join(t.TempDir(), "k-playbook-neu")
			script := "#!/bin/sh\n" +
				"[ \"$1\" = upgrade ] && [ \"$2\" = --project-only ] || exit 7\n" +
				"if [ \"$3\" = --json ]; then cat <<'JSON'\n" + fall.childJSON + "\nJSON\nexit 0; fi\n" +
				"printf 'Projekt: nichts zu tun.\\ngit-surgeon: Zeile des Kinds im Klartext.\\n'\n"
			if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			stubUpgradeSteps(t, func(context.Context, string) (program.Result, error) {
				return program.Result{Target: stub, Expected: "v0.17.0", Installed: true}, nil
			})

			report := runUpgradeJSON(t)
			if !report.Program.Installed {
				t.Fatalf("kein Binärwechsel: %+v", report.Program)
			}
			gitSurgeon, _ := report.GitSurgeon.(map[string]any)
			if fall.wantState == nil {
				if report.GitSurgeon != nil {
					t.Errorf("gitSurgeon = %v, erwartet ohne den Schlüssel", report.GitSurgeon)
				}
			} else if gitSurgeon["state"] != fall.wantState || gitSurgeon["nochUnbekannt"] != true {
				t.Errorf("gitSurgeon = %v — der Bericht des Kinds kommt nicht an, wie er kam", report.GitSurgeon)
			}
			messages := strings.Join(report.Messages, "\n")
			if strings.Contains(messages, "git-surgeon: 9.9.9 installiert vom Kind.") != fall.wantLine {
				t.Errorf("messages:\n%s", messages)
			}

			// Im Klartext schreibt das Kind seine Zeilen selbst.
			if stdout := runUpgradeText(t); !strings.Contains(stdout, "git-surgeon: Zeile des Kinds im Klartext.") {
				t.Errorf("die Zeile des Kinds fehlt:\n%s", stdout)
			}
		})
	}
}

// Das Kind selbst: `upgrade --project-only` zieht das Projekt nach und richtet
// danach git-surgeon ein. Der Bericht steht unter gitSurgeon, die Zeilen
// zusätzlich in messages — so erreichen sie auch ein altes Elternteil, das nur
// project und messages liest.
func TestUpgradeProjectOnlyRichtetGitSurgeonEin(t *testing.T) {
	upgradeProjectDir(t, "v0.17.0")
	setOwnVersion(t, "v0.17.0")
	const target = "/home/x/.local/bin/git-surgeon"
	check := stubGitSurgeon(t, program.GitSurgeonReport{State: program.GitSurgeonReplaced, Target: target, Path: target, Found: "0.1.3", Expected: "0.1.17"})

	stdout := captureStdout(t, func() {
		if err := runUpgrade([]string{"--project-only", "--json"}); err != nil {
			t.Errorf("upgrade --project-only --json: %v", err)
		}
	})
	if *check {
		t.Errorf("--project-only hat den Schritt als Vorschau gerufen")
	}
	// Gelesen wie ein altes Elternteil: nur project und messages.
	var old struct {
		Project  any      `json:"project"`
		Messages []string `json:"messages"`
	}
	if err := json.Unmarshal([]byte(stdout), &old); err != nil {
		t.Fatalf("kein JSON: %v\n%s", err, stdout)
	}
	if old.Project == nil || !strings.Contains(strings.Join(old.Messages, "\n"), "git-surgeon: 0.1.17 installiert nach "+target+" (vorher: 0.1.3).") {
		t.Errorf("ein altes Elternteil bekäme die Zeilen nicht: %v", old.Messages)
	}
	// Und wie ein neues: der Schlüssel gitSurgeon.
	var report upgradeReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	if gitSurgeon, ok := report.GitSurgeon.(map[string]any); !ok || gitSurgeon["state"] != program.GitSurgeonReplaced {
		t.Errorf("gitSurgeon = %v", report.GitSurgeon)
	}
	if report.Kephalaion != nil || report.Program != nil {
		t.Errorf("--project-only meldet Kephalaion oder Programm: %+v", report)
	}
}
