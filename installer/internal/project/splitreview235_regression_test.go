package project

import (
	"context"
	"testing"
)

func TestReview235CompletedParentInventory(t *testing.T) {
	u, store, ref := completedSplitMoveFixture(t)
	file, parent, _, _, err := u.splitLoad(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Done(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	if _, err := u.splitInventory(context.Background()); err != nil {
		t.Fatalf("closing valid parent breaks remaining inventory: %v", err)
	}
	for _, child := range parent.header.Subtasks {
		if _, ok := store.docs["user/tester/tasks/"+child]; ok {
			t.Fatalf("child remains open: %s", child)
		}
		if _, ok := store.docs["user/tester/tasks/done/"+child]; !ok {
			t.Fatalf("child not archived: %s", child)
		}
	}
	if _, err := u.Reopen(context.Background(), "keph:/user/tester/tasks/done/"+file); err != nil {
		t.Fatal(err)
	}
	if _, err := u.splitStatus(context.Background(), ref, nil); err != nil {
		t.Fatalf("reopened parent breaks inventory: %v", err)
	}
}

func TestReview235DependentRetry(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	splitValidateTest(t, u, ref, root, h, context.Background())
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: "003-subtask-b.md"})
	splitValidateTest(t, u, ref, root, h, context.Background())
	splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: "003-subtask-b.md"})
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err != nil {
		t.Fatalf("retry rejected before repair can run: %v", err)
	}
}

func TestReview235DependentParallelWave(t *testing.T) {
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	// Add a third independent member of the second wave.
	p := store.docs["user/tester/tasks/001-verbund.md"]
	store.put("user/tester/tasks/004-subtask-c.md", splitHeaderFields(composeTask("004", "C", "", "Teil C."), map[string]any{"subtask-of": "001-verbund.md", "after": []string{"002-subtask-a.md"}, "paths": []string{"c"}}))
	store.put("user/tester/tasks/001-verbund.md", splitHeaderFields(p.content, map[string]any{"subtasks": []string{"002-subtask-a.md", "003-subtask-b.md", "004-subtask-c.md"}}))
	for _, e := range []SplitEventData{{Type: "started", Subtask: "002-subtask-a.md"}, {Type: "done", Subtask: "002-subtask-a.md"}} {
		if _, err := splitSend(t, u, ref, h, e); err != nil {
			t.Fatal(err)
		}
	}
	splitValidateTest(t, u, ref, root, h, context.Background())
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err != nil {
		t.Fatal(err)
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "004-subtask-c.md"}); err != nil {
		t.Fatalf("valid same-wave C rejected: %v", err)
	}
}
