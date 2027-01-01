package worklock_test

import (
	"path/filepath"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestProjectDirNameMatchesProject(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, project.ProjectDirName, "work", "lock")
	if got := worklock.New(root).Dir(); got != want {
		t.Fatalf("Sperrverzeichnis = %q, erwartet %q", got, want)
	}
}
