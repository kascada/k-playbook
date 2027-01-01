package project

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestSplit243DirectFailureBlocksTransitions(t *testing.T) {
	const a, b = "002-subtask-a.md", "003-subtask-b.md"
	for _, tc := range []struct {
		name  string
		prior bool
		event SplitEventData
	}{
		{"retry-before-first-check", false, SplitEventData{Type: "retry", Subtask: a}},
		{"retry-on-resume-with-only-older-check", true, SplitEventData{Type: "retry", Subtask: a}},
		{"replacement-with-only-older-check", true, SplitEventData{Type: "new-subtask", Replaces: a, Draft: &SplitDraft{Name: "repair", Title: "Repair", Body: "Repair A.\n\n## Ziel\n\nA liefern.\n"}}},
		{"independent-follow-up", false, SplitEventData{Type: "started", Subtask: b}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, store, ref, h, root := controllerFixture(t, `["false"]`)
			ctx := context.Background()
			fail := func() {
				splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: a})
				splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: a})
			}
			if tc.prior && tc.event.Type == "retry" {
				// An older red check exists but the unchanged-byte retry was itself aborted.
				fail()
				splitValidateTest(t, u, ref, root, h, ctx)
				splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a})
				splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: a})
				h = &worklock.HolderView{Number: 2}
				splitSendOK(t, u, ref, h, SplitEventData{Type: "user-answer", Subtask: a, Answer: "ended", Message: "No writer remains"})
			} else if tc.prior {
				fail()
				splitValidateTest(t, u, ref, root, h, ctx)
				splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a})
			}
			fail()
			h = &worklock.HolderView{Number: 3}
			_, p, _, _, err := u.splitLoad(ctx, ref)
			if err != nil {
				t.Fatal(err)
			}
			before, err := u.splitStatus(ctx, ref, h)
			if err != nil || !before.ValidationRequired || len(before.Ready) != 0 {
				t.Fatalf("status does not report the missing check: %+v %v", before, err)
			}
			n, writes := len(store.docs), len(store.writes)
			if _, err := splitSend(t, u, ref, h, tc.event); err == nil {
				t.Error("transition admitted without validation of the immediately previous quiescent wave")
			}
			_, after, _, _, err := u.splitLoad(ctx, ref)
			if err != nil || after.revision != p.revision || len(store.docs) != n || len(store.writes) != writes {
				t.Fatal("rejected transition changed stored documents", err)
			}
		})
	}
}

func TestSplit243IncompleteOrStaleCheckDoesNotAuthorizeRepair(t *testing.T) {
	const a = "002-subtask-a.md"
	for _, tc := range []struct {
		name, commands                       string
		badPaths, cancel, editTree, editSpec bool
	}{
		{name: "path-failure-skips-program", commands: `["true"]`, badPaths: true},
		{name: "cancelled-program", commands: `["sleep 5"]`, cancel: true},
		{name: "tree-change-after-red", commands: `["false"]`, editTree: true},
		{name: "spec-change-after-red", commands: `["false"]`, editSpec: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, store, ref, h, root := controllerFixture(t, tc.commands)
			ctx := context.Background()
			splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: a})
			if tc.badPaths {
				controllerWrite(t, root, "b/unclaimed", "unexpected")
			}
			splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: a})
			checkCtx := ctx
			if tc.cancel {
				var cancel context.CancelFunc
				checkCtx, cancel = context.WithTimeout(ctx, 300*time.Millisecond)
				defer cancel()
			}
			splitValidateTest(t, u, ref, root, h, checkCtx)
			if tc.editTree {
				controllerWrite(t, root, "a/dirty", "edited after validation")
			}
			if tc.editSpec {
				name := "user/tester/tasks/" + a
				store.put(name, store.docs[name].content+"\nSpecification changed.\n")
			}
			got, err := u.splitStatus(ctx, ref, h)
			if err != nil || !got.ValidationRequired || len(got.Ready) != 0 {
				t.Fatal("status treated incomplete or stale check as current", got, err)
			}
			writes := len(store.writes)
			if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a}); err == nil || len(store.writes) != writes {
				t.Fatal("incomplete or stale check authorized repair", err)
			}
		})
	}
}

func TestSplit243RetryWaitsForParallelWriterEvenAfterFailure(t *testing.T) {
	const a, b = "002-subtask-a.md", "003-subtask-b.md"
	u, store, ref, h, root := controllerFixture(t, `["true"]`)
	ctx := context.Background()
	for _, task := range []string{a, b} {
		splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: task})
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: a})
	writes := len(store.writes)
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a}); err == nil || len(store.writes) != writes {
		t.Fatal("retry admitted with an active parallel writer", err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: b})
	got := splitValidateTest(t, u, ref, root, h, ctx)
	if got.Validation == nil || !got.Validation.Green || got.Subtasks[0].State != "failed" || splitContains(got.Ready, "004-subtask-finish.md") {
		t.Fatal("green check released dependent work or erased failure", got)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: a})
}

func TestSplit243RedRepairPreservesEarlierFailedParticipant(t *testing.T) {
	const a, b = "002-subtask-a.md", "003-subtask-b.md"
	u, _, ref, h, root := controllerFixture(t, `["false"]`)
	ctx := context.Background()
	for _, name := range []string{a, b} {
		splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: name})
	}
	for _, name := range []string{a, b} {
		splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: name})
	}
	splitValidateTest(t, u, ref, root, h, ctx)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: a})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: a})
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "retry", Subtask: b}); err == nil {
		t.Fatal("repair of B skipped the check after A returned")
	}
	got := splitValidateTest(t, u, ref, root, h, ctx)
	if got.Validation == nil || got.Validation.Green || got.ValidationRequired || got.Subtasks[1].State != "failed" {
		t.Fatal("expected a current red check with B still failed", got)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: b})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: b})
}

func TestSplit243ValidationProcessStartFailureIsNotRepairEvidence(t *testing.T) {
	const a = "002-subtask-a.md"
	u, store, ref, h, root := controllerFixture(t, `["false"]`)
	ctx := context.Background()
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: a})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: a})
	file, parent, _, _, err := u.splitLoad(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	got, err := u.splitValidateWithShell(ctx, root, SplitValidateOptions{Ref: ref, SinceRevision: parent.revision}, h, filepath.Join(root, "missing-shell"))
	if err != nil || ctx.Err() != nil || got.Validation == nil || got.Validation.Green || len(got.Validation.Commands) != 1 || got.Validation.Commands[0].ExitCode != -1 || len(got.Validation.Problems) == 0 {
		t.Fatal("expected an explicit start failure with a live context", got, err)
	}
	// Also replay a record from a binary that did not attach a Problem to
	// the start failure. The sentinel exit code must fail closed on its own.
	legacy := *got.Validation
	legacy.Problems = nil
	body, err := splitAppendEvents(parent.content, []SplitEventData{*got.PathCheck, legacy})
	if err != nil {
		t.Fatal(err)
	}
	for _, legacyBody := range []string{"", body} {
		if legacyBody != "" {
			store.put("user/tester/tasks/"+file, legacyBody)
		}
		status, err := u.splitStatus(ctx, ref, h)
		if err != nil || !status.ValidationRequired {
			t.Fatal("missing fresh-check requirement after start failure", status, err)
		}
		writes := len(store.writes)
		if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a}); err == nil || len(store.writes) != writes {
			t.Fatal("failed shell start authorized repair", err)
		}
	}
	splitValidateTest(t, u, ref, root, h, ctx)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: a})
}
