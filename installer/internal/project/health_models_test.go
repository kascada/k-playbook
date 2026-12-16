package project

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/health"
	"github.com/kascada/k-playbook/installer/internal/modelconfig"
)

func TestHealthModels(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		level      health.Level
	}{
		{"missing", "", ""},
		{"unknown key", "private-model-sentinel: true", health.LevelWarning},
		{"wrong shape", "enabled: []", health.LevelError},
		{"malformed block", "assistants:\n  claude-code:\n    tiers:\n      klein: haiku\n      standard private-model-sentinel\n", health.LevelError},
		{"malformed flow", "{enabled: true, private-model-sentinel}", health.LevelError},
		{"duplicate key", "private-model-sentinel: true\nprivate-model-sentinel: false", health.LevelError},
		{"key matching override variable", modelconfig.EnvConfig + ": true\n" + modelconfig.EnvConfig + ": false", health.LevelError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(modelconfig.EnvConfig, path)
			if tt.body != "" {
				if err := os.WriteFile(path, []byte(tt.body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			p := healthModels(context.Background(), "")
			if tt.level == "" {
				if len(p) != 0 {
					t.Fatalf("unexpected problems: %+v", p)
				}
				return
			}
			found := false
			for _, problem := range p {
				if problem.Area != health.AreaModels || strings.Contains(problem.Message+problem.Hint, "private-model-sentinel") || strings.Contains(problem.Message+problem.Hint, modelconfig.EnvConfig) {
					t.Fatalf("unerwartete Health-Diagnose: %+v", problem)
				}
				found = found || problem.Level == tt.level
			}
			if !found {
				t.Fatalf("Health-Diagnose der Stufe %s fehlt: %+v", tt.level, p)
			}
		})
	}
}
