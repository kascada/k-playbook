package worklock

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// LeaseView exposes a refine holder without its capability token.
type LeaseView struct {
	Targets []string    `json:"targets"`
	Holder  *HolderView `json:"holder"`
}

func targetsOverlap(a, b []string) bool { return firstOverlap(a, b) != "" }
func firstOverlap(a, b []string) string {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return x
			}
		}
	}
	return ""
}
func leaseTargets(targets []string) ([]string, error) {
	seen := map[string]bool{}
	var result []string
	for _, target := range targets {
		if strings.TrimSpace(target) == "" {
			return nil, fmt.Errorf("%w: leeres Prüfziel", ErrInvalidInput)
		}
		if !seen[target] {
			seen[target] = true
			result = append(result, target)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("%w: Lease braucht targets", ErrInvalidInput)
	}
	sort.Strings(result)
	return result, nil
}

// RefineAcquire and Acquire share the worktree mutex and state file. No check
// can race the opposing grant, including when both callers arrive together.
func (lock *Lock) RefineAcquire(token string, holder Holder, targets []string) (Result, error) {
	targets, err := leaseTargets(targets)
	if err != nil {
		return Result{}, err
	}
	result := Result{Path: lock.Path()}
	err = lock.update(true, func(state *fileState, _ bool) (bool, error) {
		if state.Token != "" && (state.Holder == nil || len(state.Holder.Targets) == 0 || targetsOverlap(targets, state.Holder.Targets)) {
			view := lock.view(state)
			if view.Orphaned != OrphanedYes {
				result.State = StateBusy
				result.Reason = "run_running"
				result.Target = firstOverlap(targets, view.Targets)
				if result.Target == "" {
					result.Target = targets[0]
				}
				result.Holder = &view
				return false, nil
			}
		}
		key := strings.Join(targets, "\n")
		for existingKey, lease := range state.Leases {
			if lease.Token == "" || !targetsOverlap(targets, lease.Targets) {
				continue
			}
			if token != "" && lease.Token == token && existingKey == key {
				lease.Holder = mergeHolder(lease.Holder, holder)
				result.State = StateAcquired
				result.Token = token
				result.Number = lease.Counter
				result.Reentrant = true
				return true, nil
			}
			view := lock.view(lease)
			if view.Orphaned != OrphanedYes {
				result.State = StateBusy
				result.Reason = "refine_running"
				result.Target = firstOverlap(targets, lease.Targets)
				result.Holder = &view
				return false, nil
			}
		}
		if state.Leases == nil {
			state.Leases = map[string]*fileState{}
		}
		// Retire every overlapping orphan only after all conflicts were checked.
		if state.Token != "" && (state.Holder == nil || len(state.Holder.Targets) == 0 || targetsOverlap(targets, state.Holder.Targets)) {
			lock.end(state, ReasonTakenOver, &holder)
		}
		for _, old := range state.Leases {
			if old.Token != "" && targetsOverlap(targets, old.Targets) {
				view := lock.view(old)
				result.TakenOver = &view
				lock.end(old, ReasonTakenOver, &holder)
			}
		}
		lease := state.Leases[key]
		if lease == nil {
			empty := emptyState()
			lease = &empty
			state.Leases[key] = lease
		}
		if lease.Token != "" {
			view := lock.view(lease)
			result.TakenOver = &view
			lock.end(lease, ReasonTakenOver, &holder)
		}
		holder.Targets = append([]string(nil), targets...)
		lease.Targets = append([]string(nil), targets...)
		issued, err := lock.issue(lease, holder)
		if err != nil {
			return false, err
		}
		result.State = StateAcquired
		result.Token = issued
		result.Number = lease.Counter
		return true, nil
	})
	return result, err
}

func (lock *Lock) RefineWait(ctx context.Context, token string, holder Holder, targets []string, timeout, interval time.Duration) (Result, error) {
	start := time.Now()
	for {
		result, err := lock.RefineAcquire(token, holder, targets)
		result.WaitedSeconds = int(time.Since(start).Seconds())
		if err != nil || result.State != StateBusy || time.Since(start) >= timeout {
			return result, err
		}
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-time.After(min(interval, timeout-time.Since(start))):
		}
	}
}

func (lock *Lock) RefineCheck(token string, holder Holder) (Result, error) {
	return lock.refineToken(token, &holder, false)
}
func (lock *Lock) RefineRelease(token string) (Result, error) {
	return lock.refineToken(token, nil, true)
}
func (lock *Lock) refineToken(token string, holder *Holder, release bool) (Result, error) {
	result := Result{State: StateLost, Reason: ReasonUnknown, Path: lock.Path()}
	if strings.TrimSpace(token) == "" {
		return result, fmt.Errorf("%w: Lease braucht token", ErrInvalidInput)
	}
	err := lock.update(false, func(state *fileState, _ bool) (bool, error) {
		for _, lease := range state.Leases {
			if lease.Token != token {
				for _, ended := range lease.History {
					if ended.Token == token {
						result.Reason = ended.Reason
					}
				}
				continue
			}
			result.Token = token
			result.Number = lease.Counter
			result.State = StateHeld
			result.Reason = ""
			if release {
				lock.end(lease, ReasonReleased, nil)
				result.State = StateReleased
				result.Token = ""
				return true, nil
			}
			if holder != nil && holder.Process != nil {
				lease.Holder = mergeHolder(lease.Holder, *holder)
				return true, nil
			}
			return false, nil
		}
		return false, nil
	})
	return result, err
}

func (lock *Lock) RefineStatus(targets []string) (Result, error) {
	result := Result{State: StateFree, Path: lock.Path()}
	err := lock.update(false, func(state *fileState, _ bool) (bool, error) {
		result = lock.refineStatus(state, targets)
		return false, nil
	})
	return result, err
}

// refineStatus reads the state already protected by the worktree mutex.
func (lock *Lock) refineStatus(state *fileState, targets []string) Result {
	result := Result{State: StateFree, Path: lock.Path()}
	keys := make([]string, 0, len(state.Leases))
	for key := range state.Leases {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		lease := state.Leases[key]
		if lease.Token != "" && (len(targets) == 0 || targetsOverlap(targets, lease.Targets)) {
			view := lock.view(lease)
			result.State = StateBusy
			result.Reason = "refine_running"
			result.Holder = &view
			result.Target = firstOverlap(targets, lease.Targets)
			break
		}
	}
	return result
}
func (lock *Lock) Leases() ([]LeaseView, error) {
	var result []LeaseView
	err := lock.update(false, func(state *fileState, _ bool) (bool, error) {
		for _, lease := range state.Leases {
			if lease.Token != "" {
				view := lock.view(lease)
				result = append(result, LeaseView{Targets: append([]string(nil), lease.Targets...), Holder: &view})
			}
		}
		return false, nil
	})
	sort.Slice(result, func(i, j int) bool {
		return strings.Join(result[i].Targets, "\n") < strings.Join(result[j].Targets, "\n")
	})
	return result, err
}
