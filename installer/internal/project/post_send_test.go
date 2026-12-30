package project

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
)

// usePostStore ist useFeedbackStore mit einer eigenen Identität, etwa einem
// Account ohne supersede.
func usePostStore(t *testing.T, identity FeedbackIdentity) *kephtest.Store {
	t.Helper()
	store := useFeedbackStore(t)
	OpenFeedbackStore = func(string) (FeedbackStore, FeedbackIdentity, error) { return store, identity, nil }
	return store
}

func validMessage(an, ziel string) PostSendOptions {
	return PostSendOptions{Sorte: PostSorteNachricht, An: an, Ziel: ziel, Title: "Frage zum Sync",
		Body: "Kannst du dir das ansehen?", Von: "ki", Client: "claude-code", Modell: "claude-opus-5-5",
		Sitzung: "20261216-201339-cbbbd6"}
}

// Eine Nachricht an den eigenen User der eigenen Collection liegt sofort im
// Eingang, mit Nummer, zugestellt und vollem Umschlag.
func TestPostSendDirektInDenEigenenEingang(t *testing.T) {
	store := useFeedbackStore(t)
	store.Put("user/kamran/inbox/done/002-alt.md", "---\ntitle: \"Alt\"\n---\n")
	store.Put("user/anna/inbox/007-fremd.md", "---\ntitle: \"Fremd\"\n---\n")
	sent, err := SendPost(context.Background(), "", validMessage("kamran", ""))
	if err != nil {
		t.Fatal(err)
	}
	if !sent.Zugestellt || sent.Number != 3 || sent.Ref != "keph:/user/kamran/inbox/003-frage-zum-sync.md" ||
		sent.ID != testPostID || sent.Revision == 0 {
		t.Fatalf("Antwort: %+v", sent)
	}
	content, _ := store.Content("user/kamran/inbox/003-frage-zum-sync.md")
	want := "---\ntitle: \"Frage zum Sync\"\nsorte: nachricht\nid: " + testPostID + "\nan: kamran\n" +
		"ziel: \"vm:k-playbook-dev\"\nabsender: \"vm:k-playbook-dev\"\ngesendet: \"" + testPostTime + "\"\n" +
		"zugestellt: \"" + testPostTime + "\"\nvon: ki\nuser: \"kamran\"\naccount: \"kamran-wsl\"\n" +
		"client: \"claude-code\"\nmodell: \"claude-opus-5-5\"\nsitzung: \"20261216-201339-cbbbd6\"\n" +
		"version: \"v0.16.60\"\n---\n\n# Nachricht 003 — Frage zum Sync\n\nKannst du dir das ansehen?\n"
	if content != want {
		t.Fatalf("Inhalt:\n%s\nerwartet:\n%s", content, want)
	}
	if got := ParsePost(content); got.Problem != "" {
		t.Errorf("Umschlag nicht lesbar: %s", got.Problem)
	}
}

// An einen anderen User der eigenen Collection: Nummer aus seinem Eingang
// samt done/, vorher die Rechte.
func TestPostSendAnAnderenUser(t *testing.T) {
	store := useFeedbackStore(t)
	store.Put("user/anna/inbox/done/004-alt.md", "---\ntitle: \"Alt\"\n---\n")
	store.Put("user/kamran/inbox/009-eigen.md", "---\ntitle: \"Eigen\"\n---\n")
	sent, err := SendPost(context.Background(), "", validMessage("anna", "vm:k-playbook-dev"))
	if err != nil || sent.Ref != "keph:/user/anna/inbox/005-frage-zum-sync.md" || !sent.Zugestellt {
		t.Fatalf("an anna: %+v %v", sent, err)
	}
	if sent.Post.An != "anna" || sent.Post.User != "kamran" {
		t.Errorf("Umschlag: %+v", sent.Post)
	}
}

// Ohne write bricht das Senden an einen anderen User vorab ab, mit Abhilfe:
// Anlegen braucht in Kephalaion write, supersede genügt nicht (Messung
// Task 229). Ein Verzeichnis-Scope über dem Eingang genügt dagegen.
func TestPostSendOhneWrite(t *testing.T) {
	identity := testPostIdentity()
	identity.Rights = []string{"read", "supersede"}
	store := usePostStore(t, identity)
	ctx := context.Background()
	_, err := SendPost(ctx, "", validMessage("anna", ""))
	wantCode(t, err, DocCodeForbidden)
	for _, needle := range []string{"es fehlt write", "read und write", "vm:k-playbook-dev", "Abhilfe", "user/anna/inbox", "kamran"} {
		if !strings.Contains(err.Error(), needle) {
			t.Errorf("Meldung ohne %q: %v", needle, err)
		}
	}
	if len(store.Docs) != 0 {
		t.Fatalf("geschrieben trotz fehlendem Recht: %v", store.Names())
	}

	// Ohne supersede geht es: Die Nachricht ist ein neues, eigenes Dokument.
	identity.Rights = []string{"read", "write"}
	usePostStore(t, identity)
	if _, err := SendPost(ctx, "", validMessage("anna", "")); err != nil {
		t.Fatalf("mit read und write: %v", err)
	}

	identity.Rights, identity.Dirs = []string{"read"}, []string{"user"}
	usePostStore(t, identity)
	if _, err := SendPost(ctx, "", validMessage("anna", "")); err != nil {
		t.Fatalf("mit Verzeichnis-Scope user: %v", err)
	}
	identity.Dirs = []string{"user/anna/inbox/done"}
	usePostStore(t, identity)
	_, err = SendPost(ctx, "", validMessage("anna", ""))
	wantCode(t, err, DocCodeForbidden)
	identity.Rights, identity.Dirs = []string{"write", "supersede", "dir user/anna/"}, nil
	usePostStore(t, identity)
	_, err = SendPost(ctx, "", validMessage("anna", ""))
	wantCode(t, err, DocCodeForbidden)
	if !strings.Contains(err.Error(), "es fehlt read") {
		t.Errorf("fehlendes read: %v", err)
	}
	identity.Rights = []string{"read", "dir user/anna/"}
	usePostStore(t, identity)
	if _, err := SendPost(ctx, "", validMessage("anna", "")); err != nil {
		t.Fatalf("mit Scope als Recht: %v", err)
	}
}

// Die Rechteliste je Urheber: eigenes Dokument read und write, fremdes und
// unbekanntes read und supersede. Die Befunde behalten ihre eigene Liste.
func TestPostRechteJeUrheber(t *testing.T) {
	identity := testPostIdentity()
	if got := postRightsFor(identity, identity.User); !slices.Equal(got, []string{"read", "write"}) {
		t.Errorf("eigenes: %v", got)
	}
	for _, author := range []string{"admin", "anna", ""} {
		if got := postRightsFor(identity, author); !slices.Equal(got, []string{"read", "supersede"}) {
			t.Errorf("Urheber %q: %v", author, got)
		}
	}
	if !slices.Equal(FindingsRequiredRights, []string{"read", "write", "supersede"}) {
		t.Errorf("FindingsRequiredRights verändert: %v", FindingsRequiredRights)
	}
	identity.Rights = []string{"read", "write"}
	if missing := postMissingRights(identity, "user/kamran/inbox", PostRequiredRights); !slices.Equal(missing, []string{"supersede"}) {
		t.Errorf("fremdes mit read und write: %v", missing)
	}
	if missing := postMissingRights(identity, "user/kamran/inbox", PostOwnRights); len(missing) != 0 {
		t.Errorf("eigenes mit read und write: %v", missing)
	}
	identity.Rights = []string{"read", "supersede"}
	if missing := postMissingRights(identity, "user/kamran/inbox", PostOwnRights); !slices.Equal(missing, []string{"write"}) {
		t.Errorf("eigenes mit read und supersede: %v", missing)
	}
}

// An eine andere Collection: Nachricht und Meldung warten im Ausgang, ohne
// Nummer und ohne zugestellt.
func TestPostSendInDenAusgang(t *testing.T) {
	store := useFeedbackStore(t)
	ctx := context.Background()
	sent, err := SendPost(ctx, "", validMessage("anna", "vm:omni"))
	if err != nil {
		t.Fatal(err)
	}
	name := "queue/post/" + testPostID + ".md"
	if sent.Zugestellt || sent.Number != 0 || sent.Ref != "keph:/"+name || sent.Name != testPostID+".md" {
		t.Fatalf("Antwort: %+v", sent)
	}
	content, _ := store.Content(name)
	if strings.Contains(content, "zugestellt:") || !strings.Contains(content, "ziel: \"vm:omni\"\n") ||
		!strings.Contains(content, "\n# Nachricht — Frage zum Sync\n") {
		t.Fatalf("Ausgang:\n%s", content)
	}
	delete(store.Docs, name)
	created, err := CreateFeedback(ctx, "", FeedbackCreateOptions{Ziel: "vm:kephalaion-dev", Title: "Sync hängt",
		Art: "fehler", Dringlichkeit: "hoch", Body: "Text", Von: "mensch"})
	if err != nil || created.Zugestellt || created.Ref != "keph:/"+name || created.Feedback.Status != "offen" {
		t.Fatalf("Meldung an andere Collection: %+v %v", created, err)
	}
	content, _ = store.Content(name)
	if !strings.Contains(content, "sorte: feedback\n") || !strings.Contains(content, "\n# Meldung — Sync hängt\n") ||
		strings.Contains(content, "betrifft") {
		t.Errorf("Meldung im Ausgang:\n%s", content)
	}
	for _, doc := range store.Names() {
		if strings.HasPrefix(doc, "feedback/") {
			t.Errorf("in die eigene feedback/ geschrieben: %s", doc)
		}
	}
}

// Ungültige Eingaben kommen gesammelt als invalid_input; nichts wird
// geschrieben.
func TestPostSendWeistUngueltigesAb(t *testing.T) {
	store := useFeedbackStore(t)
	ctx := context.Background()
	cases := map[string]struct {
		mutate func(*PostSendOptions)
		want   string
	}{
		"an fehlt":             {func(o *PostSendOptions) { o.An = "" }, "an fehlt"},
		"an ungültig":          {func(o *PostSendOptions) { o.An = "Anna" }, "Username"},
		"art bei nachricht":    {func(o *PostSendOptions) { o.Art = "fehler" }, "art und dringlichkeit"},
		"sorte":                {func(o *PostSendOptions) { o.Sorte = "brief" }, "sorte"},
		"an bei feedback":      {func(o *PostSendOptions) { o.Sorte, o.Art, o.Dringlichkeit = "feedback", "wunsch", "hoch" }, "an steht nur"},
		"feedback ohne art":    {func(o *PostSendOptions) { o.Sorte, o.An = "feedback", "" }, "art fehlt"},
		"ziel":                 {func(o *PostSendOptions) { o.Ziel = "omni" }, "<hub>:<collection>"},
		"body":                 {func(o *PostSendOptions) { o.Body = " " }, "body fehlt"},
		"title":                {func(o *PostSendOptions) { o.Title = "" }, "title fehlt"},
		"ki ohne modell":       {func(o *PostSendOptions) { o.Modell = "" }, "modell"},
		"mensch mit client":    {func(o *PostSendOptions) { o.Von = "mensch" }, "client und modell"},
		"sitzung mehrzeilig":   {func(o *PostSendOptions) { o.Sitzung = "a\nb" }, "sitzung"},
		"von fehlt":            {func(o *PostSendOptions) { o.Von = "" }, "von fehlt"},
		"ziel und an zugleich": {func(o *PostSendOptions) { o.An, o.Ziel = "", "x" }, "; ziel \"x\""},
	}
	for name, c := range cases {
		opts := validMessage("anna", "")
		c.mutate(&opts)
		_, err := SendPost(ctx, "", opts)
		if DocRefErrorCode(err) != DocCodeInvalidInput || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(store.Docs) != 0 {
		t.Fatalf("geschrieben trotz Fehler: %v", store.Names())
	}
}
