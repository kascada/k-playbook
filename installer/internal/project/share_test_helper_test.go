package project

import (
	"fmt"
	"os"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/githubaccess/accesstest"
	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
	"github.com/kascada/k-playbook/installer/internal/modelconfig/modeltest"
	"github.com/kascada/k-playbook/installer/internal/release/releasetest"
	"github.com/kascada/k-playbook/installer/internal/sharedir/sharetest"
)

// TestMain schirmt das Paket vom echten ~/.local/share/k-playbook ab: Ohne
// eigenes XDG_DATA_HOME läse jeder Test, der den Katalog auflöst, die
// mitgelieferten Commands dieses Rechners. Ebenso von der persönlichen
// GitHub-Zugangsdatei: Jedes health.Check — also jedes Briefing — erreicht
// deren Leser, und der läse sonst die Datei dieses Rechners. Und von der
// öffentlichen Collection k-playbook am Node dieses Rechners
// (isolateDefaults).
func TestMain(m *testing.M) {
	cleanup, err := sharetest.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cleanupGitHub, err := accesstest.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cleanupModels, err := modeltest.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cleanupDefaults := isolateDefaults()
	// Kein Test fragt das echte kephalaion dieses Rechners (Task 138).
	cleanupBinary := kephtest.IsolateBinary()
	// Und keiner das echte GitHub nach dem neuesten Release-Tag (Task 149):
	// Sobald ein Test eine eigene Version setzt, erreicht jedes health.Check
	// die Release-Quelle.
	cleanupRelease := releasetest.Isolate()
	code := m.Run()
	cleanupModels()
	cleanupRelease()
	cleanupBinary()
	cleanupDefaults()
	cleanupGitHub()
	cleanup()
	os.Exit(code)
}

// shipped ist das mitgelieferte Verzeichnis dieses Tests, das, was sonst
// ~/.local/share/k-playbook ist.
func shipped(t *testing.T) string {
	t.Helper()
	return sharetest.Dir(t)
}
