package project

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShippedSplitControllerContract(t *testing.T) {
	layers := repoDefaultsLayers(t)
	for _, c := range []struct {
		name    string
		clauses []string
	}{
		{"k-task-run.md", []string{"**Nur `subtasks` im Frontmatter**", "Kein Feld: unverändert einzeln weiter", "controller.md"}},
		{"k-task-refine.md", []string{"verbund.md", "Der Verbund bleibt eine volle Gruppe"}},
		{"_task-refine/verbund.md", []string{"**Block 2**", "erst **alle** Rückgaben sammeln", "ohne spätere Schlussarbeit", "Lease bleibt bis nach allen Rückgaben", "Review-Log nach seinem Split-Marker", "Ohne Task-Refine"}},
		{"_task-run/controller.md", []string{"nach jeder Kontextzusammenfassung vor weiteren Entscheidungen", "genau einmal je Wiederaufnahme", "user-answer", "frame-confirmed", "k_playbook_split_validate", "validationRequired: true", "nach direktem `failed`", "vor der Budgetfrage", "Grün macht einen `failed`-Teil weder fertig", "superseded", "gesamte noch fehlende Leistung", "finished: true", "**vor Abschluss**", "keine Append-Operation", "kritische", "Budgetende", "aborted", "REVIEW_MODE=controller", "ausschließlich sein JSON-Vertrag", "kein `review`-Ereignis melden", "Bericht unverändert in `review.message`", "Länge von `critical`"}},
		{"_task-run/diff-review.md", []string{"REVIEW_MODE=controller", "ohne sie gelten alle folgenden Schritte und Rückgaben unverändert", "für das ganze Modul", "ersetzen dort die Schreib- und Rückgabeschritte", "kein Zählen vor dem Anhängen", "keine Revisionsfortschreibung", "Allein der Controller schreibt über `k_playbook_split_event`", "Statt sämtlicher sonstiger Rückgabeformate genau ein JSON-Objekt", "Keine zusätzliche `Revision:`- oder `Foreign-Change:`-Zeile", "Bei jedem Abbruch", "nicht unterstütztem Auftragstyp oder fehlendem Rezept"}},
		{"_task-run/verbund-ausfuehrung.md", []string{"Keine eigene Sperre", "enge", "Geänderte Pfade:", "Schluss-subtask", "Schreibe niemals an den parent task"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := mustResolveDoc(t, layers, "k-playbook:/commands/"+c.name)
			if len(got.Problems) != 0 {
				t.Fatal(got.Problems)
			}
			text := strings.Join(strings.Fields(got.Content), " ")
			for _, clause := range c.clauses {
				if !strings.Contains(text, clause) {
					t.Errorf("missing %q", clause)
				}
			}
		})
	}
}

func TestShippedSplitControllerReviewJSONContract(t *testing.T) {
	doc := mustResolveDoc(t, repoDefaultsLayers(t), "k-playbook:/commands/_task-run/diff-review.md")
	start := strings.Index(doc.Content, "```json\n")
	if start < 0 {
		t.Fatal("missing controller JSON contract")
	}
	sample, _, ok := strings.Cut(doc.Content[start+len("```json\n"):], "\n```")
	if !ok {
		t.Fatal("unterminated controller JSON contract")
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(sample), &got); err != nil {
		t.Fatal(err)
	}
	keys := []string{"status", "type", "scope", "base", "head", "report", "critical", "important", "hints", "reason"}
	if len(got) != len(keys) {
		t.Fatalf("unexpected contract fields: %v", got)
	}
	for _, key := range keys {
		if _, ok := got[key]; !ok {
			t.Errorf("missing contract field %s", key)
		}
	}
	for _, key := range []string{"critical", "important", "hints"} {
		if string(got[key]) != "[]" {
			t.Errorf("%s must demonstrate an empty findings list", key)
		}
	}
	// The default path still owns append/revision handling and its exact response.
	for _, clause := range []string{"## Grundsätze", "**Nur anhängen, mit Revision.**", "## Abbruch", "Review: <n> kritisch, <n> wichtig, <n> Hinweis", "Revision: <n>"} {
		if !strings.Contains(doc.Content, clause) {
			t.Errorf("single-task contract lost %q", clause)
		}
	}
}
