package project

import (
	"context"
	"testing"
)

func TestReview235WaveBarrierDoesNotAdmitLaterSuccessor(t *testing.T) {
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	p := store.docs["user/tester/tasks/001-verbund.md"]
	store.put("user/tester/tasks/004-subtask-c.md", splitHeaderFields(composeTask("004", "C", "", "Teil C."), map[string]any{"subtask-of": "001-verbund.md", "after": []string{"003-subtask-b.md"}, "paths": []string{"c"}}))
	store.put("user/tester/tasks/001-verbund.md", splitHeaderFields(p.content, map[string]any{"subtasks": []string{"002-subtask-a.md", "003-subtask-b.md", "004-subtask-c.md"}}))
	for _, typ := range []string{"started", "done"} {
		if _, err := splitSend(t, u, ref, h, SplitEventData{Type: typ, Subtask: "002-subtask-a.md"}); err != nil {
			t.Fatal(err)
		}
	}
	splitValidateTest(t, u, ref, root, h, context.Background())
	for _, typ := range []string{"started", "done"} {
		if _, err := splitSend(t, u, ref, h, SplitEventData{Type: typ, Subtask: "003-subtask-b.md"}); err != nil {
			t.Fatal(err)
		}
	}
	writes := len(store.writes)
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "004-subtask-c.md"}); err == nil {
		t.Fatal("later wave started without its barrier")
	}
	if len(store.writes) != writes {
		t.Fatal("rejected start wrote")
	}
}
