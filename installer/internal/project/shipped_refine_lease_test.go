package project

import (
	"strings"
	"testing"
)

func TestShippedRefineLeaseContract(t *testing.T) {
	layers := repoDefaultsLayers(t)
	for name, wants := range map[string][]string{
		"k-task-refine.md":               {"_task-refine/lease.md", "für alle", "wartet auf einen laufenden Run oder Refine"},
		"_task-refine/gruppen.md":        {"_task-refine/lease.md", "beide Aufrufer", "nicht die Gruppen", "erst nach allen Rückgaben"},
		"_task-refine/lease.md":          {"k_playbook_refine_lease", "atomar als Satz", "refine_running", "run_running", "REFINE_TOKEN", "auch ohne Warten", "inzwischen", "foreign_change", "action: \"check\"", "action: \"release\"", "solange noch eine", "kein stilles Nehmen", "--target", "Keine weiteren Ziele"},
		"_task-run/refine-modus.md":      {"_task-refine/lease.md", "Vor Gruppenstart", "freigegeben", "Keine neue Arbeit"},
		"k-task-run.md":                  {"`targets` = alle `TASK_REF`", "jedem `acquire` und `wait`", "auch mit `norefine`", "Refine-Lease muss vorher freigegeben"},
		"_task-run/sperre.md":            {"reason: refine_running", "`target` und `holder`", "denselben `targets`", "--target <TASK_REF>", "keine", "liste-neu-pruefen.md"},
		"_task-run/liste-neu-pruefen.md": {"aktuellen Prüfstatus", "reason: refine_running", "vor dem eigenen ersten", "Sperre freigeben", "niemals Refine unter der Run-Sperre"},
	} {
		text := mustResolveDoc(t, layers, "k-playbook:/commands/"+name).Content
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s: Lease-Vertrag fehlt: %q", name, want)
			}
		}
	}
}
