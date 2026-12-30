package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// Der Zusteller (Task 223): `k-playbook post deliver` läuft auf der Hub-VM
// und bringt die Post aus queue/post/ aller Collections in die Eingänge
// (user/<an>/inbox/) und nach feedback/ der Ziel-Collections, oder schickt
// sie mit Grund an den Eingang des Absenders zurück. Er arbeitet allein über
// die Hub-CLI von Kephalaion als Admin, ohne eigenen Account, Node oder
// Grants; Urheber im Protokoll ist darum „admin“, der Absender steht im
// Umschlag. Niemand sonst liest dabei fremde Collections.
//
// Ablauf je Sendung im Ausgang: lesen, prüfen (Umschlag, Hub-Teil von ziel
// gleich dem Alias dieses Hubs, Ziel-Collection vorhanden und ohne Quelle,
// bei einer Nachricht nicht öffentlich und der Empfänger mit den Rechten der
// Post), im Ziel nach der id suchen (samt done/), sonst mit der nächsten
// Nummer des Ziels über `put --create` anlegen — ist der Name inzwischen
// belegt, die nächste Nummer —, danach den Ausgang löschen. So wird nach
// einem Abbruch nichts doppelt zugestellt. Was sich nicht zurücksenden lässt,
// liegt danach unter queue/post/unzustellbar/ der Absender-Collection; dort
// liest der Zusteller nie wieder.

// PostHubCollection ist eine Collection aus `hub collection list --json`.
type PostHubCollection struct {
	Name   string `json:"name"`
	Public bool   `json:"public"`
	// Source ist die Quelle (Repo-URL); leer bei einer gewöhnlichen
	// Collection. In eine Collection mit Quelle schreibt niemand.
	Source string `json:"source"`
}

// PostHubGrant sind die Rechte eines Accounts in einer Collection, wie
// `hub account list --json` sie nennt: Rights samt Scopes, Dirs die
// Verzeichnis-Scopes ohne „/“ am Ende.
type PostHubGrant struct {
	Collection string   `json:"collection"`
	Rights     []string `json:"rights"`
	Dirs       []string `json:"dirs"`
}

// PostHubAccount ist ein Account aus `hub account list --json`.
type PostHubAccount struct {
	Name        string         `json:"name"`
	User        string         `json:"user"`
	Locked      bool           `json:"locked"`
	Collections []PostHubGrant `json:"collections"`
}

// PostHubEntry ist ein Eintrag aus `hub doc list --json --frontmatter`.
type PostHubEntry struct {
	// Kind ist document oder directory.
	Kind string `json:"kind"`
	// Name ist der volle Pfad in der Collection.
	Name string `json:"name"`
	// Frontmatter sind die Felder des Kopfs als Text; leer ohne Kopf.
	Frontmatter map[string]string `json:"-"`
}

// Fehler der Hub-CLI, die der Zusteller unterscheidet.
var (
	// ErrPostHubNameTaken: `put --create` fand den Namen belegt (Exit 4).
	ErrPostHubNameTaken = errors.New("Name im Ziel bereits belegt")
	// ErrPostHubUnknownCollection: Die Collection gibt es nicht (Exit 3).
	ErrPostHubUnknownCollection = errors.New("Collection gibt es nicht")
)

// PostHub sind die Aufrufe an die Hub-CLI, die der Zusteller braucht; die
// Umsetzung über `kephalaion hub …` steht in postdeliver_hub.go, Tests setzen
// eine gestellte ein.
type PostHub interface {
	// Alias ist die Einstellung alias des Hubs, leer wenn sie fehlt.
	Alias(ctx context.Context) (string, error)
	Collections(ctx context.Context) ([]PostHubCollection, error)
	// Accounts sind die Accounts eines Users samt gesperrten.
	Accounts(ctx context.Context, user string) ([]PostHubAccount, error)
	// List listet die Dokumente unter dir, mit Frontmatter; recursive nimmt
	// Unterverzeichnisse mit. Ein fehlendes Verzeichnis ist leer.
	List(ctx context.Context, collection, dir string, recursive bool) ([]PostHubEntry, error)
	Get(ctx context.Context, collection, name string) (string, error)
	// Create legt an, ersetzt nie: ErrPostHubNameTaken, wenn der Name belegt
	// ist, ErrPostHubUnknownCollection ohne Collection.
	Create(ctx context.Context, collection, name, content string) error
	Remove(ctx context.Context, collection, name string) error
}

// PostDeliverOptions sind die Eingaben eines Laufs.
type PostDeliverOptions struct {
	// DryRun liest nur und schreibt, was zugestellt, zurückgesendet oder
	// abgelegt würde.
	DryRun bool
	// Log bekommt je Zustellung, Rücksendung und Ablage eine Zeile (das
	// Journal des Timers), dazu eine Zeile „doppelt:“ je Zustellung oder
	// Rücksendung, die das Ziel schon trug; Errors je Fehler eine. Bei der
	// Ablage ist das Wiederfinden der Abschluss der Ablage und trägt deren
	// einzige Zeile „abgelegt:“ (park).
	Log    io.Writer
	Errors io.Writer
	// Now ist der Zeitpunkt der Zustellung; ohne Angabe PostNow.
	Now func() time.Time
}

// PostDeliverReport zählt, was ein Lauf getan hat.
type PostDeliverReport struct {
	Delivered  int `json:"delivered"`
	Returned   int `json:"returned"`
	Parked     int `json:"parked"`
	Duplicates int `json:"duplicates"`
	Failed     int `json:"failed"`
}

// postDeliverer ist ein Lauf.
type postDeliverer struct {
	hub         PostHub
	opts        PostDeliverOptions
	alias       string
	collections map[string]PostHubCollection
	report      PostDeliverReport
}

// postOutboxDir ist der Ausgang in jeder Collection.
func postOutboxDir() string {
	kind, _ := postKind(PostKindName)
	return kind.Dir
}

// postKind sucht eine Sorte in DocKinds.
func postKind(name string) (DocKind, bool) {
	for _, kind := range DocKinds {
		if kind.Kind == name {
			return kind, true
		}
	}
	return DocKind{}, false
}

// DeliverPost macht einen Durchlauf über alle Collections des Hubs. Ein
// Fehler bei einer Sendung lässt sie im Ausgang liegen und zählt unter
// Failed; die übrigen laufen weiter. Ohne alias des Hubs oder ohne Liste
// der Collections bricht der Lauf ab, bevor er etwas anfasst.
func DeliverPost(ctx context.Context, hub PostHub, opts PostDeliverOptions) (PostDeliverReport, error) {
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	if opts.Errors == nil {
		opts.Errors = io.Discard
	}
	if opts.Now == nil {
		opts.Now = PostNow
	}
	alias, err := hub.Alias(ctx)
	if err != nil {
		return PostDeliverReport{}, fmt.Errorf("Alias des Hubs lesen: %w", err)
	}
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return PostDeliverReport{}, errors.New("die Einstellung alias des Hubs fehlt; ohne sie lässt sich der Hub-Teil " +
			"von ziel nicht prüfen. Abhilfe: kephalaion config set hub alias <alias> (der Alias, unter dem die Nodes " +
			"den Hub eintragen). Nichts zugestellt")
	}
	if err := kephalaion.CheckName("Alias des Hubs", alias); err != nil {
		return PostDeliverReport{}, err
	}
	list, err := hub.Collections(ctx)
	if err != nil {
		return PostDeliverReport{}, fmt.Errorf("Collections des Hubs lesen: %w", err)
	}
	d := &postDeliverer{hub: hub, opts: opts, alias: alias, collections: map[string]PostHubCollection{}}
	for _, c := range list {
		d.collections[c.Name] = c
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	outbox := postOutboxDir()
	for _, c := range list {
		if c.Source != "" {
			// In eine Collection mit Quelle schreibt niemand, also auch
			// niemand in ihren Ausgang.
			continue
		}
		entries, err := hub.List(ctx, c.Name, outbox, false)
		if err != nil {
			d.fail(c.Name, outbox+"/", err)
			continue
		}
		for _, entry := range entries {
			if entry.Kind != "document" || path.Dir(entry.Name) != outbox {
				// Nur der Ausgang selbst; unzustellbar/ fasst der Zusteller
				// nie wieder an.
				continue
			}
			if err := d.handle(ctx, c.Name, entry.Name); err != nil {
				d.fail(c.Name, entry.Name, err)
			}
		}
	}
	return d.report, nil
}

// fail schreibt einen Fehler ins Journal und zählt ihn.
func (d *postDeliverer) fail(collection, name string, err error) {
	d.report.Failed++
	fmt.Fprintf(d.opts.Errors, "FEHLER %s:%s: %s\n", collection, name, oneLine(err.Error()))
}

// logf schreibt eine Zeile ins Journal; im Probelauf mit „probe:“ vorn.
func (d *postDeliverer) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if d.opts.DryRun {
		line = "probe: " + line
	}
	fmt.Fprintln(d.opts.Log, line)
}

// postTarget ist, wohin eine Sendung geht: Collection und Ablage.
type postTarget struct {
	collection string
	dir        string
}

// handle stellt eine Sendung zu oder sendet sie zurück.
func (d *postDeliverer) handle(ctx context.Context, collection, name string) error {
	content, err := d.hub.Get(ctx, collection, name)
	if err != nil {
		return fmt.Errorf("lesen: %w", err)
	}
	p := ParsePost(content)
	target, reason, err := d.check(ctx, p)
	if err != nil {
		return err
	}
	// Absender ist die Collection, in der die Sendung liegt, nicht das Feld im
	// Umschlag: Der Zusteller setzt absender auf sie, ein abweichender Wert
	// wird überschrieben und im Journal genannt. So kann niemand als eine
	// andere Collection schreiben, und eine Sendung, deren Node den Hub unter
	// einem anderen Alias führt, kommt trotzdem an.
	note := ""
	if sender := d.alias + ":" + collection; p.Absender != sender {
		if p.Absender != "" {
			note = fmt.Sprintf("; absender %q durch %q ersetzt", p.Absender, sender)
		}
		p.Absender = sender
	}
	if reason == "" {
		return d.deliver(ctx, collection, name, p, target, note)
	}
	return d.returnToSender(ctx, collection, name, content, p, reason, note)
}

// check prüft eine Sendung. Zurück kommt das Ziel oder der Grund, warum sie
// unzustellbar ist; ein Fehler heißt, die Prüfung selbst scheiterte.
func (d *postDeliverer) check(ctx context.Context, p Post) (postTarget, string, error) {
	if p.Problem != "" {
		return postTarget{}, "Umschlag kaputt: " + oneLine(strings.TrimPrefix(p.Problem, "Umschlag ungültig: ")), nil
	}
	if strings.TrimSpace(p.Title) == "" {
		return postTarget{}, "Umschlag kaputt: title fehlt", nil
	}
	hubPart, collection, _ := strings.Cut(p.Ziel, ":")
	if hubPart != d.alias {
		return postTarget{}, fmt.Sprintf("Ziel %s liegt auf einem anderen Hub als diesem (%s)", p.Ziel, d.alias), nil
	}
	c, ok := d.collections[collection]
	if !ok {
		return postTarget{}, fmt.Sprintf("Ziel-Collection %s gibt es auf diesem Hub nicht", collection), nil
	}
	if c.Source != "" {
		return postTarget{}, fmt.Sprintf("Ziel-Collection %s hat eine Quelle; dort schreibt niemand", collection), nil
	}
	if p.Sorte == PostSorteFeedback {
		kind, _ := postKind(FeedbackKindName)
		return postTarget{collection: collection, dir: kind.Dir}, "", nil
	}
	if c.Public {
		return postTarget{}, fmt.Sprintf("Ziel-Collection %s ist öffentlich; jeder, der sie lesen darf, läse auch die Eingänge",
			collection), nil
	}
	kind, _ := postKind(InboxKindName)
	dir := kind.dirFor(p.An)
	reason, err := d.checkRecipient(ctx, p.An, collection, dir)
	if err != nil {
		return postTarget{}, "", err
	}
	if reason != "" {
		return postTarget{}, reason, nil
	}
	return postTarget{collection: collection, dir: dir}, "", nil
}

// checkRecipient prüft, ob der User an einen nicht gesperrten Account mit den
// Rechten der Post auf die Ziel-Collection hat — dieselbe Regel, mit der
// DonePost und DeletePost eine zugestellte Nachricht prüfen
// (PostRequiredRights): read und supersede, oder read und ein
// Verzeichnis-Scope über seinem Eingang; write braucht er nicht. Ohne
// supersede könnte er die zugestellte Nachricht, deren Urheber „admin“ ist,
// weder ablegen noch löschen. Zurück kommt der Grund, leer wenn es passt.
func (d *postDeliverer) checkRecipient(ctx context.Context, user, collection, dir string) (string, error) {
	accounts, err := d.hub.Accounts(ctx, user)
	if err != nil {
		return "", fmt.Errorf("Accounts von %s lesen: %w", user, err)
	}
	var open []PostHubAccount
	for _, account := range accounts {
		if account.User == user && !account.Locked {
			open = append(open, account)
		}
	}
	if len(open) == 0 {
		if len(accounts) > 0 {
			return fmt.Sprintf("Account des Empfängers %s ist gesperrt", user), nil
		}
		return fmt.Sprintf("Empfänger %s hat keinen Account auf diesem Hub", user), nil
	}
	var best []string
	found := false
	for _, account := range open {
		for _, grant := range account.Collections {
			if grant.Collection != collection {
				continue
			}
			missing := postMissingRights(FeedbackIdentity{Rights: grant.Rights, Dirs: grant.Dirs}, dir, PostRequiredRights)
			if len(missing) == 0 {
				return "", nil
			}
			if !found || len(missing) < len(best) {
				best, found = missing, true
			}
		}
	}
	if !found {
		return "Empfänger hat kein read auf dem Ziel", nil
	}
	return fmt.Sprintf("Empfänger hat kein %s auf dem Ziel", strings.Join(best, " und ")), nil
}

// targetState liest die Ablage dir samt done/: ob dort schon ein Dokument
// mit der id liegt, und die nächste Nummer.
func (d *postDeliverer) targetState(ctx context.Context, collection, dir, id string) (string, int, error) {
	entries, err := d.hub.List(ctx, collection, dir, true)
	if err != nil {
		return "", 0, err
	}
	highest := 0
	for _, entry := range entries {
		parent := path.Dir(entry.Name)
		if entry.Kind != "document" || (parent != dir && parent != dir+"/"+docDoneDir) {
			continue
		}
		if entry.Frontmatter["id"] == id {
			return entry.Name, 0, nil
		}
		if n, ok := docNumber(path.Base(entry.Name)); ok && n > highest {
			highest = n
		}
	}
	return "", highest + 1, nil
}

// place legt p mit der nächsten Nummer unter dir an, außer es liegt dort
// schon (id); ist der Name belegt, die nächste Nummer. Zurück kommt der Name
// im Ziel und ob es schon da war.
func (d *postDeliverer) place(ctx context.Context, collection, dir string, p Post) (string, bool, error) {
	existing, number, err := d.targetState(ctx, collection, dir, p.ID)
	if err != nil {
		return "", false, err
	}
	if existing != "" {
		return existing, true, nil
	}
	short := feedbackShortName(p.Title)
	for attempt := 0; attempt < docCreateAttempts; attempt++ {
		name := dir + "/" + docFileName(number, short)
		if d.opts.DryRun {
			return name, false, nil
		}
		err := d.hub.Create(ctx, collection, name, ComposePost(fmt.Sprintf("%03d", number), p))
		if err == nil {
			return name, false, nil
		}
		if !errors.Is(err, ErrPostHubNameTaken) {
			return "", false, fmt.Errorf("anlegen %s:%s: %w", collection, name, err)
		}
		number++
	}
	return "", false, fmt.Errorf("%d Nummern nacheinander in %s:%s/ belegt", docCreateAttempts, collection, dir)
}

// removeOutbox löscht die Sendung aus dem Ausgang.
func (d *postDeliverer) removeOutbox(ctx context.Context, collection, name string) error {
	if d.opts.DryRun {
		return nil
	}
	if err := d.hub.Remove(ctx, collection, name); err != nil {
		return fmt.Errorf("aus dem Ausgang löschen: %w", err)
	}
	return nil
}

// deliver legt die Sendung im Ziel ab und löscht den Ausgang; note hängt an
// der Zeile im Journal.
func (d *postDeliverer) deliver(ctx context.Context, collection, name string, p Post, target postTarget, note string) error {
	p.Zugestellt = d.opts.Now().UTC().Format(time.RFC3339)
	placed, existed, err := d.place(ctx, target.collection, target.dir, p)
	if err != nil {
		return err
	}
	if err := d.removeOutbox(ctx, collection, name); err != nil {
		return err
	}
	if existed {
		d.report.Duplicates++
		d.logf("doppelt: %s:%s liegt schon als %s:%s (id %s); Ausgang gelöscht", collection, name, target.collection,
			placed, p.ID)
		return nil
	}
	d.report.Delivered++
	d.logf("zugestellt: %s:%s → %s:%s (%s, id %s)%s", collection, name, target.collection, placed, p.Sorte, p.ID, note)
	return nil
}

// returnToSender schickt die Sendung mit Grund an den Eingang des Absenders
// in der Collection, in der sie liegt; geht das nicht, legt es sie unter
// queue/post/unzustellbar/ ab. note hängt an der Zeile im Journal.
func (d *postDeliverer) returnToSender(ctx context.Context, collection, name, content string, p Post, reason, note string) error {
	user := strings.TrimSpace(p.User)
	why := ""
	switch {
	case kephalaion.CheckName("user", user) != nil:
		why = "kein lesbarer user im Umschlag"
	case !IsULID(p.ID):
		why = "keine lesbare id im Umschlag"
	}
	if why != "" {
		return d.park(ctx, collection, name, content, p, reason+"; Rücksendung unmöglich: "+why)
	}
	p.Zugestellt = ""
	p.Unzustellbar = oneLine(reason)
	kind, _ := postKind(InboxKindName)
	dir := kind.dirFor(user)
	placed, existed, err := d.place(ctx, collection, dir, p)
	if err != nil {
		return err
	}
	if err := d.removeOutbox(ctx, collection, name); err != nil {
		return err
	}
	if existed {
		d.report.Duplicates++
		d.logf("doppelt: %s:%s liegt schon zurückgesendet als %s:%s (id %s); Ausgang gelöscht", collection, name,
			collection, placed, p.ID)
		return nil
	}
	d.report.Returned++
	d.logf("zurückgesendet: %s:%s → %s:%s (id %s): %s%s", collection, name, collection, placed, p.ID, p.Unzustellbar,
		note)
	return nil
}

// park verschiebt die Sendung unverändert nach queue/post/unzustellbar/<id>.md
// derselben Collection — bei unlesbarer id unter dem Namen aus dem Ausgang.
// Abgeschlossen ist die Ablage erst, wenn der Ausgang gelöscht ist; erst dann
// kommen die Zeile „abgelegt:“ und der Zähler Parked (parked). Liegt unter
// dem Namen schon derselbe Inhalt, ist das kein Doppeltes, sondern der Rest
// einer Ablage, deren Ausgang noch nicht gelöscht ist: Entweder ging die
// Antwort von `put --create` verloren, oder das Löschen scheiterte im
// vorigen Lauf. Beide Fälle sind am Hub nicht zu unterscheiden; beide enden
// mit dem Löschen und der einen Zeile „abgelegt:“. So steht jede Ablage genau
// einmal im Journal: Scheitert das Löschen, steht im ersten Lauf nur die
// Fehlerzeile, im nächsten die Zeile „abgelegt:“. In Kauf genommen: Kommt
// die Antwort von Remove nicht an, obwohl gelöscht wurde, fehlt die Zeile;
// die Fehlerzeile steht. Ein anderer Inhalt unter dem Namen bekommt den
// nächsten freien Namen <id>-<n>.md.
func (d *postDeliverer) park(ctx context.Context, collection, name, content string, p Post, reason string) error {
	base := strings.TrimSuffix(path.Base(name), ".md")
	if IsULID(p.ID) {
		base = p.ID
	}
	dir := postOutboxDir() + "/" + PostUndeliverableDir
	for attempt := 1; attempt <= docCreateAttempts; attempt++ {
		file := base + ".md"
		if attempt > 1 {
			file = fmt.Sprintf("%s-%d.md", base, attempt)
		}
		parked := dir + "/" + file
		if d.opts.DryRun {
			return d.parked(ctx, collection, name, parked, reason)
		}
		err := d.hub.Create(ctx, collection, parked, content)
		if errors.Is(err, ErrPostHubNameTaken) {
			existing, getErr := d.hub.Get(ctx, collection, parked)
			if getErr != nil {
				return fmt.Errorf("lesen %s:%s: %w", collection, parked, getErr)
			}
			if existing != content {
				continue
			}
			return d.parked(ctx, collection, name, parked, reason)
		}
		if err != nil {
			return fmt.Errorf("ablegen %s:%s: %w", collection, parked, err)
		}
		return d.parked(ctx, collection, name, parked, reason)
	}
	return fmt.Errorf("%d Namen in %s:%s/ für %s belegt", docCreateAttempts, collection, dir, base)
}

// parked schließt eine Ablage ab: den Ausgang löschen, dann die Zeile
// „abgelegt:“ und Parked. Scheitert das Löschen, kommt nur der Fehler.
func (d *postDeliverer) parked(ctx context.Context, collection, name, parked, reason string) error {
	if err := d.removeOutbox(ctx, collection, name); err != nil {
		return err
	}
	d.report.Parked++
	d.logf("abgelegt: %s:%s → %s:%s: %s", collection, name, collection, parked, oneLine(reason))
	return nil
}

// Summary ist die Schlusszeile eines Laufs.
func (r PostDeliverReport) Summary() string {
	return fmt.Sprintf("Fertig: %d zugestellt, %d zurückgesendet, %d abgelegt, %d doppelt, %d Fehler.",
		r.Delivered, r.Returned, r.Parked, r.Duplicates, r.Failed)
}

// Busy sagt, ob der Lauf etwas getan hat oder gescheitert ist.
func (r PostDeliverReport) Busy() bool {
	return r.Delivered+r.Returned+r.Parked+r.Duplicates+r.Failed > 0
}
