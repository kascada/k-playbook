package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"testing"
	"time"
)

// fakePostHub ist eine gestellte Hub-CLI: Collections mit Dokumenten,
// Accounts und der Alias. occupy legt beim ersten Create auf einen Namen
// vorher ein fremdes Dokument dorthin — ein Node-User war schneller.
type fakePostHub struct {
	alias       string
	collections []PostHubCollection
	accounts    []PostHubAccount
	docs        map[string]map[string]string
	occupy      map[string]bool
	calls       []string
}

func newFakePostHub() *fakePostHub {
	return &fakePostHub{alias: "vm", docs: map[string]map[string]string{}, occupy: map[string]bool{}}
}

func (h *fakePostHub) addCollection(c PostHubCollection) {
	h.collections = append(h.collections, c)
	h.docs[c.Name] = map[string]string{}
}

func (h *fakePostHub) Alias(context.Context) (string, error) { return h.alias, nil }

func (h *fakePostHub) Collections(context.Context) ([]PostHubCollection, error) {
	return append([]PostHubCollection{}, h.collections...), nil
}

func (h *fakePostHub) Accounts(_ context.Context, user string) ([]PostHubAccount, error) {
	var out []PostHubAccount
	for _, a := range h.accounts {
		if a.User == user {
			out = append(out, a)
		}
	}
	return out, nil
}

func (h *fakePostHub) List(_ context.Context, collection, dir string, recursive bool) ([]PostHubEntry, error) {
	docs, ok := h.docs[collection]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrPostHubUnknownCollection, collection)
	}
	var names []string
	for name := range docs {
		if !strings.HasPrefix(name, dir+"/") {
			continue
		}
		if !recursive && path.Dir(name) != dir {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	var out []PostHubEntry
	for _, name := range names {
		entry := PostHubEntry{Kind: "document", Name: name}
		if doc := parseFeedbackDoc(docs[name]); doc.problem == "" {
			entry.Frontmatter = map[string]string{}
			for key, value := range doc.fields {
				if value != "" {
					entry.Frontmatter[key] = value
				}
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func (h *fakePostHub) Get(_ context.Context, collection, name string) (string, error) {
	content, ok := h.docs[collection][name]
	if !ok {
		return "", fmt.Errorf("Dokument %s gibt es in %s nicht", name, collection)
	}
	return content, nil
}

func (h *fakePostHub) Create(_ context.Context, collection, name, content string) error {
	h.calls = append(h.calls, "create "+collection+":"+name)
	docs, ok := h.docs[collection]
	if !ok {
		return fmt.Errorf("%w: %s", ErrPostHubUnknownCollection, collection)
	}
	if h.occupy[collection+":"+name] {
		delete(h.occupy, collection+":"+name)
		docs[name] = "---\ntitle: \"Fremd\"\n---\n"
	}
	if _, taken := docs[name]; taken {
		return fmt.Errorf("%w: %s", ErrPostHubNameTaken, name)
	}
	docs[name] = content
	return nil
}

func (h *fakePostHub) Remove(_ context.Context, collection, name string) error {
	h.calls = append(h.calls, "rm "+collection+":"+name)
	if _, ok := h.docs[collection][name]; !ok {
		return fmt.Errorf("Dokument %s gibt es in %s nicht", name, collection)
	}
	delete(h.docs[collection], name)
	return nil
}

// grant ist ein Account eines Users mit Rechten in einer Collection.
func (h *fakePostHub) grant(account, user, collection string, locked bool, rights []string, dirs ...string) {
	h.accounts = append(h.accounts, PostHubAccount{Name: account, User: user, Locked: locked,
		Collections: []PostHubGrant{{Collection: collection, Rights: rights, Dirs: dirs}}})
}

const (
	deliverID1 = "01JF0000000000000000000001"
	deliverID2 = "01JF0000000000000000000002"
	deliverAt  = "2026-12-16T21:00:00Z"
)

// outboxPost ist eine Sendung, wie SendPost sie in den Ausgang von alpha
// legt.
func outboxPost(id, sorte, an, ziel string) string {
	p := Post{Title: "Frage zum Sync", PostEnvelope: PostEnvelope{Sorte: sorte, ID: id, An: an, Ziel: ziel,
		Absender: "vm:alpha", Gesendet: "2026-12-16T20:00:00Z"}, Von: "ki", User: "kamran", Account: "kamran-wsl",
		Client: "claude-code", Modell: "claude-opus-5-5", Sitzung: "20261216-213914-7e06cc", Version: "v0.16.70",
		Body: "Kannst du dir das ansehen?"}
	if sorte == PostSorteFeedback {
		p.Art, p.Dringlichkeit, p.Status = "fehler", "mittel", FeedbackStatusOffen
	}
	return ComposePost("", p)
}

// deliverHub ist der übliche Hub: alpha (Absender), beta (Ziel, bob mit
// allen Rechten), dazu eine öffentliche und eine mit Quelle.
func deliverHub() *fakePostHub {
	h := newFakePostHub()
	h.addCollection(PostHubCollection{Name: "alpha"})
	h.addCollection(PostHubCollection{Name: "beta"})
	h.addCollection(PostHubCollection{Name: "offen", Public: true})
	h.addCollection(PostHubCollection{Name: "k-playbook", Public: true, Source: "https://github.com/kascada/k-playbook"})
	h.grant("bob-wsl", "bob", "beta", false, []string{"read", "write", "supersede"})
	return h
}

func runDeliver(t *testing.T, h *fakePostHub, dryRun bool) (PostDeliverReport, string, string) {
	t.Helper()
	var log, errs bytes.Buffer
	at, _ := time.Parse(time.RFC3339, deliverAt)
	report, err := DeliverPost(context.Background(), h, PostDeliverOptions{DryRun: dryRun, Log: &log, Errors: &errs,
		Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	return report, log.String(), errs.String()
}

// Nachricht und Meldung kommen im Ziel an, mit der nächsten Nummer,
// zugestellt und unverändertem Umschlag; der Ausgang ist leer.
func TestPostDeliverNachrichtUndFeedback(t *testing.T) {
	h := deliverHub()
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta")
	h.docs["alpha"]["queue/post/"+deliverID2+".md"] = outboxPost(deliverID2, PostSorteFeedback, "", "vm:beta")
	h.docs["beta"]["user/bob/inbox/done/002-alt.md"] = "---\ntitle: \"Alt\"\n---\n"
	h.docs["beta"]["feedback/done/004-alt.md"] = "---\ntitle: \"Alt\"\n---\n"
	h.docs["beta"]["user/anna/inbox/009-fremd.md"] = "---\ntitle: \"Fremd\"\n---\n"

	report, log, errs := runDeliver(t, h, false)
	if report.Delivered != 2 || report.Failed != 0 || errs != "" {
		t.Fatalf("Bericht %+v, Fehler %q", report, errs)
	}
	if len(h.docs["alpha"]) != 0 {
		t.Errorf("Ausgang nicht leer: %v", h.docs["alpha"])
	}
	message, ok := h.docs["beta"]["user/bob/inbox/003-frage-zum-sync.md"]
	if !ok {
		t.Fatalf("Nachricht fehlt im Eingang: %v", h.docs["beta"])
	}
	p := ParsePost(message)
	if p.Problem != "" || p.ID != deliverID1 || p.Zugestellt != deliverAt || p.Absender != "vm:alpha" ||
		p.User != "kamran" || p.Unzustellbar != "" || !strings.Contains(message, "# Nachricht 003 — Frage zum Sync") {
		t.Errorf("Nachricht:\n%s", message)
	}
	feedback, ok := h.docs["beta"]["feedback/005-frage-zum-sync.md"]
	if !ok {
		t.Fatalf("Meldung fehlt in feedback/: %v", h.docs["beta"])
	}
	if f := ParsePost(feedback); f.Problem != "" || f.ID != deliverID2 || f.Status != FeedbackStatusOffen ||
		f.Zugestellt != deliverAt || !strings.Contains(feedback, "# Meldung 005 — Frage zum Sync") {
		t.Errorf("Meldung:\n%s", feedback)
	}
	if strings.Count(log, "zugestellt: ") != 2 || !strings.Contains(log, "alpha:queue/post/"+deliverID1+".md → beta:user/bob/inbox/003-frage-zum-sync.md") {
		t.Errorf("Journal:\n%s", log)
	}
}

// Ein Verzeichnis-Scope über dem Eingang ersetzt write und supersede.
func TestPostDeliverMitVerzeichnisScope(t *testing.T) {
	h := deliverHub()
	h.grant("anna", "anna", "beta", false, []string{"read", "dir user/anna/inbox/"}, "user/anna/inbox")
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "anna", "vm:beta")
	report, _, _ := runDeliver(t, h, false)
	if report.Delivered != 1 {
		t.Fatalf("Bericht %+v", report)
	}
	if _, ok := h.docs["beta"]["user/anna/inbox/001-frage-zum-sync.md"]; !ok {
		t.Errorf("Ziel: %v", h.docs["beta"])
	}
}

// Der Empfänger braucht read und supersede, kein write: Die zugestellte
// Nachricht gehört admin, und fremde Dokumente legt Kephalaion mit supersede
// ab und löscht sie damit (Messung Task 229) — dieselbe Regel wie DonePost
// und DeletePost.
func TestPostDeliverEmpfaengerOhneWrite(t *testing.T) {
	h := deliverHub()
	h.grant("fritz", "fritz", "beta", false, []string{"read", "supersede"})
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "fritz", "vm:beta")
	report, _, _ := runDeliver(t, h, false)
	if report.Delivered != 1 {
		t.Fatalf("Bericht %+v", report)
	}
	if _, ok := h.docs["beta"]["user/fritz/inbox/001-frage-zum-sync.md"]; !ok {
		t.Errorf("Ziel: %v", h.docs["beta"])
	}
}

// Nach einem Abbruch zwischen Anlegen und Löschen liegt die Sendung schon
// im Ziel (auch unter done/): nur der Ausgang wird gelöscht.
func TestPostDeliverDoppeltNachAbbruch(t *testing.T) {
	h := deliverHub()
	outbox := "queue/post/" + deliverID1 + ".md"
	h.docs["alpha"][outbox] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta")
	h.docs["beta"]["user/bob/inbox/done/003-frage-zum-sync.md"] = strings.Replace(
		outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta"), "gesendet:", "zugestellt: \""+deliverAt+"\"\ngesendet:", 1)
	report, log, _ := runDeliver(t, h, false)
	if report.Duplicates != 1 || report.Delivered != 0 || len(h.docs["beta"]) != 1 || len(h.docs["alpha"]) != 0 {
		t.Fatalf("Bericht %+v, Ziel %v, Ausgang %v", report, h.docs["beta"], h.docs["alpha"])
	}
	if !strings.Contains(log, "doppelt: ") {
		t.Errorf("Journal:\n%s", log)
	}
	for _, call := range h.calls {
		if strings.HasPrefix(call, "create ") {
			t.Errorf("angelegt trotz Doppeltem: %s", call)
		}
	}
}

// Auch die Rücksendung prüft auf Doppelte im Eingang des Absenders.
func TestPostDeliverDoppeltBeiRuecksendung(t *testing.T) {
	h := deliverHub()
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:gibtsnicht")
	h.docs["alpha"]["user/kamran/inbox/done/001-frage-zum-sync.md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:gibtsnicht")
	report, _, _ := runDeliver(t, h, false)
	if report.Duplicates != 1 || report.Returned != 0 || len(h.docs["alpha"]) != 1 {
		t.Fatalf("Bericht %+v, alpha %v", report, h.docs["alpha"])
	}
}

// Ist der Name im Ziel inzwischen belegt, nimmt der Zusteller die nächste
// Nummer.
func TestPostDeliverNameBelegtNaechsteNummer(t *testing.T) {
	h := deliverHub()
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta")
	h.occupy["beta:user/bob/inbox/001-frage-zum-sync.md"] = true
	report, _, _ := runDeliver(t, h, false)
	if report.Delivered != 1 {
		t.Fatalf("Bericht %+v", report)
	}
	if got := ParsePost(h.docs["beta"]["user/bob/inbox/002-frage-zum-sync.md"]); got.ID != deliverID1 {
		t.Errorf("Ziel: %v", h.docs["beta"])
	}
	if h.docs["beta"]["user/bob/inbox/001-frage-zum-sync.md"] != "---\ntitle: \"Fremd\"\n---\n" {
		t.Errorf("fremdes Dokument überschrieben")
	}
}

// Unzustellbares geht mit Grund in den Eingang des Absenders in der
// Collection, in der die Sendung lag.
func TestPostDeliverUnzustellbarGruende(t *testing.T) {
	cases := []struct {
		name  string
		setup func(h *fakePostHub)
		sorte string
		an    string
		ziel  string
		want  string
	}{
		{"unbekannte Collection", nil, PostSorteNachricht, "bob", "vm:gibtsnicht", "Ziel-Collection gibtsnicht gibt es auf diesem Hub nicht"},
		{"anderer Hub", nil, PostSorteNachricht, "bob", "hub9:beta", "Ziel hub9:beta liegt auf einem anderen Hub als diesem (vm)"},
		{"öffentliche Collection", func(h *fakePostHub) {
			h.grant("bob-offen", "bob", "offen", false, []string{"read", "write", "supersede"})
		}, PostSorteNachricht, "bob", "vm:offen", "Ziel-Collection offen ist öffentlich"},
		{"Ziel mit Quelle", nil, PostSorteFeedback, "", "vm:k-playbook", "Ziel-Collection k-playbook hat eine Quelle"},
		{"ohne Leserecht", func(h *fakePostHub) {
			h.grant("carl", "carl", "alpha", false, []string{"read", "write", "supersede"})
		}, PostSorteNachricht, "carl", "vm:beta", "Empfänger hat kein read auf dem Ziel"},
		{"ohne supersede", func(h *fakePostHub) {
			h.grant("dora", "dora", "beta", false, []string{"read", "write"})
		}, PostSorteNachricht, "dora", "vm:beta", "Empfänger hat kein supersede auf dem Ziel"},
		{"gesperrt", func(h *fakePostHub) {
			h.grant("erik", "erik", "beta", true, []string{"read", "write", "supersede"})
		}, PostSorteNachricht, "erik", "vm:beta", "Account des Empfängers erik ist gesperrt"},
		{"ohne Account", nil, PostSorteNachricht, "niemand", "vm:beta", "Empfänger niemand hat keinen Account auf diesem Hub"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := deliverHub()
			if tc.setup != nil {
				tc.setup(h)
			}
			outbox := "queue/post/" + deliverID1 + ".md"
			h.docs["alpha"][outbox] = outboxPost(deliverID1, tc.sorte, tc.an, tc.ziel)
			report, log, errs := runDeliver(t, h, false)
			if report.Returned != 1 || errs != "" {
				t.Fatalf("Bericht %+v, Fehler %q", report, errs)
			}
			if _, ok := h.docs["alpha"][outbox]; ok {
				t.Error("Ausgang nicht gelöscht")
			}
			returned, ok := h.docs["alpha"]["user/kamran/inbox/001-frage-zum-sync.md"]
			if !ok {
				t.Fatalf("Rücksendung fehlt: %v", h.docs["alpha"])
			}
			p := ParsePost(returned)
			if p.Problem != "" || p.ID != deliverID1 || p.Zugestellt != "" || !strings.HasPrefix(p.Unzustellbar, tc.want) {
				t.Errorf("Rücksendung:\n%s", returned)
			}
			if !strings.Contains(log, "zurückgesendet: ") {
				t.Errorf("Journal:\n%s", log)
			}
			for name := range h.docs["beta"] {
				t.Errorf("im Ziel angelegt: %s", name)
			}
		})
	}
}

// Ein kaputter Umschlag mit lesbarem user und id geht zurück.
func TestPostDeliverKaputterUmschlagZurueck(t *testing.T) {
	h := deliverHub()
	content := strings.Replace(outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta"), "sorte: nachricht", "sorte: brief", 1)
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = content
	report, _, _ := runDeliver(t, h, false)
	if report.Returned != 1 {
		t.Fatalf("Bericht %+v", report)
	}
	p := ParsePost(h.docs["alpha"]["user/kamran/inbox/001-frage-zum-sync.md"])
	if !strings.HasPrefix(p.Unzustellbar, "Umschlag kaputt: ") || !strings.Contains(p.Unzustellbar, "sorte") {
		t.Errorf("Grund: %q", p.Unzustellbar)
	}
}

// Ohne alias des Hubs bricht der Lauf ab, bevor er etwas anfasst.
func TestPostDeliverOhneAlias(t *testing.T) {
	h := deliverHub()
	h.alias = ""
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta")
	_, err := DeliverPost(context.Background(), h, PostDeliverOptions{})
	if err == nil || !strings.Contains(err.Error(), "kephalaion config set hub alias") {
		t.Fatalf("Fehler: %v", err)
	}
	if len(h.calls) != 0 || len(h.docs["alpha"]) != 1 {
		t.Errorf("angefasst: %v", h.calls)
	}
}

// Lässt sich nichts zurücksenden, liegt die Sendung unverändert in
// queue/post/unzustellbar/, steht genau einmal im Journal und wird im
// nächsten Lauf nicht wieder gemeldet.
func TestPostDeliverRuecksendungUnmoeglich(t *testing.T) {
	h := deliverHub()
	broken := "kein Kopf, nur Text\n"
	h.docs["alpha"]["queue/post/kaputt.md"] = broken
	withoutUser := strings.Replace(outboxPost(deliverID2, PostSorteNachricht, "bob", "vm:gibtsnicht"), "user: \"kamran\"\n", "", 1)
	h.docs["alpha"]["queue/post/"+deliverID2+".md"] = withoutUser

	report, log, errs := runDeliver(t, h, false)
	if report.Parked != 2 || errs != "" {
		t.Fatalf("Bericht %+v, Fehler %q", report, errs)
	}
	if h.docs["alpha"]["queue/post/unzustellbar/kaputt.md"] != broken ||
		h.docs["alpha"]["queue/post/unzustellbar/"+deliverID2+".md"] != withoutUser {
		t.Errorf("abgelegt: %v", h.docs["alpha"])
	}
	if _, ok := h.docs["alpha"]["queue/post/kaputt.md"]; ok {
		t.Error("Ausgang nicht gelöscht")
	}
	if strings.Count(log, "abgelegt: ") != 2 || !strings.Contains(log, "Rücksendung unmöglich: kein lesbarer user") {
		t.Errorf("Journal:\n%s", log)
	}

	report, log, _ = runDeliver(t, h, false)
	if report.Busy() || log != "" {
		t.Errorf("zweiter Lauf meldet wieder: %+v\n%s", report, log)
	}
	if len(h.docs["alpha"]) != 2 {
		t.Errorf("zweiter Lauf hat angefasst: %v", h.docs["alpha"])
	}
}

// Nach einem Abbruch zwischen Ablage und Löschen: derselbe Inhalt liegt
// schon unter unzustellbar/. Der Lauf schließt die Ablage ab — Ausgang
// löschen, eine Zeile „abgelegt“ — und legt nichts neu an.
func TestPostDeliverAblageDoppelt(t *testing.T) {
	h := deliverHub()
	broken := "kein Kopf\n"
	h.docs["alpha"]["queue/post/kaputt.md"] = broken
	h.docs["alpha"]["queue/post/unzustellbar/kaputt.md"] = broken
	report, log, _ := runDeliver(t, h, false)
	if report.Parked != 1 || report.Duplicates != 0 || strings.Count(log, "abgelegt: ") != 1 {
		t.Fatalf("Bericht %+v\n%s", report, log)
	}
	if _, ok := h.docs["alpha"]["queue/post/kaputt.md"]; ok {
		t.Error("Ausgang nicht gelöscht")
	}
	if len(h.docs["alpha"]) != 1 {
		t.Errorf("angelegt: %v", h.docs["alpha"])
	}
}

// createLostHub legt an und meldet trotzdem einen Fehler — die Antwort von
// `put --create` ging verloren.
type createLostHub struct {
	*fakePostHub
	lostOn string
}

func (h *createLostHub) Create(ctx context.Context, collection, name, content string) error {
	if err := h.fakePostHub.Create(ctx, collection, name, content); err != nil {
		return err
	}
	if collection+":"+name == h.lostOn {
		return errors.New("Antwort verloren")
	}
	return nil
}

// Geht die Antwort von put --create verloren, endet der erste Lauf mit der
// Fehlerzeile, die Sendung liegt schon unter unzustellbar/ und noch im
// Ausgang. Der nächste Lauf findet sie dort, löscht den Ausgang und schreibt
// genau eine Zeile „abgelegt“.
func TestPostDeliverAblageAntwortVerloren(t *testing.T) {
	h := deliverHub()
	broken := "kein Kopf\n"
	h.docs["alpha"]["queue/post/kaputt.md"] = broken
	lost := &createLostHub{fakePostHub: h, lostOn: "alpha:queue/post/unzustellbar/kaputt.md"}
	var log, errs bytes.Buffer
	report, err := DeliverPost(context.Background(), lost, PostDeliverOptions{Log: &log, Errors: &errs})
	if err != nil {
		t.Fatal(err)
	}
	if report.Parked != 0 || report.Failed != 1 || !strings.Contains(errs.String(), "Antwort verloren") {
		t.Fatalf("erster Lauf: %+v, Fehler %q", report, errs.String())
	}
	if h.docs["alpha"]["queue/post/unzustellbar/kaputt.md"] != broken || h.docs["alpha"]["queue/post/kaputt.md"] != broken {
		t.Fatalf("nach dem ersten Lauf: %v", h.docs["alpha"])
	}
	first := log.String()

	report, second, errs2 := runDeliver(t, h, false)
	if report.Parked != 1 || report.Duplicates != 0 || errs2 != "" {
		t.Fatalf("zweiter Lauf: %+v, Fehler %q", report, errs2)
	}
	if _, ok := h.docs["alpha"]["queue/post/kaputt.md"]; ok {
		t.Error("Ausgang nicht gelöscht")
	}
	if n := strings.Count(first+second, "abgelegt: "); n != 1 || !strings.Contains(second, "abgelegt: ") {
		t.Errorf("%d Zeilen „abgelegt“:\n%s%s", n, first, second)
	}
}

// Absender ist die Collection, in der die Sendung liegt: Ein abweichendes
// Feld absender wird bei Zustellung und Rücksendung überschrieben und im
// Journal genannt — niemand schreibt als eine andere Collection.
func TestPostDeliverAbsenderAusCollection(t *testing.T) {
	h := deliverHub()
	forge := func(content string) string {
		return strings.Replace(content, "absender: \"vm:alpha\"", "absender: \"vm:beta\"", 1)
	}
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = forge(outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta"))
	h.docs["alpha"]["queue/post/"+deliverID2+".md"] = forge(outboxPost(deliverID2, PostSorteNachricht, "bob", "vm:gibtsnicht"))
	if p := ParsePost(h.docs["alpha"]["queue/post/"+deliverID1+".md"]); p.Absender != "vm:beta" {
		t.Fatalf("Fälschung nicht gesetzt: %q", p.Absender)
	}
	report, log, errs := runDeliver(t, h, false)
	if report.Delivered != 1 || report.Returned != 1 || errs != "" {
		t.Fatalf("Bericht %+v, Fehler %q", report, errs)
	}
	if p := ParsePost(h.docs["beta"]["user/bob/inbox/001-frage-zum-sync.md"]); p.Problem != "" || p.Absender != "vm:alpha" {
		t.Errorf("zugestellt mit absender %q (%s)", p.Absender, p.Problem)
	}
	if p := ParsePost(h.docs["alpha"]["user/kamran/inbox/001-frage-zum-sync.md"]); p.Problem != "" || p.Absender != "vm:alpha" {
		t.Errorf("zurückgesendet mit absender %q (%s)", p.Absender, p.Problem)
	}
	if strings.Count(log, "absender \"vm:beta\" durch \"vm:alpha\" ersetzt") != 2 {
		t.Errorf("Journal:\n%s", log)
	}
}

// Scheitert das Löschen im Ausgang nach der Ablage, steht im ersten Lauf nur
// die Fehlerzeile; der nächste Lauf findet die Ablage, löscht den Ausgang und
// schreibt die Zeile „abgelegt“: genau eine über beide Läufe, im zweiten.
func TestPostDeliverAblageLoeschenScheitert(t *testing.T) {
	h := deliverHub()
	broken := "kein Kopf\n"
	h.docs["alpha"]["queue/post/kaputt.md"] = broken
	failing := &failingRemoveHub{fakePostHub: h, failOn: "alpha:queue/post/kaputt.md"}
	var log, errs bytes.Buffer
	report, err := DeliverPost(context.Background(), failing, PostDeliverOptions{Log: &log, Errors: &errs})
	if err != nil {
		t.Fatal(err)
	}
	if report.Parked != 0 || report.Failed != 1 || !strings.Contains(errs.String(), "FEHLER alpha:queue/post/kaputt.md") {
		t.Fatalf("Bericht %+v, Fehler %q", report, errs.String())
	}
	if h.docs["alpha"]["queue/post/unzustellbar/kaputt.md"] != broken || h.docs["alpha"]["queue/post/kaputt.md"] != broken {
		t.Fatalf("nach dem ersten Lauf: %v", h.docs["alpha"])
	}
	first := log.String()

	report, second, errs2 := runDeliver(t, h, false)
	if report.Parked != 1 || report.Duplicates != 0 || errs2 != "" {
		t.Fatalf("zweiter Lauf: %+v, Fehler %q", report, errs2)
	}
	if _, ok := h.docs["alpha"]["queue/post/kaputt.md"]; ok {
		t.Error("Ausgang nicht gelöscht")
	}
	if strings.Contains(first, "abgelegt: ") {
		t.Errorf("erster Lauf meldet die Ablage vor dem Löschen:\n%s", first)
	}
	if n := strings.Count(first+second, "abgelegt: "); n != 1 {
		t.Errorf("%d Zeilen „abgelegt“:\n%s%s", n, first, second)
	}
}

// Liegt unter unzustellbar/<id>.md schon ein anderer Inhalt, kommt die
// Ablage unter den nächsten freien Namen <id>-<n>.md.
func TestPostDeliverAblageAndererInhalt(t *testing.T) {
	h := deliverHub()
	broken := "kein Kopf\n"
	h.docs["alpha"]["queue/post/kaputt.md"] = broken
	h.docs["alpha"]["queue/post/unzustellbar/kaputt.md"] = "etwas anderes\n"
	report, log, _ := runDeliver(t, h, false)
	if report.Parked != 1 || h.docs["alpha"]["queue/post/unzustellbar/kaputt-2.md"] != broken ||
		h.docs["alpha"]["queue/post/unzustellbar/kaputt.md"] != "etwas anderes\n" {
		t.Fatalf("Bericht %+v, alpha %v", report, h.docs["alpha"])
	}
	if strings.Count(log, "abgelegt: ") != 1 {
		t.Errorf("Journal:\n%s", log)
	}
}

// failingRemoveHub lässt Remove auf einen Namen scheitern.
type failingRemoveHub struct {
	*fakePostHub
	failOn string
}

func (h *failingRemoveHub) Remove(ctx context.Context, collection, name string) error {
	if collection+":"+name == h.failOn {
		return fmt.Errorf("Hub nicht erreichbar")
	}
	return h.fakePostHub.Remove(ctx, collection, name)
}

// Der Probelauf liest nur.
func TestPostDeliverProbelauf(t *testing.T) {
	h := deliverHub()
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta")
	h.docs["alpha"]["queue/post/"+deliverID2+".md"] = outboxPost(deliverID2, PostSorteNachricht, "bob", "vm:gibtsnicht")
	report, log, _ := runDeliver(t, h, true)
	if report.Delivered != 1 || report.Returned != 1 || len(h.calls) != 0 {
		t.Fatalf("Bericht %+v, Aufrufe %v", report, h.calls)
	}
	if !strings.Contains(log, "probe: zugestellt: ") || !strings.Contains(log, "probe: zurückgesendet: ") {
		t.Errorf("Journal:\n%s", log)
	}
}

// Ein Fehler bei einer Sendung lässt sie liegen; die übrigen laufen weiter.
func TestPostDeliverFehlerLaesstLiegen(t *testing.T) {
	h := deliverHub()
	h.docs["alpha"]["queue/post/"+deliverID1+".md"] = outboxPost(deliverID1, PostSorteNachricht, "bob", "vm:beta")
	h.docs["alpha"]["queue/post/"+deliverID2+".md"] = outboxPost(deliverID2, PostSorteFeedback, "", "vm:beta")
	h.occupy = nil
	failing := &failingCreateHub{fakePostHub: h, failOn: "beta:feedback/"}
	var log, errs bytes.Buffer
	report, err := DeliverPost(context.Background(), failing, PostDeliverOptions{Log: &log, Errors: &errs})
	if err != nil {
		t.Fatal(err)
	}
	if report.Delivered != 1 || report.Failed != 1 || !strings.Contains(errs.String(), "FEHLER alpha:queue/post/"+deliverID2+".md") {
		t.Fatalf("Bericht %+v, Fehler %q", report, errs.String())
	}
	if _, ok := h.docs["alpha"]["queue/post/"+deliverID2+".md"]; !ok {
		t.Error("gescheiterte Sendung aus dem Ausgang gelöscht")
	}
}

// failingCreateHub lässt Create unter einem Präfix scheitern.
type failingCreateHub struct {
	*fakePostHub
	failOn string
}

func (h *failingCreateHub) Create(ctx context.Context, collection, name, content string) error {
	if strings.HasPrefix(collection+":"+name, h.failOn) {
		return fmt.Errorf("Hub nicht erreichbar")
	}
	return h.fakePostHub.Create(ctx, collection, name, content)
}

// Die Antwort von `hub doc list --json --frontmatter` wird mit Text-Werten
// gelesen, Zahlen Ziffer für Ziffer.
func TestParsePostHubList(t *testing.T) {
	out := []byte(`{"collection":"alpha","dir":"queue/post","entries":[{"kind":"document","name":"queue/post/A.md","id":"x","revision":7,` +
		`"frontmatter":{"id":"01JF0000000000000000000001","nr":12345678901234567890,"flag":true}},{"kind":"directory","name":"queue/post/unzustellbar"}]}`)
	entries, err := parsePostHubList(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Frontmatter["id"] != deliverID1 || entries[0].Frontmatter["nr"] != "12345678901234567890" ||
		entries[0].Frontmatter["flag"] != "true" || entries[1].Kind != "directory" || entries[1].Frontmatter != nil {
		t.Fatalf("Einträge: %+v", entries)
	}
}
