package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
	"github.com/kascada/k-playbook/installer/internal/project"
)

// Die Probe des Zustellers gegen einen echten Hub (Task 223, Etappe 2): ein
// Hub in einem Temp-Verzeichnis, zwei Collections mit Post im Ausgang,
// `k-playbook post deliver` über das echte kephalaion, danach die Ziele mit
// `hub doc list --json --recursive --frontmatter`. Übersprungen, wenn
// kephalaion fehlt oder ihm eine Voraussetzung fehlt (JSON der Listen,
// `put --create`, Einstellung alias). Nie gegen einen echten Hub: Config,
// Datenbank und Heimatverzeichnis liegen im Temp-Verzeichnis.

// probeHub ist der Hub der Probe.
type probeHub struct {
	t      *testing.T
	binary string
	config string
}

// run ruft kephalaion mit der Config der Probe auf; ok sagt, ob Exit 0.
func (h probeHub) run(stdin string, args ...string) (string, string, bool) {
	cmd := exec.Command(h.binary, append(args, "--config", h.config)...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err == nil
}

// must ruft auf und bricht die Probe ab, wenn es scheitert — außer skip:
// dann fehlt kephalaion eine Voraussetzung, und die Probe wird übersprungen.
func (h probeHub) must(skip bool, stdin string, args ...string) string {
	h.t.Helper()
	out, errOut, ok := h.run(stdin, args...)
	if !ok {
		if skip {
			h.t.Skipf("kephalaion fehlt eine Voraussetzung der Probe: %s: %s", strings.Join(args, " "), strings.TrimSpace(errOut))
		}
		h.t.Fatalf("kephalaion %s: %s", strings.Join(args, " "), strings.TrimSpace(errOut))
	}
	return out
}

func probeOutbox(t *testing.T, id, sorte, an, ziel, absender, user string) string {
	t.Helper()
	p := project.Post{Title: "Probe " + sorte, PostEnvelope: project.PostEnvelope{Sorte: sorte, ID: id, An: an,
		Ziel: ziel, Absender: absender, Gesendet: "2026-12-16T20:00:00Z"}, Von: "mensch", User: user,
		Account: user + "-wsl", Version: "v0.16.70", Body: "Text der Probe."}
	if sorte == project.PostSorteFeedback {
		p.Art, p.Dringlichkeit, p.Status = "wunsch", "niedrig", project.FeedbackStatusOffen
	}
	return project.ComposePost("", p)
}

// listProbe liest die Dokumente einer Collection samt Frontmatter.
func (h probeHub) list(collection string) map[string]map[string]any {
	h.t.Helper()
	out := h.must(false, "", "hub", "doc", "list", collection, "--json", "--recursive", "--frontmatter")
	var listing struct {
		Entries []struct {
			Name        string         `json:"name"`
			Frontmatter map[string]any `json:"frontmatter"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		h.t.Fatalf("hub doc list --json: %v\n%s", err, out)
	}
	docs := map[string]map[string]any{}
	for _, e := range listing.Entries {
		docs[e.Name] = e.Frontmatter
	}
	return docs
}

func TestPostDeliverProbeLokalerHub(t *testing.T) {
	binary, err := exec.LookPath("kephalaion")
	if err != nil {
		t.Skip("kephalaion nicht im PATH; Probe übersprungen")
	}
	dir := t.TempDir()
	// Nichts der Probe darf die echte Config oder den echten Node treffen.
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg-config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg-data"))
	t.Setenv("KEPHALAION_CONFIG", filepath.Join(dir, "config.yaml"))
	h := probeHub{t: t, binary: binary, config: filepath.Join(dir, "config.yaml")}

	if help, _, _ := h.run("", "hub", "doc", "--help"); !strings.Contains(help, "--create") {
		t.Skip("kephalaion kennt hub doc put --create nicht; Probe übersprungen")
	}
	h.must(true, "", "hub", "init", "--db", "sqlite:///"+filepath.Join(dir, "hub.db"))
	h.must(true, "", "config", "set", "hub", "alias", "probe")
	for _, name := range []string{"alpha", "beta"} {
		h.must(false, "", "hub", "collection", "add", name)
	}
	h.must(true, "", "hub", "collection", "list", "--json")
	h.must(false, "", "hub", "account", "add", "kamran-wsl", "--user", "kamran")
	h.must(false, "", "hub", "account", "add", "bob-wsl", "--user", "bob")
	h.must(false, "", "hub", "account", "grant", "kamran-wsl", "alpha", "--write", "--supersede")
	h.must(false, "", "hub", "account", "grant", "bob-wsl", "beta", "--write", "--supersede")
	if out := h.must(true, "", "hub", "account", "list", "--user", "bob", "--json"); !strings.Contains(out, `"dirs"`) {
		t.Skip("hub account list --json nennt keine dirs; Probe übersprungen")
	}

	const (
		idNachricht = "01JF0000000000000000000011"
		idFeedback  = "01JF0000000000000000000012"
		idFremd     = "01JF0000000000000000000013"
	)
	put := func(collection, id, content string) {
		h.must(true, content, "hub", "doc", "put", collection, "queue/post/"+id+".md", "--create")
	}
	put("alpha", idNachricht, probeOutbox(t, idNachricht, project.PostSorteNachricht, "bob", "probe:beta", "probe:alpha", "kamran"))
	put("alpha", idFremd, probeOutbox(t, idFremd, project.PostSorteNachricht, "bob", "anderer:beta", "probe:alpha", "kamran"))
	put("beta", idFeedback, probeOutbox(t, idFeedback, project.PostSorteFeedback, "", "probe:alpha", "probe:beta", "bob"))
	// --create bei belegtem Namen: Exit 4, nichts ersetzt.
	if _, _, ok := h.run("x", "hub", "doc", "put", "alpha", "queue/post/"+idNachricht+".md", "--create"); ok {
		t.Fatal("put --create hat einen belegten Namen ersetzt")
	}

	kephtest.Binary(t, binary)
	stdout, err := runPostCaptured(t, "", "deliver", "--config", h.config)
	if err != nil {
		t.Fatalf("post deliver: %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, "Fertig: 2 zugestellt, 1 zurückgesendet, 0 abgelegt, 0 doppelt, 0 Fehler.") {
		t.Errorf("Ausgabe:\n%s", stdout)
	}

	alpha, beta := h.list("alpha"), h.list("beta")
	for name := range alpha {
		if strings.HasPrefix(name, "queue/post/") {
			t.Errorf("Ausgang von alpha nicht leer: %s", name)
		}
	}
	for name := range beta {
		if strings.HasPrefix(name, "queue/post/") {
			t.Errorf("Ausgang von beta nicht leer: %s", name)
		}
	}
	message := beta["user/bob/inbox/001-probe-nachricht.md"]
	if message == nil || message["id"] != idNachricht || message["zugestellt"] == nil || message["absender"] != "probe:alpha" {
		t.Errorf("Nachricht in beta: %v", beta)
	}
	feedback := alpha["feedback/001-probe-feedback.md"]
	if feedback == nil || feedback["id"] != idFeedback || feedback["status"] != "offen" || feedback["zugestellt"] == nil {
		t.Errorf("Meldung in alpha: %v", alpha)
	}
	returned := alpha["user/kamran/inbox/001-probe-nachricht.md"]
	if returned == nil || returned["id"] != idFremd || !strings.Contains(stringOf(returned["unzustellbar"]), "anderen Hub") {
		t.Errorf("Rücksendung in alpha: %v", alpha)
	}

	// Ein zweiter Lauf findet nichts und schweigt.
	stdout, err = runPostCaptured(t, "", "deliver", "--config", h.config)
	if err != nil || stdout != "" {
		t.Errorf("zweiter Lauf: %v\n%s", err, stdout)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "hub.db")); statErr != nil {
		t.Errorf("Datenbank der Probe fehlt: %v", statErr)
	}
}

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}
