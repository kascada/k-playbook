package project

import (
	"context"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
)

// putMessage legt eine Nachricht mit gültigem Umschlag direkt im Store an.
func putMessage(store *kephtest.Store, name, an, title string) {
	number := ""
	if base := name[strings.LastIndex(name, "/")+1:]; len(base) > 3 && base[3] == '-' {
		number = base[:3]
	}
	e := validPostEnvelope()
	e.An, e.Ziel, e.Zugestellt = an, "vm:k-playbook-dev", testPostTime
	store.Put(name, ComposePost(number, Post{Title: title, PostEnvelope: e, Von: "mensch", User: "anna",
		Body: "Text von " + title}))
}

func postFixture(t *testing.T, identity FeedbackIdentity) *kephtest.Store {
	t.Helper()
	store := usePostStore(t, identity)
	putMessage(store, "user/kamran/inbox/001-erste.md", "kamran", "Erste")
	putMessage(store, "user/kamran/inbox/done/002-alt.md", "kamran", "Alt")
	putMessage(store, "user/kamran/inbox/003-dritte.md", "kamran", "Dritte")
	putMessage(store, "user/anna/inbox/004-fremd.md", "anna", "Fremd")
	store.Put("user/kamran/inbox/notiz.md", "ohne Nummer\n")
	e := validPostEnvelope()
	store.Put("queue/post/"+testPostID+".md", ComposePost("", Post{Title: "Wartet", PostEnvelope: e, Von: "mensch",
		User: "kamran", Body: "Text"}))
	store.Put("queue/post/unzustellbar/01KCM5XV00ZZZZZZZZZZZZZZZZ.md", "---\ntitle: \"Weg\"\n---\n")
	return store
}

// Der Eingang listet ungelesene zuerst, ohne Text; done/ nur auf Wunsch,
// fremde Eingänge nie. Der Ausgang listet nur, was direkt in queue/post/
// liegt.
func TestPostListEingangUndAusgang(t *testing.T) {
	postFixture(t, testPostIdentity())
	ctx := context.Background()
	listing, err := ListPost(ctx, "", PostListOptions{})
	if err != nil || listing.Unread != 2 || len(listing.Items) != 2 || listing.Items[0].Number != 1 ||
		listing.Items[1].Ref != "keph:/user/kamran/inbox/003-dritte.md" || listing.Items[0].Body != "" ||
		listing.Items[0].Problem != "" || listing.Items[0].Revision == 0 {
		t.Fatalf("Eingang: %+v %v", listing, err)
	}
	listing, _ = ListPost(ctx, "", PostListOptions{IncludeDone: true})
	if listing.Unread != 2 || len(listing.Items) != 3 || !listing.Items[2].Done || listing.Items[2].Number != 2 {
		t.Fatalf("samt done: %+v", listing)
	}
	listing, err = ListPost(ctx, "", PostListOptions{Ausgang: true})
	if err != nil || len(listing.Items) != 1 || listing.Items[0].Ref != "keph:/queue/post/"+testPostID+".md" ||
		listing.Items[0].Number != 0 || listing.Unread != 1 {
		t.Fatalf("Ausgang: %+v %v", listing, err)
	}
}

// Lesen nach Nummer oder Verweis, samt Text; fremde Eingänge und andere
// Orte sind abgelehnt.
func TestPostRead(t *testing.T) {
	postFixture(t, testPostIdentity())
	ctx := context.Background()
	p, err := ReadPost(ctx, "", "3")
	if err != nil || p.Title != "Dritte" || p.Body != "Text von Dritte" || p.An != "kamran" {
		t.Fatalf("Nummer: %+v %v", p, err)
	}
	if p, err := ReadPost(ctx, "", "keph:/user/~/inbox/done/002-alt.md"); err != nil || !p.Done || p.Title != "Alt" {
		t.Fatalf("Verweis mit ~: %+v %v", p, err)
	}
	if p, err := ReadPost(ctx, "", "keph:/queue/post/"+testPostID+".md"); err != nil || p.Title != "Wartet" {
		t.Fatalf("Ausgang: %+v %v", p, err)
	}
	_, err = ReadPost(ctx, "", "keph:/user/anna/inbox/004-fremd.md")
	wantCode(t, err, DocCodeForeignUser)
	_, err = ReadPost(ctx, "", "keph:/feedback/001-x.md")
	wantCode(t, err, DocCodeWrongDir)
	_, err = ReadPost(ctx, "", "4")
	wantCode(t, err, DocCodeNotFound)
	_, err = ReadPost(ctx, "", "x")
	wantCode(t, err, DocCodeInvalidInput)
}

// Ablegen verschiebt nach done/; noch einmal schreibt nichts; eine fremde
// Revision ist foreign_change; im Ausgang gibt es kein Ablegen.
func TestPostDone(t *testing.T) {
	store := postFixture(t, testPostIdentity())
	ctx := context.Background()
	listing, _ := ListPost(ctx, "", PostListOptions{})
	_, err := DonePost(ctx, "", "1", listing.Items[0].Revision+100)
	wantCode(t, err, DocCodeForeignChange)
	changed, err := DonePost(ctx, "", "1", listing.Items[0].Revision)
	if err != nil || !changed.Changed || changed.Post.Ref != "keph:/user/kamran/inbox/done/001-erste.md" ||
		changed.From != "keph:/user/kamran/inbox/001-erste.md" || !changed.Post.Done {
		t.Fatalf("ablegen: %+v %v", changed, err)
	}
	if _, ok := store.Content("user/kamran/inbox/done/001-erste.md"); !ok {
		t.Fatalf("nicht verschoben: %v", store.Names())
	}
	again, err := DonePost(ctx, "", "1", 0)
	if err != nil || again.Changed {
		t.Errorf("noch einmal: %+v %v", again, err)
	}
	_, err = DonePost(ctx, "", "keph:/queue/post/"+testPostID+".md", 0)
	wantCode(t, err, DocCodeWrongDir)
}

// Löschen im Eingang und im Ausgang.
func TestPostDelete(t *testing.T) {
	store := postFixture(t, testPostIdentity())
	ctx := context.Background()
	deleted, err := DeletePost(ctx, "", "3", 0)
	if err != nil || !deleted.Deleted || deleted.From != "keph:/user/kamran/inbox/003-dritte.md" {
		t.Fatalf("Eingang: %+v %v", deleted, err)
	}
	if _, ok := store.Content("user/kamran/inbox/003-dritte.md"); ok {
		t.Error("nicht gelöscht")
	}
	if _, err := DeletePost(ctx, "", "keph:/queue/post/"+testPostID+".md", 0); err != nil {
		t.Fatalf("Ausgang: %v", err)
	}
	if _, ok := store.Content("queue/post/" + testPostID + ".md"); ok {
		t.Error("Ausgang nicht gelöscht")
	}
}

// Die Rechte folgen dem Urheber (Messung Task 229): Eine eigene Nachricht,
// die eigene Sendung im Ausgang und eine eigene Meldung brauchen write, kein
// supersede; ohne write melden sie forbidden mit write. Eine fremde Sendung
// im Ausgang braucht supersede.
func TestPostRechteNachUrheber(t *testing.T) {
	identity := testPostIdentity()
	identity.Rights = []string{"read", "write"}
	store := postFixture(t, identity)
	putFeedback(store, "feedback/001-a.md", "fehler", "", "offen")
	for _, name := range []string{"user/kamran/inbox/001-erste.md", "user/kamran/inbox/003-dritte.md",
		"queue/post/" + testPostID + ".md", "feedback/001-a.md"} {
		store.SetAuthor(name, "kamran")
	}
	ctx := context.Background()
	if _, err := DonePost(ctx, "", "1", 0); err != nil {
		t.Errorf("eigene ablegen mit read und write: %v", err)
	}
	if _, err := UpdateFeedback(ctx, "", "1", "erledigt", 0); err != nil {
		t.Errorf("eigene Meldung mit read und write: %v", err)
	}
	if _, err := DeletePost(ctx, "", "keph:/queue/post/"+testPostID+".md", 0); err != nil {
		t.Errorf("eigene Sendung zurückziehen mit read und write: %v", err)
	}

	identity.Rights = []string{"read", "supersede"}
	usePostStore(t, identity)
	OpenFeedbackStore = func(string) (FeedbackStore, FeedbackIdentity, error) { return store, identity, nil }
	_, err := DeletePost(ctx, "", "3", 0)
	wantCode(t, err, DocCodeForbidden)
	if !strings.Contains(err.Error(), "es fehlt write") {
		t.Errorf("Meldung: %v", err)
	}

	identity.Rights = []string{"read", "write"}
	OpenFeedbackStore = func(string) (FeedbackStore, FeedbackIdentity, error) { return store, identity, nil }
	store.Put("queue/post/01KCM5XV00AAAAAAAAAAAAAAAA.md", ComposePost("", Post{Title: "Fremd", PostEnvelope: validPostEnvelope(),
		Von: "mensch", User: "anna", Body: "Text"}))
	store.SetAuthor("queue/post/01KCM5XV00AAAAAAAAAAAAAAAA.md", "anna")
	_, err = DeletePost(ctx, "", "keph:/queue/post/01KCM5XV00AAAAAAAAAAAAAAAA.md", 0)
	wantCode(t, err, DocCodeForbidden)
	if !strings.Contains(err.Error(), "es fehlt supersede") {
		t.Errorf("Meldung: %v", err)
	}
}

// Ohne supersede melden Ablegen, Löschen und der Status einer Meldung das
// fehlende Recht vorab, statt am Hub zu scheitern; ein Verzeichnis-Scope
// über dem Ziel genügt, einer daneben nicht.
func TestPostOhneSupersede(t *testing.T) {
	identity := testPostIdentity()
	identity.Rights = []string{"read", "write"}
	store := postFixture(t, identity)
	putFeedback(store, "feedback/001-a.md", "fehler", "", "offen")
	before := len(store.Calls)
	ctx := context.Background()
	_, err := DonePost(ctx, "", "1", 0)
	wantCode(t, err, DocCodeForbidden)
	if !strings.Contains(err.Error(), "supersede") || !strings.Contains(err.Error(), "Abhilfe") {
		t.Errorf("Meldung: %v", err)
	}
	_, err = DeletePost(ctx, "", "1", 0)
	wantCode(t, err, DocCodeForbidden)
	_, err = UpdateFeedback(ctx, "", "1", "erledigt", 0)
	wantCode(t, err, DocCodeForbidden)
	for _, call := range store.Calls[before:] {
		if !strings.HasPrefix(call, "list ") && !strings.HasPrefix(call, "read ") {
			t.Errorf("geschrieben trotz fehlendem Recht: %s", call)
		}
	}

	identity.Dirs = []string{"feedback", "user/anna"}
	usePostStore(t, identity)
	OpenFeedbackStore = func(string) (FeedbackStore, FeedbackIdentity, error) { return store, identity, nil }
	if _, err := UpdateFeedback(ctx, "", "1", "erledigt", 0); err != nil {
		t.Errorf("mit Scope feedback: %v", err)
	}
	_, err = DonePost(ctx, "", "1", 0)
	wantCode(t, err, DocCodeForbidden)
}
