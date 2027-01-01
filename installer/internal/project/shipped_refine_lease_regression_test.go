package project

import (
	"strings"
	"testing"
)

// These are assistant-executed transitions: test the shipped instructions, not a
// second implementation of their state machine.
func TestShippedRunReopenIsDeferredUntilProtectedRecheck(t *testing.T) {
	layers := repoDefaultsLayers(t)
	run := mustResolveDoc(t, layers, "k-playbook:/commands/k-task-run.md").Content
	collectStart := strings.Index(run, "## Schritt 2")
	refineStart := strings.Index(run, "## Schritt 3")
	if collectStart < 0 || refineStart <= collectStart {
		t.Fatal("collection/refine boundaries missing")
	}
	collect := run[collectStart:refineStart]
	if strings.Contains(collect, "`k-playbook:/commands/_task-run/wieder-oeffnen.md`") {
		t.Fatal("collection must not invoke the writing reopen module")
	}
	for name, wants := range map[string][]string{
		"k-task-run.md":                  {"nur `WIEDER_OEFFNEN = ja`", "noch nichts verschieben oder anhängen", "für sie startet hier kein Refine", "auch vor `doc_reopen` und `doc_append`", "Niemals mit eigener Run-Sperre auf Refine warten"},
		"_task-run/liste-neu-pruefen.md": {"Vorgemerktes Wiederöffnen zuerst", "unter der gehaltenen Sperre neu", "ist das allein kein Grund zum Entfernen", "Zustimmung zum Wiederöffnen erneut", "wieder-oeffnen.md", "Erst danach den Refine-Bedarf", "`LOCK_TOKEN` löschen", "Das gilt auch nach dem Wiederöffnen", "eigene Revisionskette"},
		"_task-run/wieder-oeffnen.md":    {"erst bei „Liste neu prüfen“", "Schritt 2 merkt nur vor", "jeweils `check`", "nur `held` erlaubt das Schreiben"},
		"_task-run/refine-modus.md":      {"Zurückgestellte Wiederöffnungen", "Run-Sperre bereits freigegeben", "keine eigene Sperre beim Lease-Nehmen halten"},
		"_task-refine/lease.md":          {"bereits\nwieder geöffnet", "abgleichen, nicht still ersetzen", "Schreibrevisionen führt der aufrufende Run"},
	} {
		text := mustResolveDoc(t, layers, "k-playbook:/commands/"+name).Content
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s: protected reopen transition missing %q", name, want)
			}
		}
	}
}

func TestShippedRunFallbackApprovalSurvivesOnlyUnchangedRevision(t *testing.T) {
	layers := repoDefaultsLayers(t)
	for name, wants := range map[string][]string{
		"_task-run/ohne-refine.md":       {"aktuelle", "Revision je betroffenem Task", "`ja`", "`OHNE_REFINE_REVISION`", "keine Änderung am Dokument", "setzt nicht global", "gilt nicht für andere oder inzwischen geänderte Tasks"},
		"k-task-run.md":                  {"ohne\npassende `OHNE_REFINE_REVISION`", "ohne passende `OHNE_REFINE_REVISION` das"},
		"_task-run/refine-modus.md":      {"passender `OHNE_REFINE_REVISION` gehören nicht zu `REVIEW_TARGETS`"},
		"_task-run/liste-neu-pruefen.md": {"genau für dessen dort bestätigte Revision", "nicht erneut Refine starten oder dieselbe Rückfrage stellen", "Bei anderer Revision die\nFreigabe verwerfen", "`REFINE` selbst bleibt unverändert", "und keine passende Freigabe", "Freigegebene Tasks nicht erneut mitprüfen", "Mit `norefine` bleibt es ohne Refine, nicht ohne Warten und Neulesen"},
	} {
		text := mustResolveDoc(t, layers, "k-playbook:/commands/"+name).Content
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s: fallback approval transition missing %q", name, want)
			}
		}
	}
}
