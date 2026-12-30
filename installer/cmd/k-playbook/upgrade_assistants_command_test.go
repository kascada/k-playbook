package main

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/program"
	"github.com/kascada/k-playbook/installer/internal/project"
)

func TestAssistantHinweiseMitMCPReloadUndKephalaion(t *testing.T) {
	for _, kephRestart := range []bool{false, true} {
		t.Run(map[bool]string{false: "NurProgramm", true: "AuchKephalaion"}[kephRestart], func(t *testing.T) {
			root := upgradeProjectDir(t, "v0.16.8")
			setOwnVersion(t, "v0.16.7")
			installTargetInPath(t)
			t.Setenv(viaCommandEnv, "1")
			beforeOC, beforeClaude := assistantUpgradeOpenCode, assistantUpgradeClaude
			t.Cleanup(func() { assistantUpgradeOpenCode, assistantUpgradeClaude = beforeOC, beforeClaude })
			assistantUpgradeOpenCode = func(context.Context) (assistantUpgradeReport, []string) {
				return assistantUpgradeReport{Status: "updated", RestartHint: true}, []string{"OpenCode CLI: Assistenten-Hinweis: alter Dienst benötigt eigenen Neustart; MCP-Reload aktualisiert den Dienst nicht."}
			}
			assistantUpgradeClaude = func(context.Context) (assistantUpgradeReport, []string) {
				return assistantUpgradeReport{Status: "unchanged"}, nil
			}
			stubUpgradeSteps(t, func(context.Context, string) (program.Result, error) {
				return program.Result{Installed: true, Target: "/fake/k-playbook"}, nil
			})
			upgradeReexec = func(string, string, bool, io.Writer) (reexecResult, error) { return reexecResult{}, nil }
			if kephRestart {
				stubKephalaionUpgrade(t, func(string) (program.KephalaionAuto, error) {
					return program.KephalaionAuto{Outcome: program.KephalaionUpgraded}, nil
				}, kephalaionCheckAktuell)
			}
			var commands []string
			stubOpenCode(t, func() (string, bool) { return "/fake/opencode", true }, func(_ context.Context, _ string, _ time.Duration, args ...string) (openCodeRun, error) {
				command := strings.Join(args, " ")
				commands = append(commands, command)
				if command == "service status" {
					return openCodeRun{stdout: "http://localhost:4096"}, nil
				}
				if command != "reload" {
					t.Fatalf("verbotener Dienstaufruf: %v", args)
				}
				return openCodeRun{}, nil
			})
			r := upgrade(context.Background(), project.Environment{ProjectDir: root}, upgradeOptions{asJSON: true}, io.Discard)
			text := strings.Join(r.Messages, "\n")
			if r.OpenCode == nil || !r.OpenCode.Reloaded || !strings.Contains(text, "alter Dienst benötigt eigenen Neustart") || !strings.Contains(text, "in Claude Code die Sitzung neu starten") {
				t.Fatalf("kombinierte Hinweise fehlen: %+v", r)
			}
			if r.Kephalaion.RestartRequired != kephRestart {
				t.Fatalf("Kephalaion-Vorrang: %+v", r.Kephalaion)
			}
			if len(commands) != 2 {
				t.Fatalf("%v", commands)
			}
		})
	}
}

// Der Command ist ein Assistententext, kein ausführbarer Entscheidungsautomat.
// Die Vertragsprüfung bindet die simulierten Ausgaben an die expliziten Vorrangregeln.
func TestAssistantUpgradeCommandEntscheidungsvertrag(t *testing.T) {
	data, err := os.ReadFile("../../../defaults/commands/k-upgrade.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, rule := range []string{
		"Sie\nallein lassen Schritt 3 zu",
		"Assistenten-Hinweise zählen nicht als zusätzlicher Neustart-Grund",
		"Ein Kephalaion-bedingter Neustartgrund behält dagegen Vorrang",
		"Hinweis auf den noch alten Dienst bleibt auch nach erfolgreichem Reload sichtbar",
		"zweite Lauf von `/k-upgrade` in derselben Sitzung",
		"Starte weder Sitzungen noch den OpenCode-Dienst neu",
	} {
		if !strings.Contains(text, rule) {
			t.Errorf("Entscheidungsvertrag fehlt: %s", rule)
		}
	}
}
