package worklock

// ProbeHolder uses the same conservative session-process proof as lock takeover.
func ProbeHolder(holder *HolderView) (string, string) {
	if holder == nil {
		return OrphanedUncertain, "kein Halter bekannt"
	}
	return orphaned(systemProbe{}, &holder.Holder)
}

// WithHeld keeps ownership stable for a document transition. It never refreshes
// the holder or changes the lock; a lost token cannot authorize a write.
func (lock *Lock) WithHeld(token string, action func(HolderView) error) error {
	return lock.WithHeldRefine(token, nil, func(holder HolderView, _ Result) error {
		return action(holder)
	})
}

// WithHeldRefine also supplies a lease snapshot without reacquiring the mutex.
func (lock *Lock) WithHeldRefine(token string, targets []string, action func(HolderView, Result) error) error {
	if token == "" {
		return ErrInvalidInput
	}
	return lock.update(false, func(state *fileState, exists bool) (bool, error) {
		if !exists || state.Token != token {
			return false, ErrInvalidInput
		}
		return false, action(lock.view(state), lock.refineStatus(state, targets))
	})
}
