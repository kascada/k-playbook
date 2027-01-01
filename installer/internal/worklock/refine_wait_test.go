package worklock

import (
	"context"
	"testing"
	"time"
)

func TestRunWaitsForRefineRelease(t *testing.T) {
	lock, _ := newLock(t)
	target := []string{"ordinary"}
	first, err := lock.RefineAcquire("", Holder{}, target)
	if err != nil {
		t.Fatal(err)
	}
	waiting := make(chan struct{})
	done := make(chan Result, 1)
	errs := make(chan error, 1)
	go func() {
		close(waiting)
		r, err := lock.Wait(context.Background(), "", Holder{Targets: target}, time.Second, time.Millisecond)
		done <- r
		errs <- err
	}()
	<-waiting
	// A live lease must still prevent any grant before its explicit release.
	if busy, err := lock.Acquire("", Holder{Targets: target}); err != nil || busy.State != StateBusy {
		t.Fatal(busy, err)
	}
	if _, err := lock.RefineRelease(first.Token); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.State != StateAcquired {
		t.Fatal(r)
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
}

func TestOpposingWaitCancellation(t *testing.T) {
	for _, first := range []string{"run", "refine"} {
		t.Run(first, func(t *testing.T) {
			lock, _ := newLock(t)
			targets := []string{"a"}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			var result Result
			var err error
			if first == "run" {
				mustAcquire(t, lock, "", Holder{Targets: targets})
				result, err = lock.RefineWait(ctx, "", Holder{}, targets, time.Second, time.Millisecond)
			} else {
				if _, err := lock.RefineAcquire("", Holder{}, targets); err != nil {
					t.Fatal(err)
				}
				result, err = lock.Wait(ctx, "", Holder{Targets: targets}, time.Second, time.Millisecond)
			}
			if err != context.Canceled || result.State != StateBusy {
				t.Fatal(result, err)
			}
		})
	}
}

func TestRefineUnrelatedRunAndReentrantTargets(t *testing.T) {
	lock, _ := newLock(t)
	run := mustAcquire(t, lock, "", Holder{Targets: []string{"a"}})
	if other, err := lock.RefineAcquire("", Holder{}, []string{"b"}); err != nil || other.State != StateAcquired {
		t.Fatal(other, err)
	}
	again := mustAcquire(t, lock, run.Token, Holder{})
	if !again.Reentrant {
		t.Fatal(again)
	}
	status, err := lock.Status()
	if err != nil || status.Holder == nil || len(status.Holder.Targets) != 1 || status.Holder.Targets[0] != "a" {
		t.Fatal(status, err)
	}
	blocked, err := lock.RefineAcquire("", Holder{}, []string{"a"})
	if err != nil || blocked.State != StateBusy {
		t.Fatal(blocked, err)
	}
}
