package project

import (
	"strings"
	"testing"
)

// Die Anweisungen zu git-surgeon (Task 212): Der immer geltende Teil nennt
// den Skill beim Namen, die drei Stufen der Subkommandos und den Verweis auf
// die Anweisung auf Abruf; diese trägt die Einzelheiten, den Ablauf der
// Sperre des Arbeitsbaums und die fremde Installation. Beide sagen, dass die
// Regeln nur den Gebrauch von git-surgeon betreffen.
func TestDefaultsGitSurgeonAnweisungen(t *testing.T) {
	for file, needles := range map[string][]string{
		"instructions/always/420-git-surgeon.md": {
			"über den Skill `git-surgeon`", "`git add -A`", "Für den Gebrauch von git-surgeon gilt",
			"`hunks`, `show`, `stage`, `unstage`, `commit`",
			"`discard`", "`undo-file`", "`commit-to`", "`fold`, `amend`, `reword`", "`squash`, `split`, `move`",
			"nie auf gepushten Commits", "Sperre\n  des Arbeitsbaums",
			"`git-surgeon update`", "`git-surgeon install-skill`", "arbeitest du mit git weiter",
			"`k-playbook:/instructions/on-demand/git-surgeon.md`",
		},
		"instructions/on-demand/git-surgeon.md": {
			"title: \"git-surgeon\"", "description: \"",
			"betreffen nur den Gebrauch von git-surgeon",
			"`k_playbook_lock`", "`action: acquire`", "`purpose`", "`session`", "`Sitzung:`",
			"`state: acquired`", "`token`", "`action: release`", "`state: busy`", "`holder`",
			"Ein Sub-Agent eines `/k-task-run`-Laufs nimmt die Sperre nicht selbst",
			"`k-playbook:/commands/k-task-run.md`", "Sie hält keine Sitzung ab, die sie nicht nimmt",
			"Binärdateien", "`git add -N <datei>`", "leeren Index", "steht das Repo im Rebase", "liest du `hunks` neu",
			"Fremde Installation", "`k-playbook git-surgeon --check`",
		},
		"instructions/always/README.md":        {"- `420-git-surgeon.md`:", "`on-demand/git-surgeon.md`"},
		"instructions/on-demand/k-playbook.md": {"`~/.local/bin/git-surgeon`", "`k-playbook:/instructions/always/420-git-surgeon.md`"},
	} {
		text := readRepoDefault(t, file)
		for _, needle := range needles {
			if !strings.Contains(text, needle) {
				t.Errorf("%s enthält %q nicht", file, needle)
			}
		}
	}
}
