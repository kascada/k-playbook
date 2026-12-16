package project

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/buildinfo"
	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/yamllite"
)

// Die Meldungen des Projekts (Task 198): Fehler und Wünsche, die jemand
// anderes erledigen soll — das Projekt der Collection, in der sie liegen.
// Jede Meldung ist ein Dokument feedback/<NNN>-<slug>.md in der Collection,
// projektweit, nicht im Userbereich; erledigte und abgelehnte liegen unter
// feedback/done/. Seit Task 222 ist eine Meldung eine Sendung der Post
// (post.go): Sie trägt den Umschlag mit sorte feedback und geht an eine
// Ziel-Collection — die eigene direkt, eine andere über den Ausgang. Eine Meldung ist kein Befund: Sie
// wartet nicht in der Queue auf die Einordnung, sondern bleibt liegen, bis
// jemand sie erledigt.
//
// Das Format gehört Go wie bei den Todos: gelesen und geschrieben wird es
// allein hier, über MCP (k_playbook_feedback_*), das Subkommando
// `k-playbook feedback` und /k-feedback. Den Kopf baut das Programm: Die
// Sitzung liefert Ziel, Titel, Art, Dringlichkeit und Text; Umschlag, user
// und account kommen vom Programm und vom Node, version ist die eigene,
// status beginnt bei offen, von, client, modell und sitzung sind
// ausdrückliche Parameter — nie freier Text im Rumpf. Das Feld betrifft
// früherer Meldungen wird gelesen, aber nicht mehr geschrieben.

// FeedbackKindName ist die Sorte der Meldungen in der Sorten-Tabelle DocKinds.
const FeedbackKindName = "feedback"

// Die Werte der Aufzählungsfelder.
var (
	FeedbackArten           = []string{"fehler", "wunsch"}
	FeedbackDringlichkeiten = []string{"hoch", "mittel", "niedrig"}
	FeedbackStatus          = []string{"offen", "angenommen", "erledigt", "abgelehnt"}
	FeedbackVon             = []string{"ki", "mensch"}
)

// Status und Herkunft, die der Code selbst unterscheidet.
const (
	FeedbackStatusOffen     = "offen"
	FeedbackStatusErledigt  = "erledigt"
	FeedbackStatusAbgelehnt = "abgelehnt"
	FeedbackVonKI           = "ki"
	FeedbackVonMensch       = "mensch"
)

// feedbackShortNameWords und feedbackMaxShortName begrenzen den Kurznamen im
// Dateinamen, der aus dem Titel entsteht.
const (
	feedbackShortNameWords = 6
	feedbackMaxShortName   = 40
)

// Feedback ist eine Meldung, wie alle Zugriffswege sie ausgeben.
type Feedback struct {
	// Ref ist der keph:-Verweis, Name der Dateiname, Number die Nummer darin.
	Ref    string `json:"ref"`
	Name   string `json:"name"`
	Number int    `json:"number"`
	// Done sagt, ob die Meldung unter feedback/done/ liegt.
	Done     bool  `json:"done"`
	Revision int64 `json:"revision,omitempty"`

	Title string `json:"title"`
	// PostEnvelope ist der Umschlag (Task 222); alte Meldungen haben keinen.
	PostEnvelope
	Art           string `json:"art"`
	Dringlichkeit string `json:"dringlichkeit"`
	// Betrifft steht nur in Meldungen von vor Task 222.
	Betrifft string `json:"betrifft,omitempty"`
	Status   string `json:"status"`
	Von      string `json:"von"`
	User     string `json:"user,omitempty"`
	Account  string `json:"account,omitempty"`
	Client   string `json:"client,omitempty"`
	Modell   string `json:"modell,omitempty"`
	Sitzung  string `json:"sitzung,omitempty"`
	Version  string `json:"version,omitempty"`

	// Created und Updated sind die Stempel von Kephalaion (Datum und Zeit).
	Created string `json:"created,omitempty"`
	Updated string `json:"updated,omitempty"`
	// Body ist der Text der Meldung, ohne Kopf und ohne Überschrift.
	Body string `json:"body,omitempty"`
	// Problem nennt, was am Kopf nicht stimmt; gemeldet, nicht repariert.
	Problem string `json:"problem,omitempty"`
}

// feedbackDoc ist eine Meldung, zerlegt: die Felder des Kopfs, der Text und
// die Zeilen fremder Felder, die beim Schreiben nicht verloren gehen.
type feedbackDoc struct {
	fields map[string]string
	body   string
	extra  []string
	// problem nennt, was beim Lesen nicht stimmte.
	problem string
}

// feedbackHeading erkennt die Überschrift, die composePostDoc setzt: Meldung
// oder Nachricht, mit Nummer oder im Ausgang ohne.
var feedbackHeading = regexp.MustCompile(`^# (Meldung|Nachricht)( [0-9]+)? — `)

// feedbackKeyLine erkennt eine Zeile, die ein Feld der obersten Ebene beginnt.
var feedbackKeyLine = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.-]*)\s*:`)

// checkFeedbackEnum prüft einen Wert gegen seine Aufzählung.
func checkFeedbackEnum(field, value string, allowed []string) error {
	for _, candidate := range allowed {
		if value == candidate {
			return nil
		}
	}
	if value == "" {
		return docRefErrorf(DocCodeInvalidInput, "%s fehlt; erlaubt sind %s", field, strings.Join(allowed, ", "))
	}
	return docRefErrorf(DocCodeInvalidInput, "%s %q ist nicht erlaubt; erlaubt sind %s", field, value, strings.Join(allowed, ", "))
}

// checkFeedbackFields prüft einen Kopf vor dem Schreiben: Titel, die
// Aufzählungen und die Regel, dass client und modell nur bei von: ki stehen.
// Den Umschlag prüft CheckPostEnvelope.
// Mehrere Verstöße kommen gesammelt.
func checkFeedbackFields(f Feedback) error {
	var problems []string
	add := func(err error) {
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	if strings.TrimSpace(f.Title) == "" {
		problems = append(problems, "title fehlt")
	} else if strings.ContainsAny(f.Title, "\r\n") {
		problems = append(problems, "title enthält einen Zeilenumbruch")
	}
	add(checkFeedbackEnum("art", f.Art, FeedbackArten))
	add(checkFeedbackEnum("dringlichkeit", f.Dringlichkeit, FeedbackDringlichkeiten))
	add(checkFeedbackEnum("status", f.Status, FeedbackStatus))
	add(checkFeedbackEnum("von", f.Von, FeedbackVon))
	if f.Von == FeedbackVonMensch && (f.Client != "" || f.Modell != "") {
		problems = append(problems, "client und modell stehen nur bei von: ki")
	}
	for field, value := range map[string]string{"user": f.User, "account": f.Account, "client": f.Client,
		"modell": f.Modell, "sitzung": f.Sitzung, "version": f.Version} {
		if strings.ContainsAny(value, "\r\n") {
			problems = append(problems, field+" enthält einen Zeilenumbruch")
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return docRefErrorf(DocCodeInvalidInput, "Meldung ungültig: %s", strings.Join(problems, "; "))
}

// feedbackValues sind die Felder des Kopfs einer Meldung als Abbildung.
func feedbackValues(f Feedback) map[string]string {
	values := envelopeValues(f.PostEnvelope)
	for key, value := range map[string]string{
		"title": f.Title, "art": f.Art, "dringlichkeit": f.Dringlichkeit, "betrifft": f.Betrifft,
		"status": f.Status, "von": f.Von, "user": f.User, "account": f.Account, "client": f.Client,
		"modell": f.Modell, "sitzung": f.Sitzung, "version": f.Version,
	} {
		values[key] = value
	}
	return values
}

// composeFeedbackDoc baut den Inhalt einer Meldung: Kopf in fester
// Reihenfolge, die Überschrift „# Meldung <NNN> — <Titel>“ und der Text
// (composePostDoc). Leere Felder fallen weg; extra hängt unverändert hinter
// den eigenen. Die Datei endet mit genau einem Zeilenumbruch.
func composeFeedbackDoc(number string, fields map[string]string, extra []string, body string) string {
	return composePostDoc(number, fields, extra, body)
}

// parseFeedbackDoc zerlegt den Inhalt einer Meldung. Ein Kopf, den yamllite
// nicht versteht, ist kein Fehler: Seine Zeilen bleiben als fremde Felder
// erhalten, die eigenen gelten als leer, problem sagt es.
func parseFeedbackDoc(content string) feedbackDoc {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	doc := feedbackDoc{fields: map[string]string{}}
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		doc.body = feedbackBody(content)
		doc.problem = "kein Kopf"
		return doc
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		doc.body = feedbackBody(content)
		doc.problem = "Kopf ohne schließenden Strich"
		return doc
	}
	doc.body = feedbackBody(strings.Join(lines[end+1:], "\n"))
	block := lines[1:end]
	root, err := yamllite.Parse([]byte(strings.Join(block, "\n")))
	if err != nil || root == nil || root.Kind != yamllite.Mapping {
		for _, line := range block {
			if strings.TrimSpace(line) != "" {
				doc.extra = append(doc.extra, line)
			}
		}
		doc.problem = "Kopf nicht lesbar"
		if err != nil {
			doc.problem += ": " + err.Error()
		}
		return doc
	}
	known := map[string]bool{}
	for _, key := range postFieldOrder {
		known[key] = true
		doc.fields[key] = strings.TrimSpace(root.Get(key).Str())
	}
	keep := false
	for _, line := range block {
		if m := feedbackKeyLine.FindStringSubmatch(line); m != nil {
			keep = !known[m[1]]
		} else if strings.TrimSpace(line) == "" {
			continue
		}
		if keep {
			doc.extra = append(doc.extra, line)
		}
	}
	return doc
}

// feedbackBody ist der Text ohne die Überschrift, die composeFeedbackDoc
// setzt, und ohne Leerraum an den Rändern.
func feedbackBody(text string) string {
	text = strings.TrimSpace(text)
	first, rest, _ := strings.Cut(text, "\n")
	if feedbackHeading.MatchString(first) {
		text = strings.TrimSpace(rest)
	}
	return text
}

// feedbackFromDoc baut die Ausgabe aus einem zerlegten Dokument.
func feedbackFromDoc(doc feedbackDoc) Feedback {
	f := doc.fields
	return Feedback{
		Title: f["title"], PostEnvelope: envelopeFromFields(f), Art: f["art"], Dringlichkeit: f["dringlichkeit"],
		Betrifft: f["betrifft"],
		Status:   f["status"], Von: f["von"], User: f["user"], Account: f["account"], Client: f["client"],
		Modell: f["modell"], Sitzung: f["sitzung"], Version: f["version"], Body: doc.body, Problem: doc.problem,
	}
}

// feedbackShortName ist der Kurzname im Dateinamen: die ersten Wörter des
// Titels, normalisiert wie bei doc_create. Bleibt nichts übrig, heißt er
// meldung.
func feedbackShortName(title string) string {
	words := strings.Fields(title)
	if len(words) > feedbackShortNameWords {
		words = words[:feedbackShortNameWords]
	}
	name, err := NormalizeDocName(strings.Join(words, " "))
	if err != nil {
		return "meldung"
	}
	if len(name) > feedbackMaxShortName {
		name = strings.TrimRight(name[:feedbackMaxShortName], "-")
	}
	return name
}

// FeedbackIdentity sind die Angaben, die das Programm über den Meldenden
// selbst kennt: User und Account vom Node, die Adresse der eigenen
// Collection und die Rechte darauf, wie whoami sie nennt — Rights samt
// Scopes, Dirs die Verzeichnis-Scopes ohne „/“ am Ende. Meldungen und Post
// teilen sie.
type FeedbackIdentity struct {
	User    string
	Account string
	Address string
	Rights  []string
	Dirs    []string
}

// FeedbackStore sind die Aufrufe an Kephalaion, die Meldungen und Post
// brauchen; *kephalaion.Client erfüllt sie, Tests setzen kephtest.Store ein.
type FeedbackStore interface {
	DocStore
	Delete(ctx context.Context, name string, baseRevision int64) (kephalaion.Document, error)
}

// OpenFeedbackStore öffnet den Zugang zur Collection des Projekts;
// austauschbar, damit Tests den Node nicht fragen — auch die anderer Pakete
// (Hüllen, Subkommando), die dafür kephtest.Store einsetzen. Ist
// kephalaion.ok nicht wahr, ist der Fehler DocCodeKephalaionUnavailable.
var OpenFeedbackStore = func(projectDir string) (FeedbackStore, FeedbackIdentity, error) {
	status := KephalaionStatus(projectDir)
	client, user, err := openKephClientStatus(projectDir, "", status)
	if err != nil {
		return nil, FeedbackIdentity{}, err
	}
	return client, FeedbackIdentity{User: user, Account: status.Account, Address: status.Address,
		Rights: status.Rights, Dirs: status.Dirs}, nil
}

// feedbackAccess ist der geöffnete Zugang: Store, Sorte, Nummernvergabe der
// Sorten-Tabelle und wer meldet.
type feedbackAccess struct {
	docs     *UserDocs
	store    FeedbackStore
	kind     DocKind
	identity FeedbackIdentity
}

func openFeedback(projectDir string) (*feedbackAccess, error) {
	store, identity, err := OpenFeedbackStore(projectDir)
	if err != nil {
		return nil, err
	}
	docs, err := NewUserDocs(DocKinds, store, identity.User)
	if err != nil {
		return nil, err
	}
	kind, ok := docs.anyKind(FeedbackKindName)
	if !ok {
		return nil, fmt.Errorf("Sorten-Tabelle ohne %s", FeedbackKindName)
	}
	return &feedbackAccess{docs: docs, store: store, kind: kind, identity: identity}, nil
}

// feedbackKephError übersetzt einen Fehler von Kephalaion wie kephError, mit
// dem Ausweg der Feedback-Werkzeuge bei offenem Ausgang.
func feedbackKephError(err error) error {
	var refErr *DocRefError
	if errors.As(err, &refErr) {
		return err
	}
	if kephalaion.ErrorCode(err) == kephalaion.CodeOutcomeUnknown {
		return &DocRefError{Code: DocCodeOutcomeUnknown, err: fmt.Errorf(
			"%w Nachsehen mit k_playbook_feedback_list (includeDone) bzw. k-playbook feedback list --all, ob der Vorgang geschehen ist; "+
				"nicht noch einmal ausführen", err)}
	}
	return kephError(err)
}

// FeedbackVersion ist die Programmversion, die eine neue Meldung trägt;
// austauschbar für Tests.
var FeedbackVersion = func() string {
	if version := strings.TrimSpace(buildinfo.Version); version != "" {
		return version
	}
	return "unbekannt"
}

// FeedbackCreateOptions sind die Eingaben von CreateFeedback. Ziel, Title,
// Art, Dringlichkeit und Body liefert die Sitzung; Von, Client, Modell und
// Sitzung setzt der Zugriffsweg (MCP: von ki, client aus clientInfo, sonst
// als Parameter). Bei von: ki sind Client, Modell und Sitzung Pflicht, bei
// von: mensch stehen Client und Modell nicht da und Sitzung ist wahlweise.
// Umschlag, User, Account, Version und Status setzt das Programm. Ziel ist
// Pflicht: die Collection-Adresse des Projekts, das die Meldung erledigen
// soll — kein stiller Standard auf die eigene.
type FeedbackCreateOptions struct {
	Ziel          string
	Title         string
	Art           string
	Dringlichkeit string
	Body          string
	Von           string
	Client        string
	Modell        string
	Sitzung       string
}

// FeedbackCreated ist die Antwort von CreateFeedback. Zugestellt ist wahr,
// wenn die Meldung direkt in feedback/ der eigenen Collection liegt; sonst
// wartet sie im Ausgang (Ref unter queue/post/, Number 0).
type FeedbackCreated struct {
	Ref        string   `json:"ref"`
	ID         string   `json:"id"`
	Zugestellt bool     `json:"zugestellt"`
	Number     int      `json:"number,omitempty"`
	Name       string   `json:"name"`
	Revision   int64    `json:"revision"`
	Feedback   Feedback `json:"feedback"`
}

// CreateFeedback sendet eine Meldung über die Post (SendPost): an die eigene
// Collection direkt nach feedback/ mit der nächsten Nummer aus feedback/
// samt done/, an eine andere in den Ausgang queue/post/. Ein offener Ausgang
// zieht nie die nächste Nummer.
func CreateFeedback(ctx context.Context, projectDir string, opts FeedbackCreateOptions) (FeedbackCreated, error) {
	if strings.TrimSpace(opts.Ziel) == "" {
		return FeedbackCreated{}, docRefErrorf(DocCodeInvalidInput,
			"ziel fehlt: die Collection-Adresse <hub>:<collection> des Projekts, das die Meldung erledigen soll")
	}
	sent, err := SendPost(ctx, projectDir, PostSendOptions{Sorte: PostSorteFeedback, Ziel: opts.Ziel,
		Title: opts.Title, Body: opts.Body, Art: opts.Art, Dringlichkeit: opts.Dringlichkeit, Von: opts.Von,
		Client: opts.Client, Modell: opts.Modell, Sitzung: opts.Sitzung})
	if err != nil {
		return FeedbackCreated{}, err
	}
	return FeedbackCreated{Ref: sent.Ref, ID: sent.ID, Zugestellt: sent.Zugestellt, Number: sent.Number,
		Name: sent.Name, Revision: sent.Revision, Feedback: feedbackFromPost(sent.Post)}, nil
}

// feedbackFromPost ist eine gesendete Meldung in der Form der
// Feedback-Werkzeuge.
func feedbackFromPost(p Post) Feedback {
	return Feedback{Ref: p.Ref, Name: p.Name, Number: p.Number, Done: p.Done, Revision: p.Revision, Title: p.Title,
		PostEnvelope: p.PostEnvelope, Art: p.Art, Dringlichkeit: p.Dringlichkeit, Status: p.Status, Von: p.Von,
		User: p.User, Account: p.Account, Client: p.Client, Modell: p.Modell, Sitzung: p.Sitzung,
		Version: p.Version, Created: p.Created, Updated: p.Updated, Body: p.Body, Problem: p.Problem}
}

// stampDoc übernimmt die Stempel von Kephalaion in eine Sendung.
func stampDoc(p *Post, created, updated *kephalaion.Stamp) {
	if created != nil {
		p.Created = created.At
	}
	if updated != nil {
		p.Updated = updated.At
	}
}

// postKephError übersetzt einen Fehler von Kephalaion wie kephError, mit dem
// Ausweg der Post bei offenem Ausgang.
func postKephError(err error) error {
	var refErr *DocRefError
	if errors.As(err, &refErr) {
		return err
	}
	if kephalaion.ErrorCode(err) == kephalaion.CodeOutcomeUnknown {
		return &DocRefError{Code: DocCodeOutcomeUnknown, err: fmt.Errorf(
			"%w Nachsehen mit k_playbook_post_list (includeDone, bzw. ausgang) oder k_playbook_feedback_list, ob die "+
				"Sendung angekommen ist; nicht noch einmal senden", err)}
	}
	return kephError(err)
}
