package project

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestSplit242ReviewAppendPreservesFrame(t *testing.T) {
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	ctx := context.Background()
	name := strings.TrimPrefix(ref, "keph:/")
	before := store.docs[name]
	_, sum, err := SplitFrame(before.content)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := u.Append(ctx, ref, "---\n\n## Review-Log (2026-12-31)\n\nGemeinsam geprüft.", DocEditOptions{SinceRevision: before.revision})
	if err != nil {
		t.Fatal(err)
	}
	after := store.docs[name]
	if !strings.Contains(after.content, "\n---\n\n## Review-Log") {
		t.Fatal("real append separator missing")
	}
	_, got, err := SplitFrame(after.content)
	if err != nil || got != sum {
		t.Fatalf("review changed frame: %s %s %v", sum, got, err)
	}
	status, err := u.splitStatus(ctx, ref, h)
	if err != nil || !status.FrameConfirmed || edited.Revision != status.Revision {
		t.Fatalf("%+v %v", status, err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	splitValidateTest(t, u, ref, root, h, ctx)
	p := store.docs[name]
	store.put(name, strings.Replace(p.content, `Full validation commands: ["true"]`, `Full validation commands: ["true", "true"]`, 1))
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
		t.Fatal("changed frame admitted start")
	}
	p = store.docs[name]
	if _, err := u.splitValidate(ctx, root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h); err == nil {
		t.Fatal("changed frame admitted validation")
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "frame-confirmed", Message: "new frame approved"})
	status = splitValidateTest(t, u, ref, root, h, ctx)
	if !status.FrameConfirmed || status.Validation == nil || !status.Validation.Green {
		t.Fatalf("%+v", status)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"})
}

// A goroutine deadline detects flock self-waits, which context cancellation
// alone cannot interrupt. The fake store is only accessed by that goroutine.
func split242Deadline(t *testing.T, run func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); run() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Via call did not return under real lock")
	}
}

func TestSplit242ViaLockLifecycle(t *testing.T) {
	split242Deadline(t, func() {
		u, store, ref, _, root := splitValidationFixture(t, `["true"]`)
		ctx := context.Background()
		open := func(string) (*UserDocs, error) { return u, nil }
		lock := worklock.New(root)
		holder := worklock.Holder{Session: "task242", Client: "opencode", Process: worklock.FindHolder(), Targets: []string{ref}}
		lease, err := lock.RefineAcquire("", holder, []string{ref})
		if err != nil || lease.State != worklock.StateAcquired {
			t.Error(lease, err)
			return
		}
		busy, err := lock.Acquire("", holder)
		if err != nil || busy.State != worklock.StateBusy {
			t.Error(busy, err)
			return
		}
		status, err := SplitStatusVia(ctx, root, SplitStatusOptions{Ref: ref}, open)
		if err != nil || !status.RefineRunning || len(status.Ready) != 0 {
			t.Error(status, err)
			return
		}
		if _, err = lock.RefineRelease(lease.Token); err != nil {
			t.Error(err)
			return
		}
		held, err := lock.Acquire("", holder)
		if err != nil || held.State != worklock.StateAcquired {
			t.Error(held, err)
			return
		}
		defer lock.Release(held.Token, false, 0)
		busy, err = lock.RefineAcquire("", holder, []string{ref})
		if err != nil || busy.State != worklock.StateBusy {
			t.Error(busy, err)
			return
		}
		name := strings.TrimPrefix(ref, "keph:/")
		event := func(token string, e SplitEventData) (SplitStatusResult, error) {
			return SplitEventVia(ctx, root, SplitEventOptions{Ref: ref, Token: token, SinceRevision: store.docs[name].revision, Event: e}, open)
		}
		validate := func(token string) (SplitStatusResult, error) {
			return SplitValidateVia(ctx, root, SplitValidateOptions{Ref: ref, Token: token, SinceRevision: store.docs[name].revision}, open)
		}
		writes := len(store.writes)
		if _, err := event("invalid", SplitEventData{Type: "frame-confirmed", Message: "yes"}); err == nil {
			t.Error("invalid token wrote event")
			return
		}
		if _, err := validate("invalid"); err == nil {
			t.Error("invalid token validated")
			return
		}
		if len(store.writes) != writes {
			t.Error("invalid token wrote")
			return
		}
		for _, e := range []SplitEventData{{Type: "frame-confirmed", Message: "approved"}, {Type: "started", Subtask: "002-subtask-a.md"}, {Type: "done", Subtask: "002-subtask-a.md"}} {
			before := store.docs[name].revision
			status, err = event(held.Token, e)
			if err != nil || status.Revision <= before || status.RefineRunning || !status.FrameConfirmed {
				t.Error(status, err)
				return
			}
		}
		status, err = validate(held.Token)
		if err != nil || status.Validation == nil || !status.Validation.Green || status.RefineRunning {
			t.Error(status, err)
			return
		}
		// Verify status still sees leases for this split while an unrelated run holds
		// the worktree lock, instead of assuming every held lock excludes all leases.
		if _, err = lock.Release(held.Token, false, 0); err != nil {
			t.Error(err)
			return
		}
		writes = len(store.writes)
		if _, err := event(held.Token, SplitEventData{Type: "decision", Message: "lost"}); err == nil {
			t.Error("lost token wrote event")
			return
		}
		if _, err := validate(held.Token); err == nil {
			t.Error("lost token validated")
			return
		}
		if len(store.writes) != writes {
			t.Error("lost token wrote")
			return
		}
		holder.Targets = []string{"keph:/user/tester/tasks/999-other.md"}
		other, err := lock.Acquire("", holder)
		if err != nil || other.State != worklock.StateAcquired {
			t.Error(other, err)
			return
		}
		defer lock.Release(other.Token, false, 0)
		lease, err = lock.RefineAcquire("", holder, []string{ref})
		if err != nil || lease.State != worklock.StateAcquired {
			t.Error(lease, err)
			return
		}
		defer lock.RefineRelease(lease.Token)
		status, err = event(other.Token, SplitEventData{Type: "decision", Message: "status snapshot"})
		if err != nil || !status.RefineRunning || len(status.Ready) != 0 {
			t.Error(status, err)
		}
	})
}
