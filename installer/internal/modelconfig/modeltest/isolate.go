// Package modeltest keeps health and briefing tests off the personal models.yaml.
package modeltest

import (
	"os"
	"path/filepath"

	"github.com/kascada/k-playbook/installer/internal/modelconfig"
)

// Isolate gives TestMain and its child processes an absent model config.
func Isolate() (cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "k-playbook-models-")
	if err != nil {
		return nil, err
	}
	if err := os.Setenv(modelconfig.EnvConfig, filepath.Join(dir, "models.yaml")); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return func() { os.RemoveAll(dir) }, nil
}
