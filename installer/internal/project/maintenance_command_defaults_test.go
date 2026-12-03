package project

import (
	"strings"
	"testing"
)

// hullAllowedTools liest die Liste allowed-tools aus dem Frontmatter einer
// Hülle unter share/commands/.
func hullAllowedTools(t *testing.T, hull string) []string {
	t.Helper()
	for _, line := range strings.Split(hull, "\n") {
		value, ok := strings.CutPrefix(line, "allowed-tools: ")
		if !ok {
			continue
		}
		value = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(value), "["), "]")
		var tools []string
		for _, tool := range strings.Split(value, ",") {
			if tool = strings.TrimSpace(tool); tool != "" {
				tools = append(tools, tool)
			}
		}
		return tools
	}
	t.Fatalf("Hülle ohne allowed-tools:\n%s", hull)
	return nil
}

// /k-maintenance (Task 207) ist eine dünne Hülle über
// k-playbook:/commands/k-maintenance.md. Die Hülle erlaubt jedes Werkzeug der
// beiden eingebundenen Commands und dazu k_playbook_maintain; sie nimmt kein
// Argument. Der Text beginnt mit dem ersten Schritt, ruft zuerst den
// Wartungslauf über MCP, ohne Ausweg über die Shell, liest die Texte von
// /k-befunde-einordnen und /k-docs-code zur Laufzeit statt per include und
// führt die Befund-Läufe über LIMIT und die Menge der übersprungenen Namen.
func TestDefaultsKMaintenanceIstHuelleUndText(t *testing.T) {
	hull := readRepoShare(t, "commands/k-maintenance.md")
	for _, needle := range []string{"`k-playbook:/commands/k-maintenance.md`", "$ARGUMENTS", "Nimmt kein Argument"} {
		if !strings.Contains(hull, needle) {
			t.Errorf("Hülle enthält %q nicht", needle)
		}
	}
	if strings.Contains(hull, "argument-hint") {
		t.Error("Hülle trägt argument-hint, obwohl der Command kein Argument nimmt")
	}
	allowed := map[string]bool{}
	for _, tool := range hullAllowedTools(t, hull) {
		allowed[tool] = true
	}
	want := []string{"mcp__k-playbook__k_playbook_maintain"}
	for _, embedded := range []string{"commands/k-befunde-einordnen.md", "commands/k-docs-code.md"} {
		want = append(want, hullAllowedTools(t, readRepoShare(t, embedded))...)
	}
	for _, tool := range want {
		if !allowed[tool] {
			t.Errorf("Hülle erlaubt %s nicht", tool)
		}
	}
	for _, line := range strings.Split(hull, "\n") {
		if description, ok := strings.CutPrefix(line, "description: "); ok &&
			(strings.Contains(description, ": ") || strings.Contains(description, " #")) {
			t.Errorf("description mit „: “ oder „ #“: %q", description)
		}
	}

	text := readRepoDefault(t, "commands/k-maintenance.md")
	if !strings.Contains(text, "## Schritt 1 — Briefing, kein Argument\n\ninclude: _shared/erster-schritt.md\n") {
		t.Error("Text beginnt nicht mit dem ersten Schritt")
	}
	for _, embedded := range []string{"k-befunde-einordnen.md", "k-docs-code.md"} {
		if strings.Contains(text, "include: "+embedded) || strings.Contains(text, "include: k-playbook:/commands/"+embedded) {
			t.Errorf("k-maintenance.md bindet %s per include ein; gelesen wird zur Laufzeit", embedded)
		}
		if !strings.Contains(text, "Lies `k-playbook:/commands/"+embedded+"` mit `k_playbook_doc_read`") {
			t.Errorf("k-maintenance.md liest %s nicht zur Laufzeit", embedded)
		}
	}
	for _, needle := range []string{"Rufe `k_playbook_maintain` mit `projectDir` = `project.dir` und sonst nichts",
		"Einen Ausweg über die Shell gibt es nicht", "`/k-upgrade`", "Neustart des MCP-Servers",
		"`UEBERSPRUNGEN`", "`LIMIT` = 25 + die Zahl der Namen aus `UEBERSPRUNGEN`", "**Weggeräumt**",
		"weder einen Befund weggeräumt noch einen neuen Namen", "für jeden Lauf neu",
		"endet nur dieser Teil", "`k_playbook_docs_orders` mit `erzeuger: code`", "`remainingMinutes`",
		"weder `/k-docs-code` noch `/k-docs code`", "/k-maintenance nimmt kein Argument", "## Anti-Muster"} {
		if !strings.Contains(text, needle) {
			t.Errorf("k-maintenance.md enthält %q nicht", needle)
		}
	}
	maintain := strings.Index(text, "## Schritt 2 — Wartungslauf")
	findings := strings.Index(text, "## Schritt 3 — Befunde")
	code := strings.Index(text, "## Schritt 4 — Code-Doku")
	if maintain < 0 || findings < maintain || code < findings {
		t.Error("Reihenfolge nicht Wartungslauf, Befunde, Code-Doku")
	}
	got := mustResolveDoc(t, repoDefaultsLayers(t), "k-playbook:/commands/k-maintenance.md")
	if len(got.Problems) != 0 || strings.Contains(got.Content, "\ninclude: ") || !strings.Contains(got.Content, "Liegt das Briefing in dieser Sitzung vor") {
		t.Errorf("k-maintenance.md löst nicht sauber auf: %v", got.Problems)
	}
}
