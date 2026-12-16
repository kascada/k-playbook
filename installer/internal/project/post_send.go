package project

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Senden (Task 222, Etappe 2): eine Nachricht an eine Person oder eine
// Meldung an ein Projekt. Ziel = eigene Collection: direkt in den Eingang
// des Empfängers bzw. nach feedback/, mit der nächsten Nummer des Ziels und
// zugestellt = gesendet. Sonst als queue/post/<id>.md in den Ausgang der
// eigenen Collection, bis der Zusteller (Task 223) sie abholt. Geschrieben
// wird nur in die eigene Collection.

// DocCodeForbidden: Dem Account fehlt ein Recht, das der Vorgang braucht;
// geprüft vorab aus whoami, nichts wurde geschrieben. Die Meldung nennt das
// Recht und die Abhilfe.
const DocCodeForbidden = "forbidden"

// PostRequiredRights sind die Rechte auf die Collection, die die Post dort
// braucht, wo sie fremde Dokumente anfasst — wie bei den Befunden. Ein
// Verzeichnis-Scope über dem Zielverzeichnis ersetzt write und supersede
// (Kephalaion: Unter einem Verzeichnis-Scope schreibt der Account ohne write
// und unabhängig vom Urheber), nicht read.
var PostRequiredRights = FindingsRequiredRights

// postScopeCovers sagt, ob ein Verzeichnis-Scope der Identität dir
// einschließt: gleich oder darüber, an ganzen Segmenten. Die Scopes kommen
// aus dirs und aus den Rechten der Form „dir <pfad>/“.
func postScopeCovers(identity FeedbackIdentity, dir string) bool {
	scopes := append([]string{}, identity.Dirs...)
	for _, right := range identity.Rights {
		if rest, ok := strings.CutPrefix(right, "dir "); ok {
			scopes = append(scopes, rest)
		}
	}
	for _, scope := range scopes {
		scope = strings.Trim(strings.TrimSpace(scope), "/")
		if scope != "" && (dir == scope || strings.HasPrefix(dir, scope+"/")) {
			return true
		}
	}
	return false
}

// postMissingRights sind die Rechte aus PostRequiredRights, die der
// Identität in dir fehlen; ein Verzeichnis-Scope über dir ersetzt alle außer
// read. Leer heißt: Sie darf dort fremde Dokumente anlegen, ändern und
// löschen. checkPostRights und der Zusteller (postdeliver.go) prüfen damit.
func postMissingRights(identity FeedbackIdentity, dir string) []string {
	covered := postScopeCovers(identity, dir)
	var missing []string
	for _, right := range PostRequiredRights {
		if right != "read" && covered {
			continue
		}
		if !slices.Contains(identity.Rights, right) {
			missing = append(missing, right)
		}
	}
	return missing
}

// checkPostRights prüft vorab wie die Vorprüfung der Befunde, ob die
// Identität in dir fremde Dokumente anlegen, ändern und löschen darf: read,
// write und supersede auf die Collection, oder read und ein
// Verzeichnis-Scope über dir. Fehlt etwas, ist das DocCodeForbidden mit dem
// fehlenden Recht und der Abhilfe — statt am Hub zu scheitern. action nennt
// den Vorgang im Satz.
func checkPostRights(identity FeedbackIdentity, dir, action string) error {
	missing := postMissingRights(identity, dir)
	if len(missing) == 0 {
		return nil
	}
	present := strings.Join(identity.Rights, ", ")
	if present == "" {
		present = "keine"
	}
	return docRefErrorf(DocCodeForbidden,
		"%s braucht die Rechte %s auf %s (oder read und einen Verzeichnis-Scope über %s/); es fehlt %s (vorhanden: %s). "+
			"In %s/ liegen Dokumente anderer, und Kephalaion ändert fremde Dokumente nur mit supersede. "+
			"Abhilfe: beim Admin des Hubs das Recht %s für den User %s erbitten. Nichts geschrieben.",
		action, strings.Join(PostRequiredRights, ", "), identity.Address, dir, strings.Join(missing, ", "), present,
		dir, strings.Join(missing, " und "), identity.User)
}

// PostSendOptions sind die Eingaben von SendPost. Sorte, An, Ziel, Title und
// Body liefert die Sitzung, bei feedback dazu Art und Dringlichkeit; Von,
// Client, Modell und Sitzung setzt der Zugriffsweg wie bei den Meldungen.
// Ziel leer heißt: die eigene Collection.
type PostSendOptions struct {
	Sorte         string
	An            string
	Ziel          string
	Title         string
	Body          string
	Art           string
	Dringlichkeit string
	Von           string
	Client        string
	Modell        string
	Sitzung       string
}

// PostSent ist die Antwort von SendPost.
type PostSent struct {
	// Ref ist der keph:-Verweis der Sendung: im Ziel, wenn sie direkt
	// zugestellt wurde, sonst im Ausgang.
	Ref string `json:"ref"`
	ID  string `json:"id"`
	// Zugestellt ist wahr, wenn die Sendung direkt im Ziel liegt; falsch,
	// wenn sie im Ausgang auf den Zusteller wartet.
	Zugestellt bool `json:"zugestellt"`
	// Number ist die Nummer im Ziel; im Ausgang 0.
	Number   int    `json:"number,omitempty"`
	Name     string `json:"name"`
	Revision int64  `json:"revision"`
	Post     Post   `json:"post"`
}

// checkPostInput prüft die Eingaben einer Sendung vor dem Öffnen der
// Collection; Verstöße kommen gesammelt.
func checkPostInput(p Post) error {
	var problems []string
	add := func(err error) {
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	if strings.TrimSpace(p.Title) == "" {
		problems = append(problems, "title fehlt")
	} else if strings.ContainsAny(p.Title, "\r\n") {
		problems = append(problems, "title enthält einen Zeilenumbruch")
	}
	switch p.Sorte {
	case PostSorteNachricht:
		if p.An == "" {
			problems = append(problems, "an fehlt: eine Nachricht geht an einen User")
		} else if !docNamePattern.MatchString(p.An) {
			problems = append(problems, fmt.Sprintf("an %q ist kein gültiger Username", p.An))
		}
		if p.Art != "" || p.Dringlichkeit != "" {
			problems = append(problems, "art und dringlichkeit stehen nur bei sorte: feedback")
		}
	case PostSorteFeedback:
		if p.An != "" {
			problems = append(problems, "an steht nur bei sorte: nachricht — eine Meldung geht an das Projekt der Ziel-Collection")
		}
		add(checkFeedbackEnum("art", p.Art, FeedbackArten))
		add(checkFeedbackEnum("dringlichkeit", p.Dringlichkeit, FeedbackDringlichkeiten))
	default:
		add(checkFeedbackEnum("sorte", p.Sorte, PostSorten))
	}
	if p.Ziel != "" {
		add(CheckPostAddress("ziel", p.Ziel))
	}
	add(checkFeedbackEnum("von", p.Von, FeedbackVon))
	if p.Von == FeedbackVonMensch && (p.Client != "" || p.Modell != "") {
		problems = append(problems, "client und modell stehen nur bei von: ki")
	}
	for field, value := range map[string]string{"client": p.Client, "modell": p.Modell, "sitzung": p.Sitzung} {
		if strings.ContainsAny(value, "\r\n") {
			problems = append(problems, field+" enthält einen Zeilenumbruch")
		}
	}
	if p.Body == "" {
		problems = append(problems, "body fehlt: eine Sendung braucht einen Text")
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return docRefErrorf(DocCodeInvalidInput, "Sendung ungültig: %s", strings.Join(problems, "; "))
	}
	if p.Von == FeedbackVonKI {
		var missing []string
		for _, field := range []struct{ name, value string }{{"client", p.Client}, {"modell", p.Modell}, {"sitzung", p.Sitzung}} {
			if field.value == "" {
				missing = append(missing, field.name)
			}
		}
		if len(missing) > 0 {
			return docRefErrorf(DocCodeInvalidInput,
				"bei von: ki fehlt %s — eine Sitzung nennt Client, Modell und die Sitzung aus der Zeile Sitzung: des Briefings",
				strings.Join(missing, ", "))
		}
	}
	return nil
}

// SendPost sendet eine Nachricht oder Meldung. Ziel = eigene Collection:
// direkt in user/<an>/inbox/ bzw. feedback/ mit der nächsten Nummer des
// Ziels, in einem Zug mit fertigem Inhalt; eine Nachricht an einen anderen
// User prüft vorher die Rechte (checkPostRights). Sonst nach
// queue/post/<id>.md. Ein offener Ausgang (outcome_unknown) wird nicht
// wiederholt.
func SendPost(ctx context.Context, projectDir string, opts PostSendOptions) (PostSent, error) {
	p := Post{
		Title: strings.TrimSpace(opts.Title), PostEnvelope: PostEnvelope{Sorte: strings.TrimSpace(opts.Sorte),
			An: strings.TrimSpace(opts.An), Ziel: strings.TrimSpace(opts.Ziel)},
		Art: strings.TrimSpace(opts.Art), Dringlichkeit: strings.TrimSpace(opts.Dringlichkeit),
		Von: strings.TrimSpace(opts.Von), Client: strings.TrimSpace(opts.Client),
		Modell: strings.TrimSpace(opts.Modell), Sitzung: strings.TrimSpace(opts.Sitzung),
		Body: strings.TrimSpace(strings.ReplaceAll(opts.Body, "\r\n", "\n")),
	}
	if err := checkPostInput(p); err != nil {
		return PostSent{}, err
	}
	access, err := openFeedback(projectDir)
	if err != nil {
		return PostSent{}, err
	}
	identity := access.identity
	if p.Ziel == "" {
		p.Ziel = identity.Address
	}
	now := PostNow()
	id, err := newPostID(now)
	if err != nil {
		return PostSent{}, err
	}
	stamp := now.Format(time.RFC3339)
	p.ID, p.Absender, p.Gesendet = id, identity.Address, stamp
	p.User, p.Account, p.Version = identity.User, identity.Account, FeedbackVersion()
	if p.Sorte == PostSorteFeedback {
		p.Status = FeedbackStatusOffen
	}
	direct := p.Ziel == identity.Address
	if direct {
		p.Zugestellt = stamp
	}
	if problems := CheckPostEnvelope(p.PostEnvelope); len(problems) > 0 {
		return PostSent{}, docRefErrorf(DocCodeInvalidInput, "Umschlag ungültig: %s", strings.Join(problems, "; "))
	}
	if !direct {
		return sendToOutbox(ctx, access, p)
	}

	docs, kindName := access.docs, FeedbackKindName
	if p.Sorte == PostSorteNachricht {
		kindName = InboxKindName
		if p.An != identity.User {
			kind, _ := docs.anyKind(InboxKindName)
			if err := checkPostRights(identity, kind.dirFor(p.An), "Eine Nachricht in den Eingang von "+p.An); err != nil {
				return PostSent{}, err
			}
			if docs, err = NewUserDocs(DocKinds, access.store, p.An); err != nil {
				return PostSent{}, err
			}
		}
	}
	kind, ok := docs.anyKind(kindName)
	if !ok {
		return PostSent{}, fmt.Errorf("Sorten-Tabelle ohne %s", kindName)
	}
	values := postValues(p)
	created, doc, err := docs.createNumberedWith(ctx, kind, kind.dirFor(docs.User()), feedbackShortName(p.Title),
		func(number int) string { return composePostDoc(fmt.Sprintf("%03d", number), values, nil, p.Body) },
		postKephError)
	if err != nil {
		return PostSent{}, err
	}
	p.Ref, p.Name, p.Number, p.Revision = created.Ref, created.Name, created.Number, doc.Revision
	stampDoc(&p, doc.Created, doc.Updated)
	return PostSent{Ref: created.Ref, ID: p.ID, Zugestellt: true, Number: created.Number, Name: created.Name,
		Revision: doc.Revision, Post: p}, nil
}

// sendToOutbox legt eine Sendung als queue/post/<id>.md an.
func sendToOutbox(ctx context.Context, access *feedbackAccess, p Post) (PostSent, error) {
	kind, ok := access.docs.anyKind(PostKindName)
	if !ok {
		return PostSent{}, fmt.Errorf("Sorten-Tabelle ohne %s", PostKindName)
	}
	name := p.ID + ".md"
	doc, err := access.store.Create(ctx, kind.Dir+"/"+name, composePostDoc("", postValues(p), nil, p.Body))
	if err != nil {
		return PostSent{}, postKephError(err)
	}
	p.Ref, p.Name, p.Revision = DocSchemeKeph+":/"+kind.Dir+"/"+name, name, doc.Revision
	stampDoc(&p, doc.Created, doc.Updated)
	return PostSent{Ref: p.Ref, ID: p.ID, Name: name, Revision: doc.Revision, Post: p}, nil
}
