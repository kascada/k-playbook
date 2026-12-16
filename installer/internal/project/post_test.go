package project

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func validPostEnvelope() PostEnvelope {
	return PostEnvelope{Sorte: PostSorteNachricht, ID: testPostID, An: "anna", Ziel: "vm:omni",
		Absender: "vm:k-playbook-dev", Gesendet: testPostTime}
}

// Die ULID hat 26 Zeichen aus Crockfords Base32, die Zeit in den ersten
// zehn, und sortiert nach der Zeit.
func TestNewULID(t *testing.T) {
	at := time.UnixMilli(1)
	id, err := NewULID(at, bytes.NewReader(make([]byte, 10)))
	if err != nil || id != "00000000010000000000000000" {
		t.Fatalf("ULID für 1 ms: %q %v", id, err)
	}
	max, _ := NewULID(time.UnixMilli(1<<48-1), bytes.NewReader(bytes.Repeat([]byte{0xff}, 10)))
	if max != "7ZZZZZZZZZZZZZZZZZZZZZZZZZ" || !IsULID(max) {
		t.Fatalf("größte ULID: %q", max)
	}
	early, _ := NewULID(time.Unix(1_700_000_000, 0), bytes.NewReader(bytes.Repeat([]byte{0xff}, 10)))
	late, _ := NewULID(time.Unix(1_700_000_001, 0), bytes.NewReader(make([]byte, 10)))
	if !(early < late) || !IsULID(early) || !IsULID(late) {
		t.Errorf("nicht nach Zeit sortiert: %s %s", early, late)
	}
	if _, err := NewULID(at, bytes.NewReader(nil)); err == nil {
		t.Error("ohne Zufall kein Fehler")
	}
	for _, bad := range []string{"", "8ZZZZZZZZZZZZZZZZZZZZZZZZZ", "01kcm5xv000000000000000000", "01KCM5XV0000000000000000U0", "01KCM5XV00"} {
		if IsULID(bad) {
			t.Errorf("%q gilt als ULID", bad)
		}
	}
}

// Bauen und Lesen sind ein Paar, für Nachricht im Eingang und Sendung im
// Ausgang; Adressen und Zeitpunkte stehen in Anführungszeichen.
func TestPostBauenUndLesen(t *testing.T) {
	p := Post{Title: `Frage: "Sync" #2`, PostEnvelope: validPostEnvelope(), Von: "ki", User: "kamran",
		Account: "kamran-wsl", Client: "claude-code", Modell: "claude-opus-5-5", Sitzung: "s-1", Version: "v0.16.70",
		Body: "Hallo Anna.\n"}
	content := ComposePost("", p)
	want := "---\ntitle: \"Frage: \\\"Sync\\\" #2\"\nsorte: nachricht\nid: " + testPostID + "\nan: anna\n" +
		"ziel: \"vm:omni\"\nabsender: \"vm:k-playbook-dev\"\ngesendet: \"" + testPostTime + "\"\nvon: ki\n" +
		"user: \"kamran\"\naccount: \"kamran-wsl\"\nclient: \"claude-code\"\nmodell: \"claude-opus-5-5\"\n" +
		"sitzung: \"s-1\"\nversion: \"v0.16.70\"\n---\n\n# Nachricht — Frage: \"Sync\" #2\n\nHallo Anna.\n"
	if content != want {
		t.Fatalf("Ausgang:\n%s\nerwartet:\n%s", content, want)
	}
	got := ParsePost(content)
	if got.Problem != "" || got.PostEnvelope != p.PostEnvelope || got.Title != p.Title || got.Body != "Hallo Anna." ||
		got.Sitzung != "s-1" || got.Version != "v0.16.70" {
		t.Fatalf("zurückgelesen: %+v", got)
	}
	p.Zugestellt = "2026-12-16T20:03:00+01:00"
	delivered := ComposePost("012", p)
	if !strings.Contains(delivered, "zugestellt: \"2026-12-16T20:03:00+01:00\"\n") ||
		!strings.Contains(delivered, "\n# Nachricht 012 — ") {
		t.Fatalf("zugestellt:\n%s", delivered)
	}
	if again := ParsePost(delivered); again.Zugestellt != p.Zugestellt || again.Body != "Hallo Anna." || again.Problem != "" {
		t.Errorf("zugestellt zurückgelesen: %+v", again)
	}
	p.Sorte, p.An, p.Art, p.Dringlichkeit, p.Status = PostSorteFeedback, "", "wunsch", "niedrig", "offen"
	feedback := ComposePost("", p)
	if !strings.Contains(feedback, "\n# Meldung — ") || strings.Contains(feedback, "\nan:") {
		t.Fatalf("Meldung im Ausgang:\n%s", feedback)
	}
	if got := ParsePost(feedback); got.Problem != "" || got.Art != "wunsch" || got.Status != "offen" {
		t.Errorf("Meldung zurückgelesen: %+v", got)
	}
}

// Ungültige Umschläge kommen gesammelt; beim Lesen stehen sie als Problem.
func TestPostUmschlagUngueltig(t *testing.T) {
	cases := map[string]struct {
		mutate func(*PostEnvelope)
		want   string
	}{
		"sorte fehlt":          {func(e *PostEnvelope) { e.Sorte = "" }, "sorte fehlt"},
		"sorte falsch":         {func(e *PostEnvelope) { e.Sorte = "brief" }, `sorte "brief"`},
		"an fehlt":             {func(e *PostEnvelope) { e.An = "" }, "an fehlt"},
		"an ungültig":          {func(e *PostEnvelope) { e.An = "Anna Berg" }, "an"},
		"an bei feedback":      {func(e *PostEnvelope) { e.Sorte = PostSorteFeedback }, "an steht nur"},
		"id":                   {func(e *PostEnvelope) { e.ID = "123" }, "keine ULID"},
		"ziel ohne hub":        {func(e *PostEnvelope) { e.Ziel = "omni" }, "<hub>:<collection>"},
		"ziel leer":            {func(e *PostEnvelope) { e.Ziel = "" }, "ziel fehlt"},
		"ziel ungültiger name": {func(e *PostEnvelope) { e.Ziel = "vm:Omni!" }, "Collection in ziel"},
		"absender":             {func(e *PostEnvelope) { e.Absender = "vm:a:b" }, "absender"},
		"gesendet":             {func(e *PostEnvelope) { e.Gesendet = "gestern" }, "gesendet"},
		"zugestellt":           {func(e *PostEnvelope) { e.Zugestellt = "bald" }, "zugestellt"},
	}
	for name, c := range cases {
		e := validPostEnvelope()
		c.mutate(&e)
		problems := CheckPostEnvelope(e)
		if len(problems) == 0 || !strings.Contains(strings.Join(problems, "; "), c.want) {
			t.Errorf("%s: %v", name, problems)
		}
	}
	if problems := CheckPostEnvelope(validPostEnvelope()); problems != nil {
		t.Fatalf("gültiger Umschlag: %v", problems)
	}
	broken := validPostEnvelope()
	broken.ID, broken.Ziel = "x", "omni"
	if problems := CheckPostEnvelope(broken); len(problems) != 2 {
		t.Errorf("nicht gesammelt: %v", problems)
	}
	read := ParsePost("---\ntitle: \"A\"\nsorte: nachricht\nid: x\n---\n\n# Nachricht 001 — A\n\nText\n")
	if !strings.HasPrefix(read.Problem, "Umschlag ungültig: ") || read.Body != "Text" {
		t.Errorf("Problem beim Lesen: %+v", read)
	}
}

// Eine Meldung von vor Task 222 hat keinen Umschlag, aber betrifft: Sie
// wird weiter gelesen, und beim Ändern bleibt betrifft stehen.
func TestFeedbackAlterKopfMitBetrifft(t *testing.T) {
	old := "---\ntitle: \"Alt\"\nart: fehler\ndringlichkeit: hoch\nbetrifft: kephalaion\nstatus: offen\nvon: mensch\n" +
		"user: \"kamran\"\n---\n\n# Meldung 004 — Alt\n\nText\n"
	doc := parseFeedbackDoc(old)
	f := feedbackFromDoc(doc)
	if f.Betrifft != "kephalaion" || f.Status != "offen" || f.Sorte != "" || f.Body != "Text" || f.Problem != "" {
		t.Fatalf("alter Kopf: %+v", f)
	}
	doc.fields["status"] = "erledigt"
	again := composeFeedbackDoc("004", doc.fields, doc.extra, doc.body)
	if !strings.Contains(again, "betrifft: kephalaion\nstatus: erledigt\n") || !strings.Contains(again, "\n# Meldung 004 — Alt\n") {
		t.Errorf("neu geschrieben:\n%s", again)
	}
}

// Ausgang und Eingang stehen in der Sorten-Tabelle mit eigenen Werkzeugen;
// die doc-Werkzeuge erreichen sie nicht.
func TestDocKindsPostUndInbox(t *testing.T) {
	want := map[string]DocKind{
		PostKindName: {Kind: "post", Dir: "queue/post", Counting: DocCountDir, Start: 1, OwnTools: true,
			Unnumbered: true, Subdir: "unzustellbar"},
		InboxKindName: {Kind: "inbox", Dir: "user/~/inbox", UserArea: true, Counting: DocCountDir, Done: true, Start: 1,
			OwnTools: true},
	}
	for _, kind := range DocKinds {
		if w, ok := want[kind.Kind]; ok {
			if kind != w {
				t.Errorf("Sorte %s: %+v", kind.Kind, kind)
			}
			delete(want, kind.Kind)
		}
	}
	if len(want) != 0 {
		t.Fatalf("fehlt in DocKinds: %v", want)
	}
	for _, name := range DocKindNames(DocKinds) {
		if name == PostKindName || name == InboxKindName {
			t.Fatalf("%s steht in der kind-Liste der doc-Werkzeuge", name)
		}
	}
	docs := newTestUserDocs(t, newFakeDocStore("kamran"), DocKinds)
	_, err := docs.Create(t.Context(), "inbox", "x")
	wantCode(t, err, DocCodeInvalidInput)
	if !strings.Contains(err.Error(), "k-playbook post") {
		t.Errorf("Meldung nennt den Weg nicht: %v", err)
	}
	bad := append([]DocKind{}, DocKinds...)
	bad[len(bad)-2].Subdir = "done"
	if err := ValidateDocKinds(bad); err == nil {
		t.Error("Unterverzeichnis done angenommen")
	}
}
