package project

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/health"
	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

func stubHealthTaskSplit(t *testing.T, check func(context.Context, string) error) {
	t.Helper()
	old := healthCheckTaskSplit
	healthCheckTaskSplit = check
	t.Cleanup(func() { healthCheckTaskSplit = old })
}

func TestHealthTaskSplitWarntBeiWiderspruch(t *testing.T) {
	for _, message := range []string{
		"002-subtask-api.md: parent task 001-parent.md nennt den subtask nicht; Elternliste vervollständigen",
		"001-parent.md: 002-subtask-api.md fehlt; subtask anlegen",
	} {
		t.Run(message, func(t *testing.T) {
			root := healthProject(t)
			type contextKey struct{}
			ctx := context.WithValue(context.Background(), contextKey{}, true)
			calls := 0
			stubHealthTaskSplit(t, func(got context.Context, dir string) error {
				calls++
				if got != ctx || dir != root {
					t.Errorf("Prüfung mit falschem Kontext oder Projekt: %v, %q", got, dir)
				}
				return errors.New(message)
			})

			report := health.Check(ctx, root)
			if calls != 1 || !report.OK || len(report.Problems) != 1 {
				t.Fatalf("Aufrufe = %d, Report = %+v", calls, report)
			}
			p := report.Problems[0]
			if p.Level != health.LevelWarning || p.Area != health.AreaTasks || !strings.Contains(p.Message, message) {
				t.Errorf("Warnung verliert Dateien oder fehlenden Schritt: %+v", p)
			}
			if !strings.Contains(p.Hint, "k-playbook task split") || !strings.Contains(p.Hint, "nachlesen") {
				t.Errorf("Abhilfe fehlt: %+v", p)
			}
		})
	}
}

func TestHealthTaskSplitSchweigtBeiKonsistentemStand(t *testing.T) {
	stubKephalaionCheck(t, kephalaion.Status{OK: true})
	calls := 0
	stubHealthTaskSplit(t, func(context.Context, string) error {
		calls++
		return nil
	})
	if p := healthTaskSplit(context.Background(), t.TempDir()); len(p) != 0 || calls != 1 {
		t.Fatalf("Aufrufe = %d, Probleme = %+v", calls, p)
	}
}

func TestHealthTaskSplitOhneCollectionPrueftNicht(t *testing.T) {
	stubHealthTaskSplit(t, func(context.Context, string) error {
		t.Fatal("Task-Prüfung ohne erreichbare Collection")
		return nil
	})
	for _, state := range []kephalaion.State{
		kephalaion.StateNotConfigured,
		kephalaion.StateNodeUnreachable,
		kephalaion.StateCollectionUnreadable,
	} {
		t.Run(string(state), func(t *testing.T) {
			stubKephalaionCheck(t, kephalaion.Status{State: state})
			if p := healthTaskSplit(context.Background(), t.TempDir()); len(p) != 0 {
				t.Fatalf("Doppelte Meldung zur Anbindung: %+v", p)
			}
		})
	}
}
