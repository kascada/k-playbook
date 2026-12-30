package project

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// Der Eingang (Task 222, Etappe 3): Listen, Lesen, Ablegen und Löschen. Alle
// vier arbeiten in der eigenen Collection, im Eingang des eigenen Users
// (user/<user>/inbox/ samt done/); Listen, Lesen und Löschen erreichen dazu
// den Ausgang queue/post/. Ablegen und Löschen prüfen vor dem Schreiben die
// Rechte (checkPostRights) nach dem Urheber der Sendung: Eine zugestellte
// Nachricht gehört admin oder ihrem Absender und braucht supersede, eine
// eigene — an sich selbst gesendet, die eigene Sendung im Ausgang — write.

// postEntry ist eine gelesene Sendung samt dem, was Ändern braucht.
type postEntry struct {
	post Post
	name string
	// author ist der Urheber in Kephalaion (created.by), leer wenn unbekannt;
	// er entscheidet, welche Rechte Ablegen und Löschen brauchen.
	author string
}

// postKind ist eine Sorte aus der Tabelle, auch eine mit eigenen Werkzeugen.
func (a *feedbackAccess) postKind(name string) (DocKind, error) {
	kind, ok := a.docs.anyKind(name)
	if !ok {
		return DocKind{}, fmt.Errorf("Sorten-Tabelle ohne %s", name)
	}
	return kind, nil
}

// loadPost liest die Sendungen einer Ablage: im Eingang die des eigenen
// Users samt done/, im Ausgang alle direkt unter queue/post/.
func (a *feedbackAccess) loadPost(ctx context.Context, kindName string) ([]postEntry, error) {
	kind, err := a.postKind(kindName)
	if err != nil {
		return nil, err
	}
	entries, matches, err := a.docs.listKind(ctx, kind, a.docs.User(), false)
	if err != nil {
		return nil, err
	}
	var found []postEntry
	for i, entry := range entries {
		number := 0
		if !kind.Unnumbered {
			n, ok := docNumber(matches[i].file)
			if !ok {
				continue
			}
			number = n
		}
		if matches[i].done && !kind.Done {
			continue
		}
		read, err := a.store.Read(ctx, entry.Name)
		if err != nil {
			return nil, postKephError(err)
		}
		if read.Kind != kephalaion.ReadKindDocument || read.Content == nil {
			// Zwischen list und read gelöscht oder verschoben.
			continue
		}
		p := ParsePost(*read.Content)
		p.Ref, p.Name, p.Number, p.Done, p.Revision = DocSchemeKeph+":/"+entry.Name, matches[i].file, number, matches[i].done, read.Revision
		stampDoc(&p, read.Created, read.Updated)
		author := ""
		if read.Created != nil {
			author = read.Created.By
		}
		found = append(found, postEntry{post: p, name: entry.Name, author: author})
	}
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i].post, found[j].post
		if a.Done != b.Done {
			return !a.Done
		}
		if a.Number != b.Number {
			return a.Number < b.Number
		}
		return found[i].name < found[j].name
	})
	return found, nil
}

// PostListOptions sind die Wahlen von ListPost.
type PostListOptions struct {
	// IncludeDone nimmt die abgelegten Nachrichten unter inbox/done/ mit auf.
	IncludeDone bool
	// Ausgang listet statt des Eingangs die wartenden Sendungen im Ausgang
	// queue/post/ der eigenen Collection, von allen Usern.
	Ausgang bool
}

// PostListing ist die Antwort von ListPost.
type PostListing struct {
	// Items sind die Sendungen ohne Text: im Eingang ungelesene (nicht
	// abgelegte) zuerst, je nach Nummer; im Ausgang nach id, also nach Zeit.
	Items []Post `json:"items"`
	// Unread ist die Zahl der Nachrichten im Eingang, die nicht unter done/
	// liegen; im Ausgang die Zahl der wartenden Sendungen.
	Unread int `json:"unread"`
}

// ListPost listet den eigenen Eingang oder den Ausgang, ohne den Text — den
// liefert ReadPost je Nachricht.
func ListPost(ctx context.Context, projectDir string, opts PostListOptions) (PostListing, error) {
	access, err := openFeedback(projectDir)
	if err != nil {
		return PostListing{}, err
	}
	kindName := InboxKindName
	if opts.Ausgang {
		kindName = PostKindName
	}
	entries, err := access.loadPost(ctx, kindName)
	if err != nil {
		return PostListing{}, err
	}
	listing := PostListing{Items: []Post{}}
	for _, entry := range entries {
		p := entry.post
		if !p.Done {
			listing.Unread++
		} else if !opts.IncludeDone {
			continue
		}
		p.Body = ""
		listing.Items = append(listing.Items, p)
	}
	return listing, nil
}

// findPost sucht eine Sendung nach Verweis oder Nummer: eine Nummer gilt im
// eigenen Eingang samt done/, ein Verweis im eigenen Eingang oder im
// Ausgang. Ein Verweis in den Eingang eines anderen ist foreign_user.
func (a *feedbackAccess) findPost(ctx context.Context, target string) (postEntry, DocKind, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return postEntry{}, DocKind{}, docRefErrorf(DocCodeInvalidInput, "erwartet wird ref oder die Nummer einer Nachricht")
	}
	inbox, err := a.postKind(InboxKindName)
	if err != nil {
		return postEntry{}, DocKind{}, err
	}
	outbox, err := a.postKind(PostKindName)
	if err != nil {
		return postEntry{}, DocKind{}, err
	}
	kind, name, number := inbox, "", 0
	if rest, ok := strings.CutPrefix(target, DocSchemeKeph+":/"); ok {
		rest = strings.Replace(rest, "user/"+docUserSegment+"/", "user/"+a.docs.User()+"/", 1)
		switch m, inInbox := inbox.match(rest); {
		case inInbox && m.user != a.docs.User():
			return postEntry{}, DocKind{}, docRefErrorf(DocCodeForeignUser,
				"%s liegt im Eingang von %s; diese Werkzeuge arbeiten nur im eigenen Eingang", target, m.user)
		case inInbox:
		default:
			if m, ok := outbox.match(rest); ok && !m.done {
				kind = outbox
			} else {
				return postEntry{}, DocKind{}, docRefErrorf(DocCodeWrongDir, "%s liegt weder im eigenen Eingang %s/ noch im Ausgang %s/",
					target, inbox.dirFor(a.docs.User()), outbox.Dir)
			}
		}
		name = rest
	} else {
		n, err := strconv.Atoi(strings.TrimPrefix(target, "#"))
		if err != nil || n < 1 {
			return postEntry{}, DocKind{}, docRefErrorf(DocCodeInvalidInput, "%q ist weder ein keph:-Verweis noch eine Nummer", target)
		}
		number = n
	}
	entries, err := a.loadPost(ctx, kind.Kind)
	if err != nil {
		return postEntry{}, DocKind{}, err
	}
	var hits []postEntry
	for _, entry := range entries {
		if (name != "" && entry.name == name) || (number > 0 && entry.post.Number == number) {
			hits = append(hits, entry)
		}
	}
	switch len(hits) {
	case 0:
		return postEntry{}, DocKind{}, docRefErrorf(DocCodeNotFound, "keine Nachricht %s", target)
	case 1:
		return hits[0], kind, nil
	}
	refs := make([]string, 0, len(hits))
	for _, hit := range hits {
		refs = append(refs, hit.post.Ref)
	}
	return postEntry{}, DocKind{}, docRefErrorf(DocCodeInvalidInput, "die Nummer %d ist mehrdeutig: %s — mit ref wählen",
		number, strings.Join(refs, ", "))
}

// findPostSince ist findPost mit der Vorbedingung since: Liegt die gelesene
// Revision darunter, läuft die Replica nach — kurz warten und neu lesen;
// weicht sie danach ab, ist das foreign_change.
func (a *feedbackAccess) findPostSince(ctx context.Context, target string, since int64) (postEntry, DocKind, error) {
	if since < 0 {
		return postEntry{}, DocKind{}, docRefErrorf(DocCodeInvalidInput, "since_revision %d ist keine Revision", since)
	}
	entry, kind, err := a.findPost(ctx, target)
	for attempt := 1; err == nil && since > 0 && entry.post.Revision < since && attempt <= docEditRetries; attempt++ {
		time.Sleep(docEditWait(attempt))
		entry, kind, err = a.findPost(ctx, entry.post.Ref)
	}
	if err != nil {
		return postEntry{}, DocKind{}, err
	}
	if since > 0 && entry.post.Revision != since {
		return postEntry{}, DocKind{}, &DocRefError{Code: DocCodeForeignChange, err: &DocForeignChange{
			Ref: entry.post.Ref, SinceRevision: since, Revision: entry.post.Revision, UpdatedAt: entry.post.Updated}}
	}
	return entry, kind, nil
}

// ReadPost liest eine Sendung samt Text: eine Nachricht im eigenen Eingang
// (Nummer oder Verweis) oder eine Sendung im Ausgang (Verweis).
func ReadPost(ctx context.Context, projectDir, target string) (Post, error) {
	access, err := openFeedback(projectDir)
	if err != nil {
		return Post{}, err
	}
	entry, _, err := access.findPost(ctx, target)
	if err != nil {
		return Post{}, err
	}
	return entry.post, nil
}

// PostChanged ist die Antwort von DonePost und DeletePost.
type PostChanged struct {
	// Post ist die Nachricht danach: nach dem Ablegen mit neuem Ref und
	// Revision, nach dem Löschen wie zuletzt gelesen.
	Post Post `json:"post"`
	// From ist der Verweis vor dem Vorgang.
	From string `json:"from"`
	// Changed sagt, ob geschrieben wurde; eine schon abgelegte Nachricht
	// noch einmal abzulegen schreibt nichts.
	Changed bool `json:"changed"`
	// Deleted sagt, ob gelöscht wurde.
	Deleted bool `json:"deleted,omitempty"`
}

// DonePost legt eine Nachricht des eigenen Eingangs nach inbox/done/ ab.
// Vorher prüft es die Rechte nach dem Urheber (postRightsFor): Die
// Nachricht gehört meist ihrem Absender oder admin, und Kephalaion
// verschiebt fremde Dokumente nur mit supersede, eigene nur mit write.
// since wie bei UpdateFeedback; 0 heißt ohne Vorbedingung.
func DonePost(ctx context.Context, projectDir, target string, since int64) (PostChanged, error) {
	access, err := openFeedback(projectDir)
	if err != nil {
		return PostChanged{}, err
	}
	inbox, err := access.postKind(InboxKindName)
	if err != nil {
		return PostChanged{}, err
	}
	dir := inbox.dirFor(access.docs.User())
	entry, kind, err := access.findPostSince(ctx, target, since)
	if err != nil {
		return PostChanged{}, err
	}
	if kind.Kind != InboxKindName {
		return PostChanged{}, docRefErrorf(DocCodeWrongDir, "%s liegt im Ausgang; abgelegt wird nur im Eingang — eine wartende Sendung zurückziehen geht mit delete",
			entry.post.Ref)
	}
	if err := checkPostRights(access.identity, dir, "Eine Nachricht abzulegen", postRightsFor(access.identity, entry.author)); err != nil {
		return PostChanged{}, err
	}
	result := PostChanged{Post: entry.post, From: entry.post.Ref}
	if entry.post.Done {
		return result, nil
	}
	to := dir + "/" + docDoneDir + "/" + entry.post.Name
	doc, err := access.store.Rename(ctx, entry.name, to)
	if err != nil {
		return PostChanged{}, postKephError(err)
	}
	if doc.Name != "" {
		to = doc.Name
	}
	result.Post.Ref, result.Post.Done, result.Post.Revision = DocSchemeKeph+":/"+to, true, doc.Revision
	result.Changed = true
	return result, nil
}

// DeletePost löscht eine Nachricht des eigenen Eingangs (offen oder
// abgelegt) oder eine wartende Sendung im Ausgang. Die Rechte prüft es vorab
// für das Verzeichnis und den Urheber der Sendung (postRightsFor); since wie
// bei DonePost, dazu geht die gelesene Revision als base_revision an
// Kephalaion.
func DeletePost(ctx context.Context, projectDir, target string, since int64) (PostChanged, error) {
	access, err := openFeedback(projectDir)
	if err != nil {
		return PostChanged{}, err
	}
	entry, _, err := access.findPostSince(ctx, target, since)
	if err != nil {
		return PostChanged{}, err
	}
	dir := entry.name[:strings.LastIndex(entry.name, "/")]
	if err := checkPostRights(access.identity, dir, "Eine Nachricht zu löschen", postRightsFor(access.identity, entry.author)); err != nil {
		return PostChanged{}, err
	}
	if _, err := access.store.Delete(ctx, entry.name, entry.post.Revision); err != nil {
		return PostChanged{}, postKephError(err)
	}
	return PostChanged{Post: entry.post, From: entry.post.Ref, Changed: true, Deleted: true}, nil
}
