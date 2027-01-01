package project

import (
	"context"
	"strings"
	"time"

	"github.com/kascada/k-playbook/installer/internal/health"
	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func init() {
	health.Register(healthRefineLeases)
}

var healthListRefineLeases = func(dir string) ([]worklock.LeaseView, error) {
	return worklock.New(dir).Leases()
}

func healthRefineLeases(_ context.Context, projectDir string) []health.Problem {
	leases, err := healthListRefineLeases(projectDir)
	if err != nil {
		return []health.Problem{{Level: health.LevelWarning, Area: health.AreaTasks,
			Message: "Refine-Leases konnten nicht geprüft werden: " + err.Error(),
			Hint:    "Die lokale Lease-Ablage prüfen; nichts ungeprüft löschen."}}
	}
	var problems []health.Problem
	for _, lease := range leases {
		holder := lease.Holder
		if holder == nil || (holder.Orphaned != worklock.OrphanedYes && time.Since(holder.Since) <= 24*time.Hour) {
			continue
		}
		reason := "älter als 24 Stunden"
		if holder.Orphaned == worklock.OrphanedYes {
			reason = "verwaist"
		}
		problems = append(problems, health.Problem{Level: health.LevelWarning, Area: health.AreaTasks,
			Message: "Refine-Lease " + reason + ": " + strings.Join(lease.Targets, ", "),
			Hint:    "Halter und aktuellen Task-Stand prüfen; eine verwaiste Lease sicher übernehmen. Es wurde nichts gelöscht."})
	}
	return problems
}
