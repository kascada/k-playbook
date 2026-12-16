package project

import (
	"crypto/rand"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// Die Post (Task 222): Nachrichten an eine Person und Meldungen an ein
// Projekt, auch über Collections hinweg. Der Absender schreibt nur in die
// eigene Collection. Liegt das Ziel dort, kommt die Sendung sofort an — eine
// Nachricht in user/<an>/inbox/, eine Meldung in feedback/, je mit der
// nächsten Nummer des Ziels. Liegt es in einer anderen Collection, wartet sie
// als queue/post/<id>.md im Ausgang, bis der Zusteller am Hub (Task 223) sie
// abholt.
//
// Das Format gehört Go wie bei Todos und Meldungen: Ausgang und Eingang
// werden nur über die Werkzeuge gelesen und geschrieben (k_playbook_post_*,
// `k-playbook post`, /k-post; Meldungen über k_playbook_feedback_*). Jede
// Sendung trägt im Frontmatter den Umschlag — sorte, id, an, ziel, absender,
// gesendet, später zugestellt bzw. unzustellbar — und die Herkunft wie heute
// beim Feedback: von, user, account, client, modell, sitzung, version. Eine
// Meldung hat dazu art, dringlichkeit und status. Den Umschlag setzt das
// Programm, nie die Sitzung.

// PostKindName und InboxKindName sind die Sorten von Ausgang und Eingang in
// der Sorten-Tabelle DocKinds.
const (
	PostKindName  = "post"
	InboxKindName = "inbox"
	// PostUndeliverableDir ist das Unterverzeichnis des Ausgangs, in das der
	// Zusteller legt, was er weder zustellen noch zurücksenden kann.
	PostUndeliverableDir = "unzustellbar"
)

// Die Sorten einer Sendung (Feld sorte).
const (
	PostSorteNachricht = "nachricht"
	PostSorteFeedback  = "feedback"
)

// PostSorten sind die erlaubten Werte von sorte.
var PostSorten = []string{PostSorteNachricht, PostSorteFeedback}

// postFieldOrder sind die Felder des Kopfs einer Sendung — Nachricht wie
// Meldung — in der Reihenfolge, in der sie geschrieben werden. betrifft steht
// nur noch in alten Meldungen; es wird gelesen und beim Ändern des Status
// unverändert zurückgeschrieben, aber nie neu gesetzt.
var postFieldOrder = []string{"title", "sorte", "id", "an", "ziel", "absender", "gesendet", "zugestellt",
	"unzustellbar", "art", "dringlichkeit", "betrifft", "status", "von", "user", "account", "client", "modell",
	"sitzung", "version"}

// postQuoted sind die Felder mit freiem Text: Sie stehen immer in doppelten
// Anführungszeichen. Adressen und Zeitpunkte zählen dazu, weil ein „:“ darin
// sonst vom Leser abhängt; die Aufzählungen, id und an bleiben ohne.
var postQuoted = map[string]bool{"title": true, "ziel": true, "absender": true, "gesendet": true,
	"zugestellt": true, "unzustellbar": true, "user": true, "account": true, "client": true, "modell": true,
	"sitzung": true, "version": true}

// PostEnvelope ist der Umschlag einer Sendung.
type PostEnvelope struct {
	// Sorte ist nachricht oder feedback.
	Sorte string `json:"sorte"`
	// ID ist eine ULID, vom Programm beim Senden vergeben; sie bleibt bei
	// Zustellung und Rücksendung gleich und erkennt Doppelte.
	ID string `json:"id"`
	// An ist der User, an den eine Nachricht geht; bei feedback leer.
	An string `json:"an,omitempty"`
	// Ziel und Absender sind Collection-Adressen <hub>:<collection>.
	Ziel     string `json:"ziel"`
	Absender string `json:"absender"`
	// Gesendet ist der Zeitpunkt des Sendens (RFC 3339).
	Gesendet string `json:"gesendet"`
	// Zugestellt ist der Zeitpunkt der Zustellung; bei direkter Zustellung in
	// der eigenen Collection gleich Gesendet, sonst setzt ihn der Zusteller.
	Zugestellt string `json:"zugestellt,omitempty"`
	// Unzustellbar ist der Grund einer Rücksendung, vom Zusteller gesetzt.
	Unzustellbar string `json:"unzustellbar,omitempty"`
}

// envelopeValues sind die Felder des Umschlags als Abbildung.
func envelopeValues(e PostEnvelope) map[string]string {
	return map[string]string{"sorte": e.Sorte, "id": e.ID, "an": e.An, "ziel": e.Ziel, "absender": e.Absender,
		"gesendet": e.Gesendet, "zugestellt": e.Zugestellt, "unzustellbar": e.Unzustellbar}
}

// envelopeFromFields liest den Umschlag aus den Feldern eines Kopfs.
func envelopeFromFields(f map[string]string) PostEnvelope {
	return PostEnvelope{Sorte: f["sorte"], ID: f["id"], An: f["an"], Ziel: f["ziel"], Absender: f["absender"],
		Gesendet: f["gesendet"], Zugestellt: f["zugestellt"], Unzustellbar: f["unzustellbar"]}
}

// postAddressPattern ist die Form einer Collection-Adresse <hub>:<collection>.
var postAddressPattern = regexp.MustCompile(`^([^:\s]+):([^:\s]+)$`)

// CheckPostAddress prüft eine Collection-Adresse: <hub>:<collection>, beide
// Teile nach der Namensregel von Kephalaion. field nennt das Feld im Fehler.
func CheckPostAddress(field, address string) error {
	if address == "" {
		return fmt.Errorf("%s fehlt", field)
	}
	m := postAddressPattern.FindStringSubmatch(address)
	if m == nil {
		return fmt.Errorf("%s %q hat nicht die Form <hub>:<collection>", field, address)
	}
	if err := kephalaion.CheckName("Hub in "+field, m[1]); err != nil {
		return err
	}
	return kephalaion.CheckName("Collection in "+field, m[2])
}

// CheckPostEnvelope prüft einen Umschlag: sorte, id, an je nach Sorte, ziel
// und absender als Adressen, gesendet und — wenn gesetzt — zugestellt als
// Zeitpunkt. Mehrere Verstöße kommen gesammelt; nil heißt gültig. Der
// Zusteller (Task 223) prüft damit, was er abholt.
func CheckPostEnvelope(e PostEnvelope) []string {
	var problems []string
	switch e.Sorte {
	case PostSorteNachricht:
		if e.An == "" {
			problems = append(problems, "an fehlt: eine Nachricht geht an einen User")
		} else if err := kephalaion.CheckName("an", e.An); err != nil {
			problems = append(problems, err.Error())
		}
	case PostSorteFeedback:
		if e.An != "" {
			problems = append(problems, "an steht nur bei sorte: nachricht")
		}
	case "":
		problems = append(problems, "sorte fehlt; erlaubt sind "+strings.Join(PostSorten, ", "))
	default:
		problems = append(problems, fmt.Sprintf("sorte %q ist nicht erlaubt; erlaubt sind %s", e.Sorte, strings.Join(PostSorten, ", ")))
	}
	if !IsULID(e.ID) {
		problems = append(problems, fmt.Sprintf("id %q ist keine ULID", e.ID))
	}
	for _, check := range []struct{ field, value string }{{"ziel", e.Ziel}, {"absender", e.Absender}} {
		if err := CheckPostAddress(check.field, check.value); err != nil {
			problems = append(problems, err.Error())
		}
	}
	for _, check := range []struct {
		field, value string
		required     bool
	}{{"gesendet", e.Gesendet, true}, {"zugestellt", e.Zugestellt, false}} {
		if check.value == "" {
			if check.required {
				problems = append(problems, check.field+" fehlt")
			}
			continue
		}
		if _, err := time.Parse(time.RFC3339Nano, check.value); err != nil {
			problems = append(problems, fmt.Sprintf("%s %q ist kein Zeitpunkt nach RFC 3339", check.field, check.value))
		}
	}
	if strings.ContainsAny(e.Unzustellbar, "\r\n") {
		problems = append(problems, "unzustellbar enthält einen Zeilenumbruch")
	}
	return problems
}

// Post ist eine Sendung — Nachricht im Eingang oder Sendung im Ausgang —,
// wie alle Zugriffswege sie ausgeben.
type Post struct {
	// Ref ist der keph:-Verweis, Name der Dateiname, Number die Nummer darin
	// (im Ausgang 0).
	Ref    string `json:"ref"`
	Name   string `json:"name"`
	Number int    `json:"number,omitempty"`
	// Done sagt, ob die Nachricht unter inbox/done/ liegt.
	Done     bool  `json:"done"`
	Revision int64 `json:"revision,omitempty"`

	Title string `json:"title"`
	PostEnvelope
	// Art, Dringlichkeit und Status stehen nur bei einer Meldung.
	Art           string `json:"art,omitempty"`
	Dringlichkeit string `json:"dringlichkeit,omitempty"`
	Status        string `json:"status,omitempty"`
	Von           string `json:"von"`
	User          string `json:"user,omitempty"`
	Account       string `json:"account,omitempty"`
	Client        string `json:"client,omitempty"`
	Modell        string `json:"modell,omitempty"`
	Sitzung       string `json:"sitzung,omitempty"`
	Version       string `json:"version,omitempty"`

	Created string `json:"created,omitempty"`
	Updated string `json:"updated,omitempty"`
	// Body ist der Text ohne Kopf und ohne Überschrift; nur beim Lesen einer
	// einzelnen Sendung.
	Body string `json:"body,omitempty"`
	// Problem nennt, was am Kopf nicht stimmt; gemeldet, nicht repariert.
	Problem string `json:"problem,omitempty"`
}

// postValues sind die Felder des Kopfs einer Sendung als Abbildung.
func postValues(p Post) map[string]string {
	values := envelopeValues(p.PostEnvelope)
	for key, value := range map[string]string{"title": p.Title, "art": p.Art, "dringlichkeit": p.Dringlichkeit,
		"status": p.Status, "von": p.Von, "user": p.User, "account": p.Account, "client": p.Client,
		"modell": p.Modell, "sitzung": p.Sitzung, "version": p.Version} {
		values[key] = value
	}
	return values
}

// postFromDoc baut die Ausgabe aus einem zerlegten Dokument. Ein Umschlag,
// der die Prüfung nicht besteht, steht als Problem da.
func postFromDoc(doc feedbackDoc) Post {
	f := doc.fields
	p := Post{Title: f["title"], PostEnvelope: envelopeFromFields(f), Art: f["art"],
		Dringlichkeit: f["dringlichkeit"], Status: f["status"], Von: f["von"], User: f["user"],
		Account: f["account"], Client: f["client"], Modell: f["modell"], Sitzung: f["sitzung"],
		Version: f["version"], Body: doc.body, Problem: doc.problem}
	if p.Problem == "" {
		if problems := CheckPostEnvelope(p.PostEnvelope); len(problems) > 0 {
			p.Problem = "Umschlag ungültig: " + strings.Join(problems, "; ")
		}
	}
	return p
}

// postHeadingWord ist das Wort der Überschrift je Sorte.
func postHeadingWord(sorte string) string {
	if sorte == PostSorteFeedback {
		return "Meldung"
	}
	return "Nachricht"
}

// composePostDoc baut den Inhalt einer Sendung: Kopf in fester Reihenfolge,
// die Überschrift „# Nachricht <NNN> — <Titel>“ bzw. „# Meldung <NNN> —
// <Titel>“ — im Ausgang ohne Nummer — und der Text. Leere Felder fallen weg;
// extra hängt unverändert hinter den eigenen. Die Datei endet mit genau einem
// Zeilenumbruch.
func composePostDoc(number string, fields map[string]string, extra []string, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, key := range postFieldOrder {
		value := strings.TrimSpace(fields[key])
		if value == "" {
			continue
		}
		if postQuoted[key] {
			value = quoteYAMLTitle(value)
		}
		b.WriteString(key + ": " + value + "\n")
	}
	for _, line := range extra {
		b.WriteString(line + "\n")
	}
	heading := postHeadingWord(fields["sorte"])
	if fields["sorte"] == "" {
		// Alte Meldungen tragen keine sorte, liegen aber unter feedback/.
		heading = "Meldung"
	}
	if number != "" {
		heading += " " + number
	}
	b.WriteString("---\n\n# " + heading + " — " + strings.TrimSpace(fields["title"]) + "\n")
	if text := strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")); text != "" {
		b.WriteString("\n" + text + "\n")
	}
	return b.String()
}

// ParsePost liest den Inhalt einer Sendung, wie er in Ausgang, Eingang oder
// feedback/ liegt. Was am Kopf oder Umschlag nicht stimmt, steht unter
// Problem; Ref, Name und Number setzt der Aufrufer.
func ParsePost(content string) Post {
	return postFromDoc(parseFeedbackDoc(content))
}

// ComposePost baut den Inhalt einer Sendung aus p, mit number als Nummer in
// der Überschrift (leer im Ausgang). Der Zusteller (Task 223) baut damit das
// Dokument im Ziel, nachdem er zugestellt oder unzustellbar gesetzt hat.
func ComposePost(number string, p Post) string {
	return composePostDoc(number, postValues(p), nil, p.Body)
}

// ulidAlphabet ist Crockfords Base32, wie die ULID-Spezifikation es nimmt.
const ulidAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ulidLength ist die Länge einer ULID in Zeichen: 48 Bit Zeit und 80 Bit
// Zufall, 128 Bit in 26 Zeichen zu je 5 Bit (die ersten zwei Bit sind 0).
const ulidLength = 26

// NewULID erzeugt eine ULID aus der Zeit in Millisekunden und 80 Bit aus
// random. Eine eigene kleine Erzeugung statt einer Abhängigkeit: Gebraucht
// wird nur eine eindeutige, zeitlich sortierbare Kennung, keine Monotonie
// innerhalb derselben Millisekunde.
func NewULID(now time.Time, random io.Reader) (string, error) {
	var data [16]byte
	ms := uint64(now.UnixMilli())
	for i := 5; i >= 0; i-- {
		data[i] = byte(ms)
		ms >>= 8
	}
	if _, err := io.ReadFull(random, data[6:]); err != nil {
		return "", fmt.Errorf("Zufall für die ULID: %w", err)
	}
	return encodeULID(data), nil
}

// encodeULID schreibt 128 Bit als 26 Zeichen Crockford-Base32, vorn mit zwei
// Null-Bits aufgefüllt.
func encodeULID(data [16]byte) string {
	bit := func(j int) byte {
		// j zählt in 130 Bit; die ersten zwei sind 0.
		if j < 2 {
			return 0
		}
		j -= 2
		return (data[j/8] >> (7 - uint(j%8))) & 1
	}
	out := make([]byte, ulidLength)
	for i := range out {
		var v byte
		for k := 0; k < 5; k++ {
			v = v<<1 | bit(i*5+k)
		}
		out[i] = ulidAlphabet[v]
	}
	return string(out)
}

// IsULID sagt, ob s eine ULID in kanonischer Form ist: 26 Zeichen aus
// Crockfords Base32 in Großbuchstaben, das erste höchstens 7.
func IsULID(s string) bool {
	if len(s) != ulidLength || s[0] > '7' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(ulidAlphabet, rune(s[i])) {
			return false
		}
	}
	return true
}

// newPostID ist die ULID einer neuen Sendung; austauschbar für Tests.
var newPostID = func(now time.Time) (string, error) { return NewULID(now, rand.Reader) }

// PostNow ist der Zeitpunkt des Sendens; austauschbar für Tests.
var PostNow = time.Now
