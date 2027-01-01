package project

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// fakeDoc ist ein Dokument im gefälschten Kephalaion.
type fakeDoc struct {
	by    string
	title string
	// updated ist der Zeitpunkt der letzten Änderung, den list meldet; leer
	// der feste Zeitpunkt aller übrigen Dokumente.
	updated string
	// frontmatterError lässt list das Dokument wie der Node melden, wenn
	// sich das Frontmatter nicht lesen ließ: frontmatter_error statt
	// frontmatter.
	frontmatterError string
	// hidden fehlt in der Replica (list), lebt aber am Hub (create) — der
	// Rückstand der Replica.
	hidden   bool
	content  string
	revision int64
	// lagReads lässt so viele read noch den Stand lagContent/lagRevision
	// liefern — die Replica läuft dem Hub nach.
	lagReads    int
	lagContent  string
	lagRevision int64
}

// fakeDocStore ist ein Kephalaion im Speicher: create und rename prüfen den
// Namen wie der Hub, list liest nur, was nicht hidden ist.
type fakeDocStore struct {
	docs map[string]*fakeDoc
	user string
	// fail lässt jeden Aufruf mit diesem Fehler scheitern.
	fail error
	// createFail lässt nur create scheitern.
	createFail error
	// staleWrites lässt so viele write mit stale_revision scheitern.
	staleWrites int
	// writeFail lässt nur write scheitern.
	writeFail error
	creates   []string
	renames   [][2]string
	lists     []kephalaion.ListRequest
	reads     []string
	writes    []string
	revision  int64
}

func newFakeDocStore(user string, names ...string) *fakeDocStore {
	store := &fakeDocStore{docs: map[string]*fakeDoc{}, user: user}
	for _, name := range names {
		store.put(name, "")
	}
	return store
}

// put legt ein Dokument mit Inhalt an, mit der nächsten Revision.
func (s *fakeDocStore) put(name, content string) *fakeDoc {
	s.revision++
	doc := &fakeDoc{by: s.user, content: content, revision: s.revision}
	s.docs[name] = doc
	return doc
}

func (s *fakeDocStore) Read(_ context.Context, name string) (kephalaion.ReadResult, error) {
	s.reads = append(s.reads, name)
	if s.fail != nil {
		return kephalaion.ReadResult{}, s.fail
	}
	doc, ok := s.docs[name]
	if !ok {
		return kephalaion.ReadResult{Kind: kephalaion.ReadKindNone, Name: name}, nil
	}
	content, revision := doc.content, doc.revision
	if doc.lagReads > 0 {
		doc.lagReads--
		content, revision = doc.lagContent, doc.lagRevision
	}
	return kephalaion.ReadResult{Kind: kephalaion.ReadKindDocument, Name: name, Revision: revision, Content: &content,
		Updated: &kephalaion.Stamp{At: "2026-10-14T11:00:00.000Z", By: doc.by}}, nil
}

func (s *fakeDocStore) Write(_ context.Context, name, content string, base int64) (kephalaion.Document, error) {
	s.writes = append(s.writes, name)
	if s.fail != nil {
		return kephalaion.Document{}, s.fail
	}
	if s.writeFail != nil {
		return kephalaion.Document{}, s.writeFail
	}
	doc, ok := s.docs[name]
	if !ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "write", Code: kephalaion.CodeNotFound, Message: "fehlt"}
	}
	if s.staleWrites > 0 {
		s.staleWrites--
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "write", Code: kephalaion.CodeStaleRevision, Message: "veraltet"}
	}
	if base > 0 && base != doc.revision {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "write", Code: kephalaion.CodeStaleRevision, Message: "veraltet"}
	}
	s.revision++
	doc.content, doc.revision, doc.by = content, s.revision, s.user
	size := int64(len(content))
	return kephalaion.Document{Name: name, Revision: doc.revision, Size: &size}, nil
}

func (s *fakeDocStore) List(_ context.Context, req kephalaion.ListRequest) ([]kephalaion.Entry, error) {
	s.lists = append(s.lists, req)
	if s.fail != nil {
		return nil, s.fail
	}
	var out []kephalaion.Entry
	for name, doc := range s.docs {
		if doc.hidden {
			continue
		}
		if req.Path != "" && !strings.HasPrefix(name, req.Path+"/") {
			continue
		}
		if !req.Recursive && strings.Contains(strings.TrimPrefix(name, req.Path+"/"), "/") {
			continue
		}
		updated := "2026-10-14T11:00:00.000Z"
		if doc.updated != "" {
			updated = doc.updated
		}
		entry := kephalaion.Entry{Kind: "document", Name: name,
			Created: &kephalaion.Stamp{At: "2026-10-14T10:00:00.000Z", By: doc.by},
			Updated: &kephalaion.Stamp{At: updated, By: doc.by}}
		if req.Frontmatter {
			switch {
			case doc.frontmatterError != "":
				entry.FrontmatterError = doc.frontmatterError
			case doc.title != "":
				entry.Frontmatter = map[string]any{"title": doc.title}
			}
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *fakeDocStore) Create(_ context.Context, name, content string) (kephalaion.Document, error) {
	s.creates = append(s.creates, name)
	if s.fail != nil {
		return kephalaion.Document{}, s.fail
	}
	if s.createFail != nil {
		return kephalaion.Document{}, s.createFail
	}
	if _, ok := s.docs[name]; ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "create", Code: kephalaion.CodeNameTaken, Message: "belegt"}
	}
	doc := s.put(name, content)
	return kephalaion.Document{Name: name, Revision: doc.revision}, nil
}

func (s *fakeDocStore) Rename(_ context.Context, name, newName string) (kephalaion.Document, error) {
	s.renames = append(s.renames, [2]string{name, newName})
	if s.fail != nil {
		return kephalaion.Document{}, s.fail
	}
	doc, ok := s.docs[name]
	if !ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "rename", Code: kephalaion.CodeNotFound, Message: "fehlt"}
	}
	if _, ok := s.docs[newName]; ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "rename", Code: kephalaion.CodeNameTaken, Message: "Ziel belegt"}
	}
	delete(s.docs, name)
	s.revision++
	doc.revision = s.revision
	s.docs[newName] = doc
	return kephalaion.Document{Name: newName, Revision: doc.revision}, nil
}

func newTestUserDocs(t *testing.T, store *fakeDocStore, kinds []DocKind) *UserDocs {
	t.Helper()
	docs, err := NewUserDocs(kinds, store, "kamran")
	if err != nil {
		t.Fatalf("NewUserDocs: %v", err)
	}
	return docs
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if got := DocRefErrorCode(err); got != code {
		t.Fatalf("erwartet Code %s, bekommen %q (%v)", code, got, err)
	}
}

func TestDocKindsTabelleIstGueltig(t *testing.T) {
	if err := ValidateDocKinds(DocKinds); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(DocKindNames(DocKinds), ","); got != "tasks,workbench,findings,docs,einordnung" {
		t.Fatalf("Sorten: %s", got)
	}
}

func TestDocKindsQueueOhneUserbereich(t *testing.T) {
	bad := append(append([]DocKind{}, DocKinds...),
		DocKind{Kind: "notes", Dir: "queue/notes", UserArea: true, Counting: DocCountDir, Start: 1})
	err := ValidateDocKinds(bad)
	if err == nil || !strings.Contains(err.Error(), "queue/") {
		t.Fatalf("Ablage unter queue/ mit Userbereich angenommen: %v", err)
	}
	// Jeder Eintrag der Tabelle unter queue/ ist ohne Userbereich.
	for _, kind := range DocKinds {
		if strings.HasPrefix(kind.Dir, "queue/") && kind.UserArea {
			t.Errorf("Sorte %s: queue/ mit Userbereich", kind.Kind)
		}
	}
}

func TestDocKindsWeitereFehler(t *testing.T) {
	base := DocKind{Kind: "x", Dir: "user/~/x", UserArea: true, Counting: DocCountDir, Done: true, Start: 1}
	cases := map[string]func(k *DocKind){
		"Userbereich ohne user/~/": func(k *DocKind) { k.Dir = "manual/x" },
		"user/~/ ohne Userbereich": func(k *DocKind) { k.UserArea = false },
		"alle User ohne Userbereich": func(k *DocKind) {
			k.Dir, k.UserArea, k.Counting = "manual/x", false, DocCountAllUsers
		},
		"Startnummer 0":   func(k *DocKind) { k.Start = 0 },
		"Ablage auf done": func(k *DocKind) { k.Dir = "user/~/done" },
		"leeres Segment":  func(k *DocKind) { k.Dir = "user/~//x" },
	}
	for name, change := range cases {
		kind := base
		change(&kind)
		if err := ValidateDocKinds([]DocKind{kind}); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	if err := ValidateDocKinds([]DocKind{base, base}); err == nil {
		t.Error("doppelte Sorte angenommen")
	}
}

func TestNormalizeDocName(t *testing.T) {
	cases := map[string]string{
		"Userbereich Dokumente":         "userbereich-dokumente",
		"  Größe für Übergänge!  ":      "groesse-fuer-uebergaenge",
		"schon-passend.md":              "schon-passend",
		"a__b..c":                       "a-b-c",
		strings.Repeat("abcdefghij", 8): strings.Repeat("abcdefghij", 5),
	}
	for in, want := range cases {
		got, err := NormalizeDocName(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v, erwartet %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "!!!", ".md", "–"} {
		_, err := NormalizeDocName(in)
		wantCode(t, err, DocCodeInvalidInput)
	}
}

func TestDocCreateStartnummer(t *testing.T) {
	store := newFakeDocStore("kamran")
	docs := newTestUserDocs(t, store, DocKinds)

	for kind, want := range map[string]string{
		"tasks":      "keph:/user/kamran/tasks/001-erste.md",
		"workbench":  "keph:/user/kamran/workbench/001-erste.md",
		"findings":   "keph:/queue/findings/001-erste.md",
		"docs":       "keph:/queue/docs/001-erste.md",
		"einordnung": "keph:/queue/einordnung/001-erste.md",
	} {
		created, err := docs.Create(context.Background(), kind, "Erste")
		if err != nil || created.Ref != want {
			t.Errorf("%s: %+v %v, erwartet %s", kind, created, err, want)
		}
	}

	// Höchstwert unter der Startnummer: die Startnummer. tasks beginnt seit
	// Task 105 bei 1 wie die anderen Sorten (die Platten-Tasks ziehen unter
	// gleichem Namen um); geprüft an einer Sorte mit höherer Startnummer.
	hoch := []DocKind{{Kind: "hoch", Dir: "user/~/hoch", UserArea: true, Counting: DocCountAllUsers, Done: true, Start: 100}}
	store = newFakeDocStore("kamran", "user/kamran/hoch/042-alt.md")
	created, err := newTestUserDocs(t, store, hoch).Create(context.Background(), "hoch", "neu")
	if err != nil || created.Number != 100 {
		t.Fatalf("unter Start: %+v %v", created, err)
	}
	// Höchstwert ab der Startnummer: Höchstwert plus eins — auch bei tasks,
	// deren Platten-Nummern nach dem Umzug weitergezählt werden.
	store = newFakeDocStore("kamran", "user/kamran/tasks/100-alt.md")
	created, err = newTestUserDocs(t, store, DocKinds).Create(context.Background(), "tasks", "neu")
	if err != nil || created.Number != 101 || created.Name != "101-neu.md" || created.User != "kamran" {
		t.Fatalf("ab Start: %+v %v", created, err)
	}
	store = newFakeDocStore("kamran", "user/kamran/tasks/042-alt.md")
	created, err = newTestUserDocs(t, store, DocKinds).Create(context.Background(), "tasks", "neu")
	if err != nil || created.Number != 43 {
		t.Fatalf("tasks zählt ab 1 weiter: %+v %v", created, err)
	}
	// Bei Sorten ohne Userbereich kein User in der Antwort.
	created, err = newTestUserDocs(t, newFakeDocStore("kamran"), DocKinds).Create(context.Background(), "findings", "b")
	if err != nil || created.User != "" {
		t.Fatalf("findings: %+v %v", created, err)
	}
}

func TestDocCreateZaehltUeberUserUndDone(t *testing.T) {
	store := newFakeDocStore("kamran",
		"user/anna/tasks/done/120-fertig.md",
		"user/kamran/tasks/105-offen.md",
		"user/kamran/workbench/300-andere-sorte.md",
		"user/anna/tasks/sub/500-zu-tief.md",
		"user/kamran/tasks/notiz.md",
	)
	docs := newTestUserDocs(t, store, DocKinds)

	created, err := docs.Create(context.Background(), "tasks", "Nächste Aufgabe")
	if err != nil {
		t.Fatal(err)
	}
	if created.Ref != "keph:/user/kamran/tasks/121-naechste-aufgabe.md" {
		t.Fatalf("Verweis %s", created.Ref)
	}
	// Die Workbench zählt ebenfalls projektweit: 300 aus kamran, dazu anna.
	store.docs["user/anna/workbench/done/310-x.md"] = &fakeDoc{by: "anna"}
	created, err = docs.Create(context.Background(), "workbench", "stand")
	if err != nil || created.Number != 311 {
		t.Fatalf("workbench: %+v %v", created, err)
	}
	if store.lists[0].Path != "user" || !store.lists[0].Recursive {
		t.Fatalf("Zählbereich nicht projektweit gelesen: %+v", store.lists[0])
	}
}

func TestDocCreateNameTakenWiederholt(t *testing.T) {
	store := newFakeDocStore("kamran")
	// Am Hub belegt, in der Replica noch nicht zu sehen.
	store.docs["user/kamran/tasks/001-a.md"] = &fakeDoc{by: "kamran", hidden: true}
	store.docs["user/kamran/tasks/002-a.md"] = &fakeDoc{by: "kamran", hidden: true}
	docs := newTestUserDocs(t, store, DocKinds)

	created, err := docs.Create(context.Background(), "tasks", "a")
	if err != nil || created.Number != 3 {
		t.Fatalf("%+v %v", created, err)
	}
	if len(store.creates) != 3 {
		t.Fatalf("Versuche: %v", store.creates)
	}

	// Gleiche Nummer, anderer Name: erlaubt, kein Konflikt.
	store = newFakeDocStore("kamran")
	store.docs["user/kamran/tasks/001-a.md"] = &fakeDoc{hidden: true}
	created, err = newTestUserDocs(t, store, DocKinds).Create(context.Background(), "tasks", "b")
	if err != nil || created.Number != 1 {
		t.Fatalf("gleiche Nummer: %+v %v", created, err)
	}

	// Immer belegt: nach einer festen Zahl von Versuchen ein Fehler.
	store = newFakeDocStore("kamran")
	store.createFail = &kephalaion.ToolError{Tool: "create", Code: kephalaion.CodeNameTaken, Message: "belegt"}
	_, err = newTestUserDocs(t, store, DocKinds).Create(context.Background(), "tasks", "a")
	wantCode(t, err, DocCodeNameTaken)
	if len(store.creates) != docCreateAttempts {
		t.Fatalf("Versuche %d, erwartet %d", len(store.creates), docCreateAttempts)
	}
}

func TestDocCreateUngueltig(t *testing.T) {
	docs := newTestUserDocs(t, newFakeDocStore("kamran"), DocKinds)
	_, err := docs.Create(context.Background(), "tasks", "???")
	wantCode(t, err, DocCodeInvalidInput)
	_, err = docs.Create(context.Background(), "notes", "a")
	wantCode(t, err, DocCodeInvalidInput)
	if err == nil || !strings.Contains(err.Error(), "tasks, workbench, findings") {
		t.Fatalf("Meldung nennt die Sorten nicht: %v", err)
	}
}

func TestDocListEigeneAlleUndDone(t *testing.T) {
	store := newFakeDocStore("kamran",
		"user/kamran/tasks/100-a.md",
		"user/kamran/tasks/done/101-b.md",
		"user/anna/tasks/102-c.md",
	)
	store.docs["user/kamran/tasks/100-a.md"].title = "Titel A"
	store.docs["user/anna/tasks/102-c.md"].by = "anna"
	docs := newTestUserDocs(t, store, DocKinds)

	list, err := docs.List(context.Background(), DocListOptions{Kind: "tasks"})
	if err != nil || list.User != "kamran" || len(list.Items) != 1 {
		t.Fatalf("eigene: %+v %v", list, err)
	}
	item := list.Items[0]
	if item.Ref != "keph:/user/kamran/tasks/100-a.md" || item.Title != "Titel A" || item.User != "kamran" ||
		item.Created == "" || item.Updated == "" || item.Done {
		t.Fatalf("Eintrag: %+v", item)
	}

	list, _ = docs.List(context.Background(), DocListOptions{Kind: "tasks", Done: true})
	if len(list.Items) != 2 || !list.Items[1].Done || list.Items[1].Title != "101-b.md" {
		t.Fatalf("mit done: %+v", list.Items)
	}
	list, _ = docs.List(context.Background(), DocListOptions{Kind: "tasks", User: "*"})
	if len(list.Items) != 2 || list.Items[0].User != "anna" || list.User != "*" {
		t.Fatalf("alle: %+v", list)
	}
	list, _ = docs.List(context.Background(), DocListOptions{Kind: "tasks", User: "anna"})
	if len(list.Items) != 1 || list.Items[0].User != "anna" {
		t.Fatalf("anna: %+v", list)
	}
	_, err = docs.List(context.Background(), DocListOptions{Kind: "tasks", User: "../x"})
	wantCode(t, err, DocCodeInvalidInput)
}

func TestDocListOhneUserbereich(t *testing.T) {
	store := newFakeDocStore("kamran", "queue/findings/001-a.md", "queue/findings/002-b.md")
	store.docs["queue/findings/002-b.md"].by = "anna"
	docs := newTestUserDocs(t, store, DocKinds)

	list, err := docs.List(context.Background(), DocListOptions{Kind: "findings", User: "kamran"})
	if err != nil || len(list.Items) != 2 || list.User != "" || list.Hint == "" {
		t.Fatalf("%+v %v", list, err)
	}
	if list.Items[0].User != "kamran" || list.Items[1].User != "anna" {
		t.Fatalf("User aus den Autor-Metadaten: %+v", list.Items)
	}
}

func TestDocDoneUndReopen(t *testing.T) {
	store := newFakeDocStore("kamran", "user/kamran/tasks/100-a.md")
	docs := newTestUserDocs(t, store, DocKinds)

	moved, err := docs.Done(context.Background(), "keph:/user/~/tasks/100-a.md")
	if err != nil || moved.Ref != "keph:/user/kamran/tasks/done/100-a.md" || moved.From != "keph:/user/kamran/tasks/100-a.md" {
		t.Fatalf("done: %+v %v", moved, err)
	}
	// rename erzeugt eine neue Revision; die Antwort trägt sie.
	if want := store.docs["user/kamran/tasks/done/100-a.md"].revision; moved.Revision != want || want < 2 {
		t.Fatalf("done: Revision %d, erwartet %d", moved.Revision, want)
	}
	moved, err = docs.Reopen(context.Background(), moved.Ref)
	if err != nil || moved.Ref != "keph:/user/kamran/tasks/100-a.md" || moved.Kind != "tasks" {
		t.Fatalf("reopen: %+v %v", moved, err)
	}
	if want := store.docs["user/kamran/tasks/100-a.md"].revision; moved.Revision != want {
		t.Fatalf("reopen: Revision %d, erwartet %d", moved.Revision, want)
	}
}

// Die Doku-Aufträge (Task 124): projektweit unter queue/docs/, gezählt
// über die Ablage samt done/, erledigt nach queue/docs/done/.
func TestDocsAuftraegeCreateListDone(t *testing.T) {
	store := newFakeDocStore("kamran", "queue/docs/done/004-alt.md")
	store.docs["queue/docs/done/004-alt.md"].by = "anna"
	docs := newTestUserDocs(t, store, DocKinds)
	ctx := context.Background()

	created, err := docs.Create(ctx, "docs", "Code nach Umbau")
	if err != nil || created.Ref != "keph:/queue/docs/005-code-nach-umbau.md" || created.User != "" || created.Kind != "docs" {
		t.Fatalf("create: %+v %v", created, err)
	}
	second, err := docs.Create(ctx, "docs", "Libs")
	if err != nil || second.Number != 6 {
		t.Fatalf("zweiter: %+v %v", second, err)
	}

	list, err := docs.List(ctx, DocListOptions{Kind: "docs"})
	if err != nil || len(list.Items) != 2 || list.User != "" {
		t.Fatalf("offen: %+v %v", list, err)
	}
	for _, item := range list.Items {
		if item.Done || !strings.HasPrefix(item.Ref, "keph:/queue/docs/0") {
			t.Fatalf("offener Eintrag: %+v", item)
		}
	}

	moved, err := docs.Done(ctx, created.Ref)
	if err != nil || moved.Ref != "keph:/queue/docs/done/005-code-nach-umbau.md" || moved.Kind != "docs" {
		t.Fatalf("done: %+v %v", moved, err)
	}
	list, _ = docs.List(ctx, DocListOptions{Kind: "docs"})
	if len(list.Items) != 1 || list.Items[0].Ref != second.Ref {
		t.Fatalf("offen nach done: %+v", list.Items)
	}
	list, _ = docs.List(ctx, DocListOptions{Kind: "docs", Done: true})
	if len(list.Items) != 3 {
		t.Fatalf("mit done: %+v", list.Items)
	}
	// Ein Auftrag, den ein anderer angelegt hat, schließt jeder ab: Die
	// Sorte hat keinen Userbereich.
	moved, err = docs.Reopen(ctx, "keph:/queue/docs/done/004-alt.md")
	if err != nil || moved.Ref != "keph:/queue/docs/004-alt.md" {
		t.Fatalf("reopen: %+v %v", moved, err)
	}
	if _, err := docs.Done(ctx, moved.Ref); err != nil {
		t.Fatalf("done fremder Auftrag: %v", err)
	}
}

func TestDocDoneAbgelehnt(t *testing.T) {
	store := newFakeDocStore("kamran",
		"user/kamran/tasks/100-a.md",
		"user/kamran/tasks/done/100-a.md",
		"user/kamran/tasks/done/101-b.md",
		"user/anna/tasks/102-c.md",
		"queue/findings/001-x.md",
	)
	docs := newTestUserDocs(t, store, DocKinds)
	ctx := context.Background()

	_, err := docs.Done(ctx, "keph:/user/anna/tasks/102-c.md")
	wantCode(t, err, DocCodeForeignUser)
	_, err = docs.Done(ctx, "keph:/queue/findings/001-x.md")
	wantCode(t, err, DocCodeDoneUnsupported)
	_, err = docs.Done(ctx, "keph:/user/~/tasks/done/101-b.md")
	wantCode(t, err, DocCodeWrongDir)
	_, err = docs.Reopen(ctx, "keph:/user/~/tasks/100-a.md")
	wantCode(t, err, DocCodeWrongDir)
	_, err = docs.Done(ctx, "keph:/manual/x.md")
	wantCode(t, err, DocCodeWrongDir)
	_, err = docs.Done(ctx, "keph:/user/~/tasks/sub/100-a.md")
	wantCode(t, err, DocCodeWrongDir)
	_, err = docs.Done(ctx, "k-playbook:/instructions/x.md")
	wantCode(t, err, DocCodeInvalidInput)
	_, err = docs.Done(ctx, "keph:/user/~/tasks/")
	wantCode(t, err, DocCodeInvalidInput)
	_, err = docs.Done(ctx, "keph:/user/../tasks/1.md")
	wantCode(t, err, DocCodeInvalidInput)
	if len(store.renames) != 0 {
		t.Fatalf("abgelehnt und doch verschoben: %v", store.renames)
	}

	// Belegtes Ziel: name_taken, nichts überschrieben.
	_, err = docs.Done(ctx, "keph:/user/kamran/tasks/100-a.md")
	wantCode(t, err, DocCodeNameTaken)
	if _, ok := store.docs["user/kamran/tasks/100-a.md"]; !ok {
		t.Fatal("Quelle verschwunden")
	}
	// Dokument fehlt: not_found von Kephalaion.
	_, err = docs.Done(ctx, "keph:/user/kamran/tasks/999-fehlt.md")
	wantCode(t, err, DocCodeNotFound)
}

func TestDocKephalaionNichtErreichbar(t *testing.T) {
	store := newFakeDocStore("kamran", "user/kamran/tasks/100-a.md")
	store.fail = &kephalaion.ToolError{Tool: "list", Code: kephalaion.CodeNodeUnreachable, Message: "keine Verbindung"}
	docs := newTestUserDocs(t, store, DocKinds)
	ctx := context.Background()

	_, err := docs.Create(ctx, "tasks", "a")
	wantCode(t, err, DocCodeKephalaionUnavailable)
	_, err = docs.List(ctx, DocListOptions{Kind: "tasks"})
	wantCode(t, err, DocCodeKephalaionUnavailable)
	_, err = docs.Done(ctx, "keph:/user/~/tasks/100-a.md")
	wantCode(t, err, DocCodeKephalaionUnavailable)

	// Ein anderer Code von Kephalaion bleibt erkennbar.
	store.fail = &kephalaion.ToolError{Tool: "rename", Code: "forbidden", Message: "kein Recht"}
	_, err = docs.Done(ctx, "keph:/user/~/tasks/100-a.md")
	wantCode(t, err, DocCodeKephalaionError)
	if !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("Code von Kephalaion fehlt in der Meldung: %v", err)
	}
}

func TestKephErrorJeCode(t *testing.T) {
	cases := map[string]string{
		kephalaion.CodeNodeUnreachable: DocCodeKephalaionUnavailable,
		kephalaion.CodeUnreachable:     DocCodeKephalaionUnavailable,
		kephalaion.CodeUnsupported:     DocCodeKephalaionUnavailable,
		kephalaion.CodeInternal:        DocCodeKephalaionUnavailable,
		kephalaion.CodeOutcomeUnknown:  DocCodeOutcomeUnknown,
		kephalaion.CodeNameTaken:       DocCodeNameTaken,
		kephalaion.CodeNotFound:        DocCodeNotFound,
		"forbidden":                    DocCodeKephalaionError,
		"":                             DocCodeKephalaionError,
	}
	for code, want := range cases {
		err := kephError(&kephalaion.ToolError{Tool: "create", Code: code, Message: "Meldung"})
		if got := DocRefErrorCode(err); got != want {
			t.Errorf("%q: erwartet %s, bekommen %s (%v)", code, want, got, err)
		}
		if !strings.Contains(err.Error(), "Meldung") {
			t.Errorf("%q: Meldung verloren: %v", code, err)
		}
	}
	err := kephError(&kephalaion.ToolError{Tool: "create", Code: kephalaion.CodeOutcomeUnknown, Message: "Ausgang offen"})
	if !strings.Contains(err.Error(), "k_playbook_doc_list") {
		t.Fatalf("outcome_unknown ohne Hinweis zum Nachsehen: %v", err)
	}
	err = kephError(&kephalaion.ToolError{Tool: "rename", Code: kephalaion.CodeUnsupported, Message: "Hub zu alt"})
	if !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("Node-Code fehlt in der Meldung: %v", err)
	}
}

func TestDocCreateOffenerAusgangZiehtKeineNeueNummer(t *testing.T) {
	store := newFakeDocStore("kamran")
	store.createFail = &kephalaion.ToolError{Tool: "create", Code: kephalaion.CodeOutcomeUnknown, Message: "Ausgang offen"}
	docs := newTestUserDocs(t, store, DocKinds)
	_, err := docs.Create(context.Background(), "tasks", "a")
	wantCode(t, err, DocCodeOutcomeUnknown)
	if len(store.creates) != 1 {
		t.Fatalf("nach offenem Ausgang weitere Nummern versucht: %v", store.creates)
	}

	// Node-Codes, bei denen nichts gespeichert ist: kephalaion_unavailable,
	// ebenfalls ohne nächste Nummer.
	store = newFakeDocStore("kamran")
	store.createFail = &kephalaion.ToolError{Tool: "create", Code: kephalaion.CodeUnreachable, Message: "Hub nicht erreicht"}
	_, err = newTestUserDocs(t, store, DocKinds).Create(context.Background(), "tasks", "a")
	wantCode(t, err, DocCodeKephalaionUnavailable)
	if len(store.creates) != 1 {
		t.Fatalf("nach unreachable weitere Nummern versucht: %v", store.creates)
	}
}

func TestDocDoneOffenerAusgang(t *testing.T) {
	store := newFakeDocStore("kamran", "user/kamran/tasks/100-a.md")
	store.fail = &kephalaion.ToolError{Tool: "rename", Code: kephalaion.CodeOutcomeUnknown, Message: "Ausgang offen"}
	_, err := newTestUserDocs(t, store, DocKinds).Done(context.Background(), "keph:/user/~/tasks/100-a.md")
	wantCode(t, err, DocCodeOutcomeUnknown)
	if len(store.renames) != 0 {
		t.Fatalf("nach fehlgeschlagener Abschlussprüfung wurde umbenannt: %v", store.renames)
	}
}

func TestOpenUserDocsOhneAnbindung(t *testing.T) {
	original := kephalaionCheck
	kephalaionCheck = func(string) kephalaion.Status {
		return kephalaion.Status{State: kephalaion.StateNotConfigured, Message: "Keine Collection eingetragen."}
	}
	t.Cleanup(func() { kephalaionCheck = original })

	_, err := OpenUserDocs(t.TempDir())
	wantCode(t, err, DocCodeKephalaionUnavailable)
}

// TestDocZusaetzlicheSorteNurUeberTabelle zeigt, dass eine neue Sorte ein
// Eintrag in der Tabelle ist: anlegen, auflisten, erledigen, wiederöffnen,
// ohne eine Zeile Code.
func TestDocZusaetzlicheSorteNurUeberTabelle(t *testing.T) {
	kinds := append(append([]DocKind{}, DocKinds...),
		DocKind{Kind: "notes", Dir: "user/~/sammlung/notes", UserArea: true, Counting: DocCountDir, Done: true, Start: 5},
		DocKind{Kind: "ideas", Dir: "queue/ideas", UserArea: false, Counting: DocCountDir, Done: true, Start: 1},
	)
	store := newFakeDocStore("kamran", "user/anna/sammlung/notes/050-fremd.md")
	docs := newTestUserDocs(t, store, kinds)
	ctx := context.Background()

	// Zählbereich nur das eigene Verzeichnis: annas 050 zählt nicht.
	created, err := docs.Create(ctx, "notes", "Notiz")
	if err != nil || created.Ref != "keph:/user/kamran/sammlung/notes/005-notiz.md" {
		t.Fatalf("anlegen: %+v %v", created, err)
	}
	list, err := docs.List(ctx, DocListOptions{Kind: "notes"})
	if err != nil || len(list.Items) != 1 || list.Items[0].Ref != created.Ref {
		t.Fatalf("auflisten: %+v %v", list, err)
	}
	moved, err := docs.Done(ctx, created.Ref)
	if err != nil || moved.Ref != "keph:/user/kamran/sammlung/notes/done/005-notiz.md" {
		t.Fatalf("erledigen: %+v %v", moved, err)
	}
	if _, err := docs.Reopen(ctx, moved.Ref); err != nil {
		t.Fatalf("wiederöffnen: %v", err)
	}

	// Ohne Userbereich, mit done/.
	created, err = docs.Create(ctx, "ideas", "Idee")
	if err != nil || created.Ref != "keph:/queue/ideas/001-idee.md" {
		t.Fatalf("ideas: %+v %v", created, err)
	}
	if moved, err := docs.Done(ctx, created.Ref); err != nil || moved.Ref != "keph:/queue/ideas/done/001-idee.md" {
		t.Fatalf("ideas erledigen: %+v %v", moved, err)
	}
}

func TestDocKindTodosNurUeberEigeneWerkzeuge(t *testing.T) {
	var todos DocKind
	for _, kind := range DocKinds {
		if kind.Kind == TodoKindName {
			todos = kind
		}
	}
	want := DocKind{Kind: "todos", Dir: "todos", UserArea: false, Counting: DocCountDir, Done: true, Start: 1, OwnTools: true}
	if todos != want {
		t.Fatalf("Sorte todos: %+v", todos)
	}
	for _, name := range DocKindNames(DocKinds) {
		if name == TodoKindName {
			t.Fatal("todos steht in der kind-Liste der doc-Werkzeuge")
		}
	}

	store := newFakeDocStore("kamran", "todos/001-a.md", "todos/done/002-b.md")
	docs := newTestUserDocs(t, store, DocKinds)
	ctx := context.Background()
	_, err := docs.Create(ctx, "todos", "x")
	wantCode(t, err, DocCodeInvalidInput)
	if !strings.Contains(err.Error(), "k-playbook todo") {
		t.Errorf("Meldung nennt den Weg nicht: %v", err)
	}
	_, err = docs.List(ctx, DocListOptions{Kind: "todos"})
	wantCode(t, err, DocCodeInvalidInput)
	_, err = docs.Done(ctx, "keph:/todos/001-a.md")
	wantCode(t, err, DocCodeInvalidInput)
	_, err = docs.Reopen(ctx, "keph:/todos/done/002-b.md")
	wantCode(t, err, DocCodeInvalidInput)
	if len(store.creates) != 0 || len(store.renames) != 0 || len(store.lists) != 0 {
		t.Fatalf("doc-Werkzeuge haben Todos angefasst: %v %v %v", store.creates, store.renames, store.lists)
	}
}

// Ein Frontmatter, das Kephalaion nicht lesen konnte (Task 136), wird
// gemeldet, nicht repariert: frontmatter_error des Nodes steht hinter
// „Frontmatter nicht lesbar: “ unter Problem, der Titel bleibt der Dateiname.
// Ein sauberes Dokument trägt kein problem im JSON.
func TestDocListMeldetUnlesbaresFrontmatter(t *testing.T) {
	store := newFakeDocStore("kamran", "user/kamran/tasks/100-sauber.md", "user/kamran/tasks/101-kaputt.md",
		"user/kamran/tasks/102-todo.md")
	store.docs["user/kamran/tasks/100-sauber.md"].title = "Sauber (mit Klammerpaar)"
	store.docs["user/kamran/tasks/101-kaputt.md"].frontmatterError = "YAML ungültig: mapping values are not allowed in this context"
	store.docs["user/kamran/tasks/102-todo.md"].title = "Offene Punkte (Todo"
	docs := newTestUserDocs(t, store, DocKinds)

	list, err := docs.List(context.Background(), DocListOptions{Kind: "tasks"})
	if err != nil || len(list.Items) != 3 {
		t.Fatalf("%+v %v", list, err)
	}
	if sauber := list.Items[0]; sauber.Title != "Sauber (mit Klammerpaar)" || sauber.Problem != "" {
		t.Errorf("sauber: %+v", sauber)
	}
	kaputt := list.Items[1]
	if kaputt.Title != "101-kaputt.md" || kaputt.Problem != "Frontmatter nicht lesbar: YAML ungültig: mapping values are not allowed in this context" {
		t.Errorf("kaputt: %+v", kaputt)
	}
	// Lesbares Frontmatter, Titel an „ #“ abgeschnitten: der Hinweis, nicht
	// der Dateiname.
	if todo := list.Items[2]; todo.Title != "Offene Punkte (Todo" || todo.Problem != docProblemTitleTruncated {
		t.Errorf("todo: %+v", todo)
	}
	data, err := json.Marshal(list.Items)
	if err != nil || strings.Count(string(data), `"problem":`) != 2 {
		t.Errorf("problem steht nicht genau zweimal im JSON: %s %v", data, err)
	}
}

// Ein lesbares Frontmatter, dessen Titel an „ #“ abgeschnitten wurde (Task
// 136), ist ohne Rohtext nicht sicher erkennbar; die Heuristik schlägt nur
// bei einem ungleichen Paar an — „(Todo“, der gemessene Fall —, nicht bei
// einem sauberen Paar und nicht bei „ #“ innerhalb eines
// Anführungszeichenpaars.
func TestDocTitleTruncated(t *testing.T) {
	for title, want := range map[string]bool{
		"Offene Punkte (Todo":                        true,
		"Befund „Node liest":                         true,
		"Liste [1":                                   true,
		"Zitat «ohne Ende":                           true,
		"Offene Punkte (Todo #12)":                   false,
		"Issue „ #12“ prüfen":                        false,
		"Ein Titel ohne Klammern":                    false,
		"Englisch “quoted” und (geschlossen) [auch]": false,
		"Frontmatter-Titel: Vorlagen quotieren":      false,
		"":                                           false,
	} {
		if got := docTitleTruncated(title); got != want {
			t.Errorf("docTitleTruncated(%q) = %v, erwartet %v", title, got, want)
		}
	}
}

// Die Protokolle von /k-befunde-einordnen (Task 166): projektweit unter
// queue/einordnung/, Name <NNN>-<datum>-<sitzung>.md, gezählt über die
// Ablage, ohne done/; anhängen kann jeder, die Sorte hat keinen Userbereich.
func TestEinordnungProtokollCreateListAppend(t *testing.T) {
	store := newFakeDocStore("kamran", "queue/einordnung/002-2026-11-16-20261116-090000-abc123.md")
	store.docs["queue/einordnung/002-2026-11-16-20261116-090000-abc123.md"].by = "anna"
	docs := newTestUserDocs(t, store, DocKinds)
	ctx := context.Background()

	created, err := docs.Create(ctx, "einordnung", "2026-11-17-20261117-171733-9e99b2")
	if err != nil || created.Ref != "keph:/queue/einordnung/003-2026-11-17-20261117-171733-9e99b2.md" ||
		created.User != "" || created.Kind != "einordnung" || created.Number != 3 {
		t.Fatalf("create: %+v %v", created, err)
	}
	list, err := docs.List(ctx, DocListOptions{Kind: "einordnung"})
	if err != nil || len(list.Items) != 2 || list.User != "" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if list.Items[0].User != "anna" {
		t.Fatalf("Autor aus den Metadaten: %+v", list.Items[0])
	}
	// Ein Protokoll hat kein done/.
	_, err = docs.Done(ctx, created.Ref)
	wantCode(t, err, DocCodeDoneUnsupported)
	// Eine Zeile je Befund wird angehängt; auch an ein fremdes Protokoll.
	store.docs["queue/einordnung/003-2026-11-17-20261117-171733-9e99b2.md"].content = "---\ntitle: \"Einordnung\"\n---\n"
	edited, err := docs.Append(ctx, "keph:/queue/einordnung/002-2026-11-16-20261116-090000-abc123.md",
		"queue/findings/001-a.md | erledigt", DocEditOptions{})
	if err != nil || !edited.Changed {
		t.Fatalf("append: %+v %v", edited, err)
	}
}
