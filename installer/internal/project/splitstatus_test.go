package project

import (
	"context"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestSplitStatusInitialAndQuotedEvents(t *testing.T) {
	store := newFakeDocStore("tester")
	u := splitTestDocs(t, store)
	made, err := u.taskSplitWith(context.Background(), splitTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	got, err := u.splitStatus(context.Background(), made.Parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ready) != 2 || got.Finished || !got.FrameConfirmed || got.BudgetRemaining != 2 {
		t.Fatalf("%+v", got)
	}
	events, err := splitEventLines("```\n<!-- k-task-split: event broken -->\n```\n")
	if err != nil || len(events) != 0 {
		t.Fatal(events, err)
	}
}

func TestSplitStatusHolderResume(t *testing.T) {
	for _, same := range []bool{false, true} {
		holder := &worklock.HolderView{Number: 1}
		r := &splitRun{tasks: map[string]*SplitSubtaskStatus{"002-subtask-a.md": {Name: "002-subtask-a.md", State: "running", Attempts: 1, Paths: []string{"a"}, Holder: holder}}, order: []string{"002-subtask-a.md"}, validation: -1, paths: -1, review: -1, intent: -1}
		current := &worklock.HolderView{Number: 2}
		if same {
			current = holder
		}
		got := r.status("keph:/user/tester/tasks/001-parent.md", 1, current)
		if same && (got.Subtasks[0].State != "running" || len(got.Running) != 1) {
			t.Fatal(got)
		}
		if !same && (got.Subtasks[0].State != "unclear" || !got.AskUser || len(got.Ready) != 0) {
			t.Fatal(got)
		}
	}
}

func TestSplitStatusRejectsDamagedEvent(t *testing.T) {
	if _, err := splitEventLines("<!-- k-task-split: event {} -->"); err != nil {
		t.Fatal(err)
	}
	if _, err := splitEventLines("<!-- k-task-split: event {} "); err == nil || !strings.Contains(err.Error(), "beschädigte") {
		t.Fatal(err)
	}
}
