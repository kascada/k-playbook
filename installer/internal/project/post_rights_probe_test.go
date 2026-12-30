package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
)

// Die Messung der Post-Rechte (Task 229, Etappe 1): ein Hub und ein Node in
// einem Temp-Verzeichnis, `kephalaion serve` für beide, Accounts mit
// verschiedenen Rechten in der Collection alpha. Gemessen wird als
// Client-Account mit eigenem Token über den Node, auf denselben Wegen wie
// k-playbook (kephalaion.Client: Read, Rename, Delete mit base_revision,
// Create, Write mit base_revision) — nicht über die Admin-CLI. Die Dokumente,
// die angefasst werden, legt der Admin an, wie der Zusteller. Nie gegen
// einen echten Hub: Config, Datenbanken, Tokens und Heimatverzeichnis liegen
// im Temp-Verzeichnis.

// rightsProbe ist der Hub der Messung.
type rightsProbe struct {
	t        *testing.T
	binary   string
	config   string
	tokens   string
	endpoint string
}

func (p rightsProbe) run(stdin string, args ...string) (string, string, error) {
	cmd := exec.Command(p.binary, append(args, "--config", p.config)...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func (p rightsProbe) must(stdin string, args ...string) string {
	p.t.Helper()
	out, errOut, err := p.run(stdin, args...)
	if err != nil {
		p.t.Fatalf("kephalaion %s: %v: %s %s", strings.Join(args, " "), err, strings.TrimSpace(errOut), strings.TrimSpace(out))
	}
	return out
}

// freePort liefert einen freien Port auf 127.0.0.1.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

var probeTokenPattern = regexp.MustCompile(`keph_[A-Za-z0-9_-]{20,}`)

// account legt einen Account an, setzt seine Rechte in alpha, tauscht das
// Einrichtungstoken am Node gegen ein eigenes und liefert einen Client wie
// den von k-playbook.
func (p rightsProbe) account(name, user string, grant ...string) *kephalaion.Client {
	p.t.Helper()
	out := p.must("", "hub", "account", "add", name, "--user", user)
	setup := probeTokenPattern.FindString(out)
	if setup == "" {
		p.t.Fatalf("Einrichtungstoken von %s nicht gefunden", name)
	}
	p.must("", append([]string{"hub", "account", "grant", name, "alpha"}, grant...)...)
	out = p.must(setup+"\n", "node", "account", "rotate", "probe", name, "--token-stdin")
	token := probeTokenPattern.FindString(out)
	if token == "" || token == setup {
		p.t.Fatalf("neues Token von %s nicht gefunden", name)
	}
	kephtest.Token(p.t, p.tokens, "probe", name, token)
	access, err := kephalaion.ResolveInfo(kephtest.Info(p.endpoint, p.tokens, kephtest.Hub(p.tokens, "probe", name)), "probe")
	if err != nil {
		p.t.Fatalf("Zugang %s: %v", name, err)
	}
	client, err := kephalaion.NewClient(kephalaion.Binding{Hub: "probe", Collection: "alpha"}, access)
	if err != nil {
		p.t.Fatalf("Client %s: %v", name, err)
	}
	return client
}

// put legt ein Dokument als Admin an, wie der Zusteller.
func (p rightsProbe) put(name, title string) {
	p.t.Helper()
	p.must("---\ntitle: \""+title+"\"\n---\n\nText.\n", "hub", "doc", "put", "alpha", name, "--create")
}

// waitRead liest ein Dokument über den Client, bis die Replica es kennt.
func waitRead(t *testing.T, c *kephalaion.Client, name string) (kephalaion.ReadResult, error) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		read, err := c.Read(context.Background(), name)
		if err == nil && read.Kind == kephalaion.ReadKindDocument {
			return read, nil
		}
		if time.Now().After(deadline) {
			if err == nil {
				err = fmt.Errorf("Replica kennt %s nicht (kind %s)", name, read.Kind)
			}
			return read, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// outcome macht aus dem Ergebnis eines Vorgangs eine Zeile der Messung.
func outcome(err error) string {
	if err == nil {
		return "ok"
	}
	var toolErr *kephalaion.ToolError
	if errors.As(err, &toolErr) {
		return "abgelehnt " + toolErr.Code + ": " + oneLine(toolErr.Message)
	}
	return "Fehler: " + oneLine(err.Error())
}

func TestPostRightsProbeLokalerHub(t *testing.T) {
	binary, err := exec.LookPath("kephalaion")
	if err != nil {
		t.Skip("kephalaion nicht im PATH; Messung übersprungen")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg-config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg-data"))
	t.Setenv("KEPHALAION_CONFIG", filepath.Join(dir, "config.yaml"))
	nodePort, hubPort := freePort(t), freePort(t)
	p := rightsProbe{t: t, binary: binary, config: filepath.Join(dir, "config.yaml"),
		tokens: filepath.Join(dir, "tokens"), endpoint: fmt.Sprintf("http://127.0.0.1:%d/mcp", nodePort)}

	p.must("", "hub", "init", "--db", "sqlite:///"+filepath.Join(dir, "hub.db"), "--listen", fmt.Sprintf("127.0.0.1:%d", hubPort))
	p.must("", "node", "init", "--db", "sqlite:///"+filepath.Join(dir, "node.db"), "--listen", fmt.Sprintf("127.0.0.1:%d", nodePort))
	p.must("", "config", "set", "hub", "alias", "probe")
	p.must("", "config", "set", "node", "sync_interval", "1s")
	p.must("", "hub", "collection", "add", "alpha")
	p.must("", "node", "hub", "add", "probe", "--node", "n1", "--transport", "local", "--create")
	p.must("", "hub", "node", "grant", "n1", "alpha")
	p.must("", "node", "collection", "add", "probe:alpha")

	ctx, cancel := context.WithCancel(context.Background())
	serve := exec.CommandContext(ctx, binary, "serve", "--config", p.config)
	var serveLog bytes.Buffer
	serve.Stdout, serve.Stderr = &serveLog, &serveLog
	if err := serve.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = serve.Wait()
		if t.Failed() {
			t.Logf("serve:\n%s", serveLog.String())
		}
	})
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", nodePort))
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve lauscht nicht: %v", err)
		}
	}

	type probeAccount struct {
		name, user string
		grant      []string
	}
	accounts := []probeAccount{
		{"acc-r", "u-r", nil},
		{"acc-rs", "u-rs", []string{"--supersede"}},
		{"acc-rw", "u-rw", []string{"--write"}},
		{"acc-rws", "u-rws", []string{"--write", "--supersede"}},
		{"acc-rd", "u-rd", []string{"--dir", "user/u-rd/inbox", "--dir", "user/zoe/inbox", "--dir", "feedback"}},
	}
	clients := map[string]*kephalaion.Client{}
	for i, a := range accounts {
		clients[a.name] = p.account(a.name, a.user, a.grant...)
		inbox := "user/" + a.user + "/inbox"
		p.put(inbox+"/001-ablegen.md", "Ablegen")
		p.put(inbox+"/002-loeschen.md", "Löschen")
		p.put(inbox+"/done/003-loeschen-abgelegt.md", "Löschen abgelegt")
		p.put(fmt.Sprintf("feedback/%03d-meldung-%s.md", i+1, a.name), "Meldung")
	}

	var report []string
	results := map[string]string{}
	record := func(account, op string, err error) {
		line := outcome(err)
		results[account+" "+op] = line
		report = append(report, fmt.Sprintf("%-8s %-28s %s", account, op, line))
	}
	for i, a := range accounts {
		c := clients[a.name]
		inbox := "user/" + a.user + "/inbox"
		read, err := waitRead(t, c, inbox+"/001-ablegen.md")
		record(a.name, "lesen inbox", err)
		if err == nil {
			_, err = c.Rename(ctx, inbox+"/001-ablegen.md", inbox+"/done/001-ablegen.md")
		}
		record(a.name, "ablegen inbox→done (rename)", err)
		read, err = waitRead(t, c, inbox+"/002-loeschen.md")
		if err == nil {
			_, err = c.Delete(ctx, inbox+"/002-loeschen.md", read.Revision)
		}
		record(a.name, "löschen inbox (base_rev)", err)
		read, err = waitRead(t, c, inbox+"/done/003-loeschen-abgelegt.md")
		if err == nil {
			_, err = c.Delete(ctx, inbox+"/done/003-loeschen-abgelegt.md", read.Revision)
		}
		record(a.name, "löschen inbox/done (base_rev)", err)

		_, err = c.Create(ctx, fmt.Sprintf("user/zoe/inbox/%03d-von-%s.md", i+1, a.name), "---\ntitle: \"Direkt\"\n---\n\nText.\n")
		record(a.name, "senden user/zoe/inbox (create)", err)

		meldung := fmt.Sprintf("feedback/%03d-meldung-%s.md", i+1, a.name)
		read, err = waitRead(t, c, meldung)
		if err == nil {
			_, err = c.Write(ctx, meldung, strings.Replace(*read.Content, "Text.", "Text.\n\nstatus erledigt", 1), read.Revision)
		}
		record(a.name, "meldung status (write)", err)
		_, err = c.Rename(ctx, meldung, "feedback/done/"+filepath.Base(meldung))
		record(a.name, "meldung → done (rename)", err)
	}
	// Eigene Dokumente: ein Account legt mit write und supersede an, danach
	// werden seine Rechte gekürzt. Dazu eine Sendung eines anderen Users im
	// Ausgang.
	own := p.account("acc-own", "u-own", "--write", "--supersede")
	other := p.account("acc-other", "u-other", "--write")
	for _, name := range []string{"user/u-own/inbox/001-selbst.md", "user/u-own/inbox/002-selbst.md",
		"queue/post/eigen.md", "feedback/090-eigene.md"} {
		if _, err := own.Create(ctx, name, "---\ntitle: \"Eigen\"\n---\n\nText.\n"); err != nil {
			t.Fatalf("anlegen %s: %v", name, err)
		}
	}
	if _, err := other.Create(ctx, "queue/post/fremd.md", "---\ntitle: \"Fremd\"\n---\n\nText.\n"); err != nil {
		t.Fatalf("anlegen fremd: %v", err)
	}
	regrant := func(grant ...string) {
		p.must("", append([]string{"hub", "account", "grant", "acc-own", "alpha"}, grant...)...)
		time.Sleep(3 * time.Second)
	}
	regrant("--supersede")
	_, err = own.Rename(ctx, "user/u-own/inbox/001-selbst.md", "user/u-own/inbox/done/001-selbst.md")
	record("acc-own", "rs: eigene ablegen (rename)", err)
	read, err := waitRead(t, own, "user/u-own/inbox/002-selbst.md")
	if err == nil {
		_, err = own.Delete(ctx, "user/u-own/inbox/002-selbst.md", read.Revision)
	}
	record("acc-own", "rs: eigene löschen", err)
	read, err = waitRead(t, own, "queue/post/eigen.md")
	if err == nil {
		_, err = own.Delete(ctx, "queue/post/eigen.md", read.Revision)
	}
	record("acc-own", "rs: eigene ausgang löschen", err)
	read, err = waitRead(t, own, "feedback/090-eigene.md")
	if err == nil {
		_, err = own.Write(ctx, "feedback/090-eigene.md", *read.Content+"\nstatus\n", read.Revision)
	}
	record("acc-own", "rs: eigene meldung status", err)
	regrant("--write")
	read, err = waitRead(t, own, "queue/post/fremd.md")
	if err == nil {
		_, err = own.Delete(ctx, "queue/post/fremd.md", read.Revision)
	}
	record("acc-own", "rw: fremde ausgang löschen", err)
	read, err = waitRead(t, own, "queue/post/eigen.md")
	if err == nil {
		_, err = own.Delete(ctx, "queue/post/eigen.md", read.Revision)
	}
	record("acc-own", "rw: eigene ausgang löschen", err)

	t.Logf("Messung der Post-Rechte (Kephalaion %s):\n%s", probeVersion(binary), strings.Join(report, "\n"))

	// Das gemessene Verhalten (Kephalaion v0.9.0): Lesen braucht nur read.
	// Ein fremdes Dokument (admin, anderer User) ändern, verschieben und
	// löschen braucht supersede, write hilft nicht; ein eigenes braucht
	// write, supersede hilft nicht; Anlegen braucht write. Ein
	// Verzeichnis-Scope über dem Verzeichnis ersetzt write und supersede.
	allowed := map[string]bool{
		"acc-own rs: eigene ablegen (rename)": false, "acc-own rs: eigene löschen": false,
		"acc-own rs: eigene ausgang löschen": false, "acc-own rs: eigene meldung status": false,
		"acc-own rw: fremde ausgang löschen": false, "acc-own rw: eigene ausgang löschen": true,
	}
	for _, a := range accounts {
		rs := slices.Contains(a.grant, "--supersede") || slices.Contains(a.grant, "--dir")
		ws := slices.Contains(a.grant, "--write") || slices.Contains(a.grant, "--dir")
		allowed[a.name+" lesen inbox"] = true
		for _, op := range []string{"ablegen inbox→done (rename)", "löschen inbox (base_rev)", "löschen inbox/done (base_rev)",
			"meldung status (write)", "meldung → done (rename)"} {
			allowed[a.name+" "+op] = rs
		}
		allowed[a.name+" senden user/zoe/inbox (create)"] = ws
	}
	// Die Prüfung von k-playbook kommt für jeden gemessenen Vorgang zum
	// selben Ergebnis wie der Hub: nicht strenger, nicht lascher.
	for _, a := range accounts {
		identity := FeedbackIdentity{User: a.user, Rights: []string{"read"}}
		for i := 0; i < len(a.grant); i++ {
			switch a.grant[i] {
			case "--write":
				identity.Rights = append(identity.Rights, "write")
			case "--supersede":
				identity.Rights = append(identity.Rights, "supersede")
			case "--dir":
				identity.Dirs = append(identity.Dirs, a.grant[i+1])
				i++
			}
		}
		inbox := "user/" + a.user + "/inbox"
		checks := map[string]bool{
			"ablegen inbox→done (rename)":    len(postMissingRights(identity, inbox, postRightsFor(identity, "admin"))) == 0,
			"löschen inbox (base_rev)":       len(postMissingRights(identity, inbox, postRightsFor(identity, "admin"))) == 0,
			"löschen inbox/done (base_rev)":  len(postMissingRights(identity, inbox+"/done", postRightsFor(identity, "admin"))) == 0,
			"senden user/zoe/inbox (create)": len(postMissingRights(identity, "user/zoe/inbox", PostOwnRights)) == 0,
			"meldung status (write)":         len(postMissingRights(identity, "feedback", postRightsFor(identity, "admin"))) == 0,
			"meldung → done (rename)":        len(postMissingRights(identity, "feedback", postRightsFor(identity, "admin"))) == 0,
		}
		for op, ok := range checks {
			if got := results[a.name+" "+op] == "ok"; got != ok {
				t.Errorf("%s %s: Hub erlaubt=%v, k-playbook erlaubt=%v", a.name, op, got, ok)
			}
		}
	}
	ownIdentity := func(rights ...string) FeedbackIdentity {
		return FeedbackIdentity{User: "u-own", Rights: append([]string{"read"}, rights...)}
	}
	for key, ok := range map[string]bool{
		"acc-own rs: eigene ablegen (rename)": len(postMissingRights(ownIdentity("supersede"), "user/u-own/inbox", postRightsFor(ownIdentity(), "u-own"))) == 0,
		"acc-own rs: eigene löschen":          len(postMissingRights(ownIdentity("supersede"), "user/u-own/inbox", postRightsFor(ownIdentity(), "u-own"))) == 0,
		"acc-own rs: eigene ausgang löschen":  len(postMissingRights(ownIdentity("supersede"), "queue/post", postRightsFor(ownIdentity(), "u-own"))) == 0,
		"acc-own rs: eigene meldung status":   len(postMissingRights(ownIdentity("supersede"), "feedback", postRightsFor(ownIdentity(), "u-own"))) == 0,
		"acc-own rw: fremde ausgang löschen":  len(postMissingRights(ownIdentity("write"), "queue/post", postRightsFor(ownIdentity(), "u-other"))) == 0,
		"acc-own rw: eigene ausgang löschen":  len(postMissingRights(ownIdentity("write"), "queue/post", postRightsFor(ownIdentity(), "u-own"))) == 0,
	} {
		if got := results[key] == "ok"; got != ok {
			t.Errorf("%s: Hub erlaubt=%v, k-playbook erlaubt=%v", key, got, ok)
		}
	}
	for key, want := range allowed {
		got, ok := results[key]
		if !ok {
			t.Errorf("%s: nicht gemessen", key)
			continue
		}
		if (got == "ok") != want || (!want && !strings.HasPrefix(got, "abgelehnt forbidden")) {
			t.Errorf("%s: %s, erwartet erlaubt=%v", key, got, want)
		}
	}
}

// probeVersion ist die erste Zeile von `kephalaion version`.
func probeVersion(binary string) string {
	out, _ := exec.Command(binary, "version").Output()
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line
}
