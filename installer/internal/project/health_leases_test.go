package project

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestHealthRefineLeasesWarnsWithoutDeleting(t *testing.T) {
	old := healthListRefineLeases
	t.Cleanup(func() { healthListRefineLeases = old })
	leases := []worklock.LeaseView{
		{Targets: []string{"old"}, Holder: &worklock.HolderView{Since: time.Now().Add(-25 * time.Hour), Orphaned: worklock.OrphanedNo}},
		{Targets: []string{"orphan"}, Holder: &worklock.HolderView{Since: time.Now(), Orphaned: worklock.OrphanedYes}},
		{Targets: []string{"live"}, Holder: &worklock.HolderView{Since: time.Now(), Orphaned: worklock.OrphanedNo}},
	}
	healthListRefineLeases = func(string) ([]worklock.LeaseView, error) { return leases, nil }
	got := healthRefineLeases(context.Background(), t.TempDir())
	if len(got) != 2 || !strings.Contains(got[0].Message, "24 Stunden: old") || !strings.Contains(got[1].Message, "verwaist: orphan") || len(leases) != 3 {
		t.Fatalf("%+v", got)
	}
	healthListRefineLeases = func(string) ([]worklock.LeaseView, error) { return nil, errors.New("unreadable") }
	if got := healthRefineLeases(context.Background(), t.TempDir()); len(got) != 1 || !strings.Contains(got[0].Message, "unreadable") {
		t.Fatal(got)
	}
}
