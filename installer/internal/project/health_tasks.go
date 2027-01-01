package project

import (
	"context"

	"github.com/kascada/k-playbook/installer/internal/health"
)

func init() {
	health.Register(healthTaskSplit)
}

var healthCheckTaskSplit = CheckTaskSplit

func healthTaskSplit(ctx context.Context, projectDir string) []health.Problem {
	// Eine fehlende Anbindung meldet bereits die Quelle kephalaion.
	if !kephalaionCheck(projectDir).OK {
		return nil
	}
	if err := healthCheckTaskSplit(ctx, projectDir); err != nil {
		return []health.Problem{{
			Level:   health.LevelWarning,
			Area:    health.AreaTasks,
			Message: "Die Task-Verbünde sind nicht konsistent oder konnten nicht geprüft werden: " + err.Error(),
			Hint: "Die genannten Dateien und den fehlenden Schritt prüfen; einen unterbrochenen Split mit k-playbook task split fortsetzen. " +
				"Verwaiste subtasks nicht direkt ausführen und vor Änderungen den angekommenen Stand nachlesen.",
		}}
	}
	return nil
}
