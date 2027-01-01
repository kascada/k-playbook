package main

import (
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/project"
)

func TestBriefingWorkListSplitProgress(t *testing.T) {
	var b strings.Builder
	writeBriefingWorkList(&b, "Offene Tasks", "", "tasks", "tester", []project.BriefingDoc{{
		Ref: "keph:/user/tester/tasks/001-parent.md", Title: "Verbund", Progress: "1/2 subtasks erledigt", WaitReason: "Refine läuft",
	}}, 1)
	for _, want := range []string{"Offene Tasks (1)", "001-parent.md  Verbund — 1/2 subtasks erledigt — Refine läuft"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("%q fehlt in %q", want, b.String())
		}
	}
}
