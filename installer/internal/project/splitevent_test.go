package project

import (
	"context"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func splitRunFixture(t *testing.T, dependent bool) (*UserDocs, *fakeDocStore, string, *worklock.HolderView) {
	t.Helper()
	store := newFakeDocStore("tester")
	u := splitTestDocs(t, store)
	o := splitTestOptions()
	if dependent {
		o.Subtasks[1].After = []string{"a"}
	}
	made, err := u.taskSplitWith(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return u, store, made.Parent, &worklock.HolderView{Number: 1}
}
func splitSend(t *testing.T, u *UserDocs, ref string, h *worklock.HolderView, e SplitEventData) (SplitStatusResult, error) {
	t.Helper()
	all, err := u.splitInventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, d, err := u.splitTarget(ref, all)
	if err != nil {
		t.Fatal(err)
	}
	return u.splitEvent(context.Background(), SplitEventOptions{Ref: ref, SinceRevision: d.revision, Event: e}, h)
}
func TestSplitEventsTransitionsAndNoClaimedGreen(t *testing.T) {
	u, store, ref, h := splitRunFixture(t, true)
	for _, e := range []SplitEventData{{Type: "started", Subtask: "003-subtask-b.md"}, {Type: "done", Subtask: "002-subtask-a.md"}, {Type: "wave-validated", Green: true}, {Type: "wave-validated"}} {
		count := len(store.writes)
		if _, err := splitSend(t, u, ref, h, e); err == nil {
			t.Fatal("accepted", e)
		}
		if len(store.writes) != count {
			t.Fatal("invalid transition wrote")
		}
	}
	got, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Running) != 1 || got.Subtasks[0].Attempts != 1 || !got.FrameConfirmed {
		t.Fatal(got)
	}
	if _, err := splitSend(t, u, ref, &worklock.HolderView{Number: 2}, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
		t.Fatal("foreign start")
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"}); err != nil {
		t.Fatal(err)
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
		t.Fatal("started without wave validation")
	}
}

func TestSplitReplacementBudgetAndSuccessor(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
	send := func(e SplitEventData) SplitStatusResult {
		t.Helper()
		got, err := splitSend(t, u, ref, h, e)
		if err != nil {
			t.Fatal(e, err)
		}
		return got
	}
	for i := 0; i < 2; i++ {
		if i > 0 {
			send(SplitEventData{Type: "retry", Subtask: "002-subtask-a.md"})
		}
		send(SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
		send(SplitEventData{Type: "failed", Subtask: "002-subtask-a.md"})
		splitValidateTest(t, u, ref, root, h, context.Background())
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "retry", Subtask: "002-subtask-a.md"}); err == nil {
		t.Fatal("third try")
	}
	draft := &SplitDraft{Name: "repair", Title: "Reparatur", Body: "Teil reparieren.\n\n## Ziel\n\nRepariert.\n"}
	got := send(SplitEventData{Type: "new-subtask", Replaces: "002-subtask-a.md", Draft: draft})
	if got.BudgetUsed != 1 || got.Subtasks[0].State != "superseded" || len(got.Ready) != 1 || got.Ready[0] != "004-subtask-repair.md" {
		t.Fatalf("%+v", got)
	}
	send(SplitEventData{Type: "started", Subtask: "004-subtask-repair.md"})
	send(SplitEventData{Type: "done", Subtask: "004-subtask-repair.md"})
	got = splitValidateTest(t, u, ref, root, h, context.Background())
	if len(got.Ready) != 1 || got.Ready[0] != "003-subtask-b.md" {
		t.Fatal(got)
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"}); err == nil {
		t.Fatal("superseded started")
	}
}

func TestSplitUserAnswerAbortedDoesNotConsumeBudget(t *testing.T) {
	u, _, ref, h := splitRunFixture(t, false)
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"}); err != nil {
		t.Fatal(err)
	}
	next := &worklock.HolderView{Number: 2}
	got, err := splitSend(t, u, ref, next, SplitEventData{Type: "user-answer", Subtask: "002-subtask-a.md", Answer: "ended", Message: "Nutzer bestätigt das Ende"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Subtasks[0].Attempts != 0 || got.Subtasks[0].State != "aborted" {
		t.Fatal(got)
	}
	if _, err := splitSend(t, u, ref, next, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"}); err != nil {
		t.Fatal(err)
	}
}

func TestSplitCompletionGateAndStaleEvidence(t *testing.T) {
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	if _, err := u.Done(context.Background(), ref); err == nil {
		t.Fatal("unfinished parent closed")
	}
	for _, name := range []string{"002-subtask-a.md", "003-subtask-b.md"} {
		if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: name}); err != nil {
			t.Fatal(err)
		}
		if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "done", Subtask: name}); err != nil {
			t.Fatal(err)
		}
		splitValidateTest(t, u, ref, root, h, context.Background())
	}
	_, _, _, _, err := u.splitLoad(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "review", Message: "reviewed"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "intent", Intent: true, Message: "intent met"})
	got, err := u.splitStatus(context.Background(), ref, h)
	if err != nil || !got.Finished {
		t.Fatal(got, err)
	}
	child := store.docs["user/tester/tasks/002-subtask-a.md"]
	store.put("user/tester/tasks/002-subtask-a.md", child.content+"\nNachträgliche Änderung.\n")
	if _, err := u.Done(context.Background(), ref); err == nil {
		t.Fatal("stale evidence closed")
	}
	store.put("user/tester/tasks/002-subtask-a.md", child.content)
	if _, err := u.Done(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	ordinary := store.put("user/tester/tasks/010-ordinary.md", composeTask("010", "Einzeln", "", "Ein Auftrag."))
	_ = ordinary
	if _, err := u.Done(context.Background(), "keph:/user/tester/tasks/010-ordinary.md"); err != nil {
		t.Fatal(err)
	}
}

func TestSplitHolderProofStates(t *testing.T) {
	for _, state := range []string{worklock.OrphanedYes, worklock.OrphanedNo, worklock.OrphanedUncertain} {
		r := &splitRun{tasks: map[string]*SplitSubtaskStatus{"002-subtask-a.md": {Name: "002-subtask-a.md", State: "running", Attempts: 1, Paths: []string{"a"}, Holder: &worklock.HolderView{Number: 1}}}, order: []string{"002-subtask-a.md"}, validation: -1, paths: -1, review: -1, intent: -1}
		got := r.statusWithProbe("keph:/user/tester/tasks/001-parent.md", 1, &worklock.HolderView{Number: 2}, func(*worklock.HolderView) (string, string) { return state, "test" })
		switch state {
		case worklock.OrphanedYes:
			if got.Subtasks[0].State != "aborted" || got.Subtasks[0].Attempts != 0 || len(got.Ready) != 1 {
				t.Fatal(got)
			}
		case worklock.OrphanedNo:
			if got.Subtasks[0].State != "running" || len(got.Ready) != 0 {
				t.Fatal(got)
			}
		default:
			if got.Subtasks[0].State != "unclear" || !got.AskUser {
				t.Fatal(got)
			}
		}
	}
}

func TestSplitForeignRevisionDoesNotWrite(t *testing.T) {
	u, store, ref, h := splitRunFixture(t, false)
	_, parent, _, _, err := u.splitLoad(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	store.put("user/tester/tasks/001-verbund.md", parent.content+"\nFremde Notiz.\n")
	writes := len(store.writes)
	_, err = u.splitEvent(context.Background(), SplitEventOptions{Ref: ref, SinceRevision: parent.revision, Event: SplitEventData{Type: "decision", Message: "test"}}, h)
	if err == nil || len(store.writes) != writes {
		t.Fatal("foreign revision accepted", err)
	}
}

func TestSplitParallelPathsAndRepeatedRepairBudget(t *testing.T) {
	u, store, ref, h, root := splitValidationFixture(t, `["false"]`)
	b := "user/tester/tasks/003-subtask-b.md"
	store.put(b, splitHeaderFields(store.docs[b].content, map[string]any{"after": []string{}}))
	send := func(e SplitEventData) SplitStatusResult {
		t.Helper()
		got, err := splitSend(t, u, ref, h, e)
		if err != nil {
			t.Fatal(e, err)
		}
		return got
	}
	send(SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "path-assigned", Subtask: "003-subtask-b.md", Paths: []string{"a"}}); err == nil {
		t.Fatal("concurrent path assigned")
	}
	send(SplitEventData{Type: "failed", Subtask: "002-subtask-a.md"})
	current := "002-subtask-a.md"
	for generation := 0; generation < 3; generation++ {
		if generation > 0 {
			send(SplitEventData{Type: "started", Subtask: current})
			send(SplitEventData{Type: "failed", Subtask: current})
		}
		splitValidateTest(t, u, ref, root, h, context.Background())
		send(SplitEventData{Type: "retry", Subtask: current})
		send(SplitEventData{Type: "started", Subtask: current})
		send(SplitEventData{Type: "failed", Subtask: current})
		splitValidateTest(t, u, ref, root, h, context.Background())
		e := SplitEventData{Type: "new-subtask", Replaces: current, Draft: &SplitDraft{Name: "repair", Title: "Reparatur", Body: "Teil reparieren.\n\n## Ziel\n\nRepariert.\n"}}
		if generation == 2 {
			if _, err := splitSend(t, u, ref, h, e); err == nil {
				t.Fatal("budget exceeded")
			}
			break
		}
		got := send(e)
		current = got.Subtasks[len(got.Subtasks)-1].Name
	}
}
