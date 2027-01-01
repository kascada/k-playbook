package worklock

import "testing"

func TestRefineOrphanOverlapRetiresOldCapability(t *testing.T) {
	lock, probe := newLock(t)
	holder := sessionHolder(probe, 100, RoleSession)
	old, err := lock.RefineAcquire("", holder, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	probe.kill(100)
	next, err := lock.RefineAcquire("", Holder{}, []string{"b"})
	if err != nil || next.State != StateAcquired || next.TakenOver == nil {
		t.Fatal(next, err)
	}
	if check, _ := lock.RefineCheck(old.Token, Holder{}); check.State != StateLost {
		t.Fatal(check)
	}
	if leases, err := lock.Leases(); err != nil || len(leases) != 1 {
		t.Fatal(leases, err)
	}
}

func TestRefineRunOrphanRetiresOpposingCapability(t *testing.T) {
	for _, first := range []string{"run", "refine"} {
		t.Run(first, func(t *testing.T) {
			lock, probe := newLock(t)
			holder := sessionHolder(probe, 100, RoleSession)
			holder.Targets = []string{"a"}
			if first == "run" {
				old := mustAcquire(t, lock, "", holder)
				probe.kill(100)
				next, err := lock.RefineAcquire("", Holder{}, []string{"a"})
				if err != nil || next.State != StateAcquired {
					t.Fatal(next, err)
				}
				if check, _ := lock.Check(old.Token, Holder{}); check.State != StateLost {
					t.Fatal(check)
				}
			} else {
				old, err := lock.RefineAcquire("", holder, []string{"a"})
				if err != nil {
					t.Fatal(err)
				}
				probe.kill(100)
				next := mustAcquire(t, lock, "", Holder{Targets: []string{"a"}})
				if next.State != StateAcquired {
					t.Fatal(next)
				}
				if check, _ := lock.RefineCheck(old.Token, Holder{}); check.State != StateLost {
					t.Fatal(check)
				}
			}
		})
	}
}

func TestRefineMultiTargetGrantIsAllOrNothing(t *testing.T) {
	lock, _ := newLock(t)
	first, err := lock.RefineAcquire("", Holder{}, []string{"b"})
	if err != nil {
		t.Fatal(err)
	}
	denied, err := lock.RefineAcquire("", Holder{}, []string{"a", "b"})
	if err != nil || denied.State != StateBusy {
		t.Fatal(denied, err)
	}
	independent, err := lock.RefineAcquire("", Holder{}, []string{"a"})
	if err != nil || independent.State != StateAcquired {
		t.Fatal(independent, err)
	}
	if released, _ := lock.RefineRelease(first.Token); released.State != StateReleased {
		t.Fatal(released)
	}
	if check, _ := lock.RefineCheck(independent.Token, Holder{}); check.State != StateHeld {
		t.Fatal(check)
	}
}
