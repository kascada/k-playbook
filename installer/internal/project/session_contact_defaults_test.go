package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsKSessionContactIstHuelleUndText(t *testing.T) {
	hull, err := os.ReadFile(filepath.Join("..", "..", "..", "share", "commands", "k-session-contact.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"k-playbook:/commands/k-session-contact.md", "$ARGUMENTS", "mcp__k-playbook__k_playbook_doc_read", "ListAgents", "Name (Claude) oder Thema (OpenCode)"} {
		if !strings.Contains(string(hull), needle) {
			t.Errorf("Hülle enthält %q nicht", needle)
		}
	}
	if strings.Contains(string(hull), "/api/session/") {
		t.Error("API-Ablauf gehört in den Hub-Text, nicht in die Hülle")
	}
	for file, needles := range map[string][]string{
		"commands/k-session-contact.md": {"Session: <bestätigte eigene ses_… oder unbekannt>", "keine** OpenCode-Session-ID", "session-kommunikation.md", "Playwright", "keine Nachricht", "Claude",
			"## Claude Code", "Claude-Session-Kontakt", "Adresse: uds:<messagingSocketPath>", "/rename", "SendMessage", "ListAgents", "CLAUDE_CODE_MESSAGING_SOCKET", "neue Karte holen"},
		"instructions/always/410-session-kommunikation.md": {"nur im Nutzerauftrag", "auch für Antworten", "Session-API", "SendMessage", "nicht die OpenCode-API", "Übergabe, Rundfrage oder Delegation", "session-kommunikation.md"},
		"instructions/on-demand/session-kommunikation.md": {"## OpenCode V2", "opencode api", "/k-session-contact", "\"resume\":true", "/api/experimental/session/SESSION_ID/wait", "Auftrag-ID", "Berechtigungen", "experimentell", "keinen zweiten Auftrag blind senden",
			"## Claude Code", "Antwort per SendMessage an die Von-Adresse; Auftrag-ID wiederholen. Keine Weiterdelegation.", "uds:<messagingSocketPath>"},
	} {
		text := readRepoDefault(t, file)
		for _, needle := range needles {
			if !strings.Contains(text, needle) {
				t.Errorf("%s enthält %q nicht", file, needle)
			}
		}
	}

	// Die Claude-Karte trägt keinen OpenCode-Stoff (keine ses_-ID, kein opencode api).
	text := readRepoDefault(t, "commands/k-session-contact.md")
	_, card, ok := strings.Cut(text, "Claude-Session-Kontakt\n")
	if !ok {
		t.Fatal("Block Claude-Session-Kontakt fehlt")
	}
	card, _, _ = strings.Cut(card, "```")
	for _, bad := range []string{"ses_", "opencode", "abholen"} {
		if strings.Contains(card, bad) {
			t.Errorf("Claude-Karte enthält %q:\n%s", bad, card)
		}
	}
}
