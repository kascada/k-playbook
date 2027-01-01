package worklock

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestRefineRunOrdersAndConcurrentGrant(t *testing.T) {
	for _, kind := range []string{"ordinary", "bundle"} {
		for _, first := range []string{"refine", "run"} {
			t.Run(kind+"/"+first, func(t *testing.T) {
				lock, probe := newLock(t)
				target := []string{"keph:/user/test/tasks/001-" + kind + ".md"}
				run := sessionHolder(probe, 100, RoleSession)
				run.Targets = target
				refine := sessionHolder(probe, 200, RoleSession)
				takeRun := func() (Result, error) { return lock.Acquire("", run) }
				takeRefine := func() (Result, error) { return lock.RefineAcquire("", refine, target) }
				take, oppose := takeRun, takeRefine
				if first == "refine" {
					take, oppose = takeRefine, takeRun
				}
				held, err := take()
				if err != nil || held.State != StateAcquired {
					t.Fatalf("first %+v %v", held, err)
				}
				busy, err := oppose()
				if err != nil || busy.State != StateBusy || busy.Holder == nil {
					t.Fatalf("opponent %+v %v", busy, err)
				}
				if first == "refine" {
					_, err = lock.RefineRelease(held.Token)
				} else {
					_, err = lock.Release(held.Token, false, 0)
				}
				if err != nil {
					t.Fatal(err)
				}
				next, err := oppose()
				if err != nil || next.State != StateAcquired {
					t.Fatalf("after release %+v %v", next, err)
				}
			})
		}
		t.Run(kind+"/simultaneous", func(t *testing.T) {
			wins := map[string]bool{}
			// Alternate which contender reaches the mutex first while both calls are
			// in flight; this deterministically covers both grant directions.
			for _, favoured := range []string{"run", "refine"} {
				for i := 0; i < 20; i++ {
					lock, probe := newLock(t)
					targets := []string{"keph:/user/test/tasks/001-" + kind + ".md"}
					run := sessionHolder(probe, 100, RoleSession)
					run.Targets = targets
					refine := sessionHolder(probe, 200, RoleSession)
					var wg sync.WaitGroup
					wg.Add(2)
					start := make(chan struct{})
					results := make(chan struct {
						name string
						r    Result
						err  error
					}, 2)
					for _, name := range []string{"run", "refine"} {
						go func(name string) {
							defer wg.Done()
							<-start
							if name != favoured {
								time.Sleep(time.Millisecond)
							}
							var r Result
							var err error
							if name == "run" {
								r, err = lock.Acquire("", run)
							} else {
								r, err = lock.RefineAcquire("", refine, targets)
							}
							results <- struct {
								name string
								r    Result
								err  error
							}{name, r, err}
						}(name)
					}
					close(start)
					wg.Wait()
					close(results)
					acquired, busy := 0, 0
					for result := range results {
						if result.err != nil {
							t.Fatal(result.err)
						}
						switch result.r.State {
						case StateAcquired:
							acquired++
							wins[result.name] = true
						case StateBusy:
							busy++
						default:
							t.Fatalf("unexpected %+v", result)
						}
					}
					if acquired != 1 || busy != 1 {
						t.Fatalf("acquired %d busy %d", acquired, busy)
					}
				}
			}
			if !wins["run"] || !wins["refine"] {
				t.Fatalf("both winners not exercised: %v", wins)
			}
		})
	}
}

func TestRefineLifecycleAndOrphans(t *testing.T) {
	lock, probe := newLock(t)
	targets := []string{"a", "b"}
	holder := sessionHolder(probe, 100, RoleSession)
	first, err := lock.RefineAcquire("", holder, targets)
	if err != nil || first.State != StateAcquired {
		t.Fatal(first, err)
	}
	again, err := lock.RefineAcquire(first.Token, holder, []string{"b", "a"})
	if err != nil || !again.Reentrant {
		t.Fatal(again, err)
	}
	if check, err := lock.RefineCheck(first.Token, holder); err != nil || check.State != StateHeld {
		t.Fatal(check, err)
	}
	other, err := lock.RefineAcquire("", Holder{}, []string{"c"})
	if err != nil || other.State != StateAcquired {
		t.Fatal(other, err)
	}
	probe.kill(100)
	taken, err := lock.RefineAcquire("", Holder{}, targets)
	if err != nil || taken.State != StateAcquired || taken.TakenOver == nil {
		t.Fatal(taken, err)
	}
	if stale, _ := lock.RefineRelease(first.Token); stale.State != StateLost {
		t.Fatal(stale)
	}
	if released, _ := lock.RefineRelease(taken.Token); released.State != StateReleased {
		t.Fatal(released)
	}
	if status, _ := lock.RefineStatus(targets); status.State != StateFree {
		t.Fatal(status)
	}
	leases, err := lock.Leases()
	if err != nil || len(leases) != 1 {
		t.Fatal(leases, err)
	}
}

func TestRefineWaitAndConservativeUnknownRun(t *testing.T) {
	lock, _ := newLock(t)
	held := mustAcquire(t, lock, "", Holder{})
	busy, err := lock.RefineAcquire("", Holder{}, []string{"a"})
	if err != nil || busy.State != StateBusy || busy.Reason != "run_running" {
		t.Fatal(busy, err)
	}
	done := make(chan error, 1)
	go func() {
		r, err := lock.RefineWait(context.Background(), "", Holder{}, []string{"a"}, time.Second, time.Millisecond)
		if err == nil && r.State != StateAcquired {
			err = fmt.Errorf("not acquired: %+v", r)
		}
		done <- err
	}()
	if _, err := lock.Release(held.Token, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if run, err := lock.Acquire("", Holder{}); err != nil || run.State != StateBusy || run.Reason != "refine_running" {
		t.Fatal(run, err)
	}
}

func TestRefineSharedProcessNotTakenOver(t *testing.T) {
	lock, probe := newLock(t)
	holder := sessionHolder(probe, 100, RoleShared)
	first, err := lock.RefineAcquire("", holder, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	probe.kill(100)
	busy, err := lock.RefineAcquire("", Holder{}, []string{"a"})
	if err != nil || busy.State != StateBusy || busy.Holder.Orphaned != OrphanedUncertain {
		t.Fatal(first, busy, err)
	}
}
