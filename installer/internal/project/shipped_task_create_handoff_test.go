package project

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The workflow is shipped as instructions, not executable Go. These checks
// guard the shared handoff contract without creating tasks or running a client.
func TestTaskCreateHandoffContract(t *testing.T) {
	layers := repoDefaultsLayers(t)
	for _, c := range []struct {
		name, command string
		clauses       []string
	}{
		{"opt-in background review", "k-task-create.md", []string{"Ja / ja, mit Refine im Hintergrund / anpassen", "Bei einem schlichten „ja“ startet Create kein Refine"}},
		{"light auto-review", "k-task-create.md", []string{"oder `LIGHT = ja` liest und befolgt", "hintergrund-refine.md"}},
		{"only final run triggers execution", "k-task-create.md", []string{"das letzte Wort des Arguments `run`", "das letzte verbleibende Wort `light`", "Ohne `RUN = ja`:** Nie an Run übergeben"}},
		{"reviewed and unreviewed handoff", "k-task-create.md", []string{"auf seinen Abschluss und die Freigabe seiner Lease warten", "wie ohne vorgezogene Prüfung", "Ist es geprüft, prüft er es nicht erneut", "Ist es ungeprüft, prüft er selbst", "ohne `norefine`"}},
		{"questions and frames block execution", "k-task-create.md", []string{"Offene Refine-Rückfragen", "halten die Übergabe auf", "Nötige Rahmenbestätigungen bleiben in jedem Fall Pflicht"}},
		{"lease around background review", "_task-create/hintergrund-refine.md", []string{"genau den neuen Task", "vor dem Start", "die Lease bis zur letzten Rückgabe", "kein Moderator mehr schreiben kann", "Ohne sichere Freigabe kein Run"}},
		{"failure is not a waiver", "_task-run/ohne-refine.md", []string{"zählt nicht als eigener Refine-Versuch dieses Runs", "nach dem eigenen automatischen Refine dieses Runs", "Bei einer noch offenen Refine-Rückfrage nicht"}},
		{"one fallback question", "k-task-run.md", []string{"und fragt einmal"}},
		{"direct run flags", "k-task-run.md", []string{"Standard ist `REFINE = ja`", "ändert nichts", "Mit `norefine`", "entfällt das Refine ganz, auch die Rückfrage"}},
		{"revision-bound consent", "_task-run/ohne-refine.md", []string{"Nur für diesen gezeigten Stand", "und diesen Lauf", "erneutes Nehmen der Run-Sperre", "`nein` — abbrechen", "`zuerst reviewen` — abbrechen", "ersetzt keine Rahmenbestätigung"}},
		{"same revision is not asked twice", "_task-run/liste-neu-pruefen.md", []string{"nicht erneut Refine starten oder dieselbe Rückfrage stellen", "Bei anderer Revision die Freigabe verwerfen"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := mustResolveDoc(t, layers, "k-playbook:/commands/"+c.command)
			if len(got.Problems) != 0 {
				t.Fatalf("%s: %v", c.command, got.Problems)
			}
			text := strings.Join(strings.Fields(got.Content), " ")
			for _, clause := range c.clauses {
				if !strings.Contains(text, clause) {
					t.Errorf("%s: missing %q", c.command, clause)
				}
			}
		})
	}
}

func TestTaskSplitEntryToolPermissions(t *testing.T) {
	common := []string{
		"Read", "Glob", "Grep", "Task", "Agent",
		"mcp__k-playbook__k_playbook_briefing",
		"mcp__k-playbook__k_playbook_doc_read",
		"mcp__k-playbook__k_playbook_doc_list",
		"mcp__k-playbook__k_playbook_task_split",
		"mcp__k-playbook__k_playbook_split_status",
		"mcp__k-playbook__k_playbook_refine_lease",
	}
	for _, entry := range []struct {
		name  string
		extra []string
	}{
		{name: "k-task-split.md"},
		{name: "k-task-create.md", extra: []string{
			"Bash", // Preserve the single-task Create-to-Run snapshot permission.
			"mcp__k-playbook__k_playbook_task_create",
			"mcp__k-playbook__k_playbook_doc_grep",
			"mcp__k-playbook__k_playbook_doc_replace",
			"mcp__k-playbook__k_playbook_doc_set_field",
			"mcp__k-playbook__k_playbook_notify",
			"mcp__kephalaion__read",
		}},
	} {
		t.Run(entry.name, func(t *testing.T) {
			body, ok := strings.CutPrefix(readRepoShare(t, "commands/"+entry.name), "---\n")
			frontmatter, _, closed := strings.Cut(body, "\n---\n")
			if !ok || !closed {
				t.Fatal("missing command frontmatter")
			}
			var config struct {
				AllowedTools []string `yaml:"allowed-tools"`
			}
			if err := yaml.Unmarshal([]byte(frontmatter), &config); err != nil {
				t.Fatal(err)
			}
			want := append(slices.Clone(common), entry.extra...)
			slices.Sort(want)
			slices.Sort(config.AllowedTools)
			if !slices.Equal(config.AllowedTools, want) {
				t.Errorf("allowed-tools = %q, want %q", config.AllowedTools, want)
			}
		})
	}
}

func TestTaskSplitCommandDelivery(t *testing.T) {
	hull := readRepoShare(t, "commands/k-task-split.md")
	match := regexp.MustCompile("Der Text dieses Commands steht unter `(k-playbook:/commands/[^`]+)`").FindStringSubmatch(hull)
	if len(match) != 2 || match[1] != "k-playbook:/commands/k-task-split.md" || !strings.Contains(hull, "$ARGUMENTS") {
		t.Fatal("split hull must reference the shipped command and forward its arguments")
	}
	layers := repoDefaultsLayers(t)
	for _, c := range []struct {
		ref     string
		clauses []string
	}{
		{match[1], []string{"mode: new", "`convert`", "`detach`", "Block 1", "volle Validierung", "Parallel sub-agent permissions (M2)", "vor dem Start die Lease", "Erst nach Zustimmung mit denselben bestätigten Eingaben einmal ohne `dryRun` anwenden"}},
		{"k-playbook:/commands/k-task-create.md", []string{"Nur bei `LIGHT = nein`", "Nur bei geeignetem Zuschnitt die Aufteilung begründet als Alternative", "Erst bei ausdrücklicher Zustimmung zum Vorschlag `" + match[1] + "` lesen", "`RUN = ja` nur aus dem ursprünglichen Aufruf übernehmen", "Der Wechsel zum Split-Entwurf ist keine Zustimmung zum Anwenden", "fällt erst in Block 1", "Bei `LIGHT = ja`, ungeeignetem Zuschnitt oder Ablehnung unverändert mit dem gewöhnlichen Create-Ablauf fortfahren", "genau ein Aufruf: `k_playbook_task_create` ohne `dryRun`"}},
		{"k-playbook:/commands/k-task-refine.md", []string{"Bei `subtasks` im Frontmatter folgt der Hauptkontext", "statt der Einzelziel-Prüfung"}},
		{"k-playbook:/commands/k-task-run.md", []string{"**Nur `subtasks` im Frontmatter**", "Kein Feld: unverändert einzeln weiter"}},
	} {
		t.Run(c.ref, func(t *testing.T) {
			got := mustResolveDoc(t, layers, c.ref)
			if got.Disabled || len(got.Problems) != 0 {
				t.Fatalf("disabled=%t, problems=%v", got.Disabled, got.Problems)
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
