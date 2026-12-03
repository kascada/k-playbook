package project

import (
	"strings"
	"testing"
)

// /k-instructions (Task 206) ist eine dünne Hülle über
// k-playbook:/commands/k-instructions.md; die Hülle erlaubt die
// Kephalaion-Werkzeuge, mit denen der Text die eigenen Anweisungen liest und
// schreibt, der Text beginnt mit dem ersten Schritt, erklärt always/ und
// on-demand/, legt bei on-demand/ den Auslöse-Satz mit an, schreibt nur unter
// dem eigenen User und erst nach Bestätigung, und er löst über die
// Repo-Defaults ohne Problem auf.
func TestDefaultsKInstructionsIstHuelleUndText(t *testing.T) {
	hull := readRepoShare(t, "commands/k-instructions.md")
	for _, needle := range []string{"k-playbook:/commands/k-instructions.md", "$ARGUMENTS", "mcp__k-playbook__k_playbook_doc_read",
		"mcp__k-playbook__k_playbook_briefing", "mcp__kephalaion__list", "mcp__kephalaion__read", "mcp__kephalaion__create",
		"mcp__kephalaion__write", "mcp__kephalaion__delete", "argument-hint: \"", "keph:/user/~/instructions/"} {
		if !strings.Contains(hull, needle) {
			t.Errorf("Hülle enthält %q nicht", needle)
		}
	}
	text := readRepoDefault(t, "commands/k-instructions.md")
	if !strings.Contains(text, "## Schritt 1 — Briefing und Ort\n\ninclude: _shared/erster-schritt.md\n") {
		t.Error("Text beginnt nicht mit dem ersten Schritt")
	}
	for _, needle := range []string{"Produces:", "`kephalaion.user`", "`user/<user>/instructions/always/`",
		"`user/<user>/instructions/on-demand/`", "**Unter einem anderen User schreibt\ndieser Command nie**",
		"`edit <name>`", "`delete <name>`", "Drei Ebenen.", "Schreib nichts\n  Vertrauliches hinein.",
		"`keph:/k-playbook/instructions/`", "Nummern\n  ab 2000", "`k-playbook:/instructions/on-demand/muster.md`",
		"Auslöse-Satz", "`base_revision`", "Passt das so, oder soll ich etwas anpassen?", "`user+`",
		"Eine Kopie zum Überschreiben bietest du nicht an", "neuen Sitzung", "## Anti-Muster"} {
		if !strings.Contains(text, needle) {
			t.Errorf("k-instructions.md enthält %q nicht", needle)
		}
	}
	got := mustResolveDoc(t, repoDefaultsLayers(t), "k-playbook:/commands/k-instructions.md")
	if len(got.Problems) != 0 || strings.Contains(got.Content, "\ninclude: ") || !strings.Contains(got.Content, "Liegt das Briefing in dieser Sitzung vor") {
		t.Errorf("k-instructions.md löst nicht sauber auf: %v", got.Problems)
	}
}
