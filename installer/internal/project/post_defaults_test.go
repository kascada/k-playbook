package project

import (
	"strings"
	"testing"
)

// /k-post ist eine dünne Hülle über k-playbook:/commands/k-post.md; die
// Hülle erlaubt die fünf Post-Werkzeuge, der Text beginnt mit dem ersten
// Schritt, wählt MCP vor dem Subkommando, sagt, dass ein Eingang für jeden
// Leser der Collection sichtbar ist, und verbietet den direkten Zugriff auf
// Eingang und Ausgang. /k-feedback fragt nach der Ziel-Collection und kennt
// betrifft nicht mehr. Die Guideline „Betrieb“ trägt die Orte.
func TestDefaultsKPostIstHuelleUndText(t *testing.T) {
	hull := readRepoShare(t, "commands/k-post.md")
	for _, needle := range []string{"k-playbook:/commands/k-post.md", "$ARGUMENTS", "mcp__k-playbook__k_playbook_doc_read",
		"mcp__k-playbook__k_playbook_post_send", "mcp__k-playbook__k_playbook_post_list",
		"mcp__k-playbook__k_playbook_post_read", "mcp__k-playbook__k_playbook_post_done",
		"mcp__k-playbook__k_playbook_post_delete", "argument-hint: \""} {
		if !strings.Contains(hull, needle) {
			t.Errorf("Hülle enthält %q nicht", needle)
		}
	}
	text := readRepoDefault(t, "commands/k-post.md")
	if !strings.Contains(text, "## Schritt 1 — Briefing und Zugriffsweg\n\ninclude: _shared/erster-schritt.md\n") {
		t.Error("Text beginnt nicht mit dem ersten Schritt")
	}
	for _, needle := range []string{"`k_playbook_post_list`", "`k_playbook_post_read`", "`k_playbook_post_send`",
		"`k_playbook_post_done`", "`k_playbook_post_delete`", "`k-playbook post", "## Anti-Muster",
		"Eingang oder Ausgang selbst lesen oder schreiben", "für jeden sichtbar, der die Collection lesen darf",
		"ablegen oder löschen", "`forbidden`"} {
		if !strings.Contains(text, needle) {
			t.Errorf("k-post.md enthält %q nicht", needle)
		}
	}
	if mcp, sub := strings.Index(text, "1. **MCP-Werkzeuge.**"), strings.Index(text, "2. **Subkommando.**"); mcp < 0 || sub < mcp {
		t.Error("Zugriffsweg nicht MCP vor Subkommando")
	}

	feedback := readRepoDefault(t, "commands/k-feedback.md")
	for _, needle := range []string{"**Ziel-Collection.**", "`whoami`", "keinen stillen Standard", "`ziel`",
		"--ziel <hub>:<collection>", "wartet im eigenen Ausgang"} {
		if !strings.Contains(feedback, needle) {
			t.Errorf("k-feedback.md enthält %q nicht", needle)
		}
	}
	if strings.Contains(feedback, "`betrifft` —") || strings.Contains(feedback, "--betrifft") {
		t.Error("k-feedback.md fragt noch nach betrifft")
	}

	betrieb := readRepoDefault(t, "guidelines/betrieb.md")
	for _, needle := range []string{"`keph:/queue/post/<id>.md`", "`keph:/queue/post/unzustellbar/<id>.md`",
		"`keph:/user/<name>/inbox/<NNN>-<slug>.md`", "`keph:/user/<name>/inbox/done/`",
		"(an das Projekt dieser Collection)", "zugestellt aus anderen Collections",
		"**Post geht ausschließlich über die Post-Werkzeuge, nie von Hand.**"} {
		if !strings.Contains(betrieb, needle) {
			t.Errorf("betrieb.md enthält %q nicht", needle)
		}
	}
}
