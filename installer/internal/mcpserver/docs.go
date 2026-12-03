package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// k_playbook_doc_read ist eine dünne Hülle über project.ResolveDocRef, dem
// Zugriffsweg, den auch das Subkommando `k-playbook read` benutzt. Der
// Verweis im Präfixschema (defaults/docs/handbook/verweisschema.md) ist der dauerhafte Vertrag
// des Werkzeugs: welche Quelle dahinter liegt — die Collection des Projekts,
// die mitgelieferten Texte in Kephalaion oder eine Datei des Projekts —,
// sieht der Aufrufer nicht. Gelesen wird bei jedem Aufruf frisch.
const docToolRead = "k_playbook_doc_read"

// docReadInput trägt projectDir wie die übrigen Familien: Pflicht im Vertrag,
// optional im Schema, geprüft in checkProjectDir.
type docReadInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Ref        string `json:"ref" jsonschema:"Pflicht. Der Verweis im Präfixschema, so wie er im Text steht: project:/<pfad> für eine Datei des Projekts ab seiner Wurzel, keph:/<pfad> für ein Dokument der Projekt-Collection (~ als ganzer Pfadteil steht für den eigenen User), k-playbook:/instructions/on-demand/thema.md für eine mitgelieferte oder lokale Datei oder k-playbook:/instructions/always/ (mit / am Ende) für das zusammengebaute Verzeichnis — das einzige; jeder andere Verweis mit / am Ende, etwa k-playbook:/instructions/on-demand/, k-playbook:/reviews/ oder project:/docs/, ist invalid_input, weil der Dateiname fehlt. Unter k-playbook: werden instructions/, reviews/, guidelines/ und commands/ aufgelöst (etwa k-playbook:/guidelines/betrieb.md, k-playbook:/commands/k-upgrade.md), dazu die Vorlagen docs/<pfad>/README.md und die Seiten des Handbuchs docs/handbook/<seite>.md (beides nur mitgeliefert); andere k-playbook:-Pfade sind unsupported."`
	Includes   *bool  `json:"includes,omitempty" jsonschema:"Include-Zeilen (include: <verweis>) durch den Rumpf des Ziels ersetzen, rekursiv. Standard true. Mit false kommt der Rohtext, Include-Zeilen bleiben lesbar stehen — das Gegenstück zu k-playbook read --raw."`
	Lines      string `json:"lines,omitempty" jsonschema:"Nur diese Zeilen liefern: von-bis, 1-basiert und einschließlich (etwa 10-20), oder von- bis zum Ende. Wirkt nach dem Einsetzen der Includes, nur auf eine Einzeldatei; schließt section aus."`
	Section    string `json:"section,omitempty" jsonschema:"Nur den Abschnitt liefern, der mit dieser Überschriftenzeile beginnt, genau wie sie im Dokument steht (etwa ## Intent): bis vor die nächste Überschrift gleicher oder höherer Ebene, außerhalb von Code-Blöcken, erster Treffer. Kein Treffer: section_not_found. Nur auf eine Einzeldatei; schließt lines aus."`
}

// docEnvelope ist die Antwortform von k_playbook_doc_read. Die Felder der
// Antwort sind Zeiger, damit eine Fehlerantwort sie gar nicht erst trägt,
// eine Erfolgsantwort aber immer — auch content "", parts [] und includes [].
type docEnvelope struct {
	OK         bool                  `json:"ok"`
	Tool       string                `json:"tool"`
	ProjectDir string                `json:"projectDir"`
	Ref        string                `json:"ref,omitempty"`
	Directory  *bool                 `json:"directory,omitempty"`
	Content    *string               `json:"content,omitempty"`
	Disabled   *bool                 `json:"disabled,omitempty"`
	Hint       string                `json:"hint,omitempty"`
	Parts      *[]project.DocPart    `json:"parts,omitempty"`
	Problems   *[]string             `json:"problems,omitempty"`
	Includes   *[]project.DocInclude `json:"includes,omitempty"`
	Revision   int64                 `json:"revision,omitempty"`
	TotalLines *int                  `json:"totalLines,omitempty"`
	Error      *errorEnvelope        `json:"error,omitempty"`
}

// docReadDescription ist die Werkzeugbeschreibung von k_playbook_doc_read;
// ein Test prüft, dass sie keine Sorten nennt, die keine Lesersorten sind.
const docReadDescription = "Liest, was hinter einem Verweis im Präfixschema steht — project:/… eine Datei des Projekts ab seiner " +
	"Wurzel, keph:/… ein Dokument der Projekt-Collection über den Kephalaion-Node (~ steht für den eigenen User; " +
	"Anbindung nicht bereit: kephalaion_unavailable, kein Rückfall), k-playbook:/… lokal und mitgeliefert schon " +
	"gegeneinander aufgelöst, dieselbe Überlagerung wie documents in k_playbook_briefing: eine lokale Datei ersetzt " +
	"die gleichnamige mitgelieferte, eine leere schaltet sie ab; die lokale Fassung von instructions und reviews " +
	"liegt in der Collection des Projekts unter keph:/k-playbook/<sorte>/; guidelines/ gibt es nur mitgeliefert, " +
	"ohne lokale Fassung. Über beiden liegen für instructions/always/ und instructions/on-demand/ die eigenen " +
	"Anweisungen des Users unter keph:/user/<user>/instructions/, rein ergänzend: ein neuer Name kommt hinzu " +
	"(origin user), ein gleicher ergänzt den Eintrag darunter als Nachsatz bzw. eigener Teil dahinter (user+), " +
	"eine leere eigene Datei schaltet nichts ab und steht unter problems. Sorten unter k-playbook:: instructions/, " +
	"reviews/, guidelines/, commands/ (der Text eines Commands, dessen Hülle beim Assistenten liegt), dazu " +
	"docs/<pfad>/README.md — die Vorlage für keph:/docs/<pfad>/README.md — und docs/handbook/<seite>.md — eine Seite " +
	"des Handbuchs von k-playbook —, beides nur mitgeliefert, ohne lokale Fassung. " +
	"Nicht jeder Slash-Command hat einen Text unter commands/: Manche Assistenten-Dateien enthalten die vollständige Anweisung. " +
	"Leite keinen k-playbook:-Verweis allein aus einem Command-Namen ab; verwende den ausdrücklich genannten Verweis. " +
	"Eine Datei kommt mit Frontmatter; k-playbook:/instructions/always/ (mit / am Ende) baut das Verzeichnis zu " +
	"einem Text zusammen (Teile mit Ziffer vorn, numerisch sortiert, ohne Frontmatter) — andere Verzeichnisse " +
	"liest du einzeln mit Dateinamen, mit / am Ende sind sie invalid_input. Include-Zeilen (include: <verweis>, " +
	"absolut oder relativ im selben Präfix) sind schon durch den Rumpf des Ziels ersetzt, rekursiv bis Tiefe 10; " +
	"includes: false liefert den Rohtext. Die Antwort trägt content, disabled (abgeschaltete Datei: leer, kein " +
	"Fehler, mit hint), parts (name, origin, location — bei einem lokalen Teil aus der Collection sein keph:-Ort, " +
	"auch wenn er abschaltet —, disabled), problems (übergangene Dateien und Teile, deren Include " +
	"scheiterte — mit Kette), includes (ref, origin, location, depth, disabled — die eingesetzten Ziele), totalLines (Zeilen " +
	"des ganzen Inhalts) und bei keph: revision (für since_revision der Änderungswerkzeuge). lines (von-bis oder " +
	"von-) oder section (eine Überschriftenzeile wie ## Intent, bis vor die nächste gleicher oder höherer Ebene) " +
	"liefern nur einen Teil einer Einzeldatei, nach dem Einsetzen der Includes; fehlt die Überschrift: " +
	"section_not_found. Ein unbekannter " +
	"Verweis ist ein Fehler (not_found) — dann nicht selbst auf der Platte suchen; ein Include-Zyklus ist " +
	"include_cycle, eine Kette über Tiefe 10 include_too_deep, jeweils mit der Kette in der Meldung. Hülle über " +
	"`k-playbook read`."

func addDocTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: docToolRead, Description: docReadDescription}, docReadTool)
	addUserDocTools(server)
	addTaskCreateTool(server)
	addDocEditTools(server)
	addDocsWorkTools(server)
	addDocsOrderTools(server)
}

// projectDocLayers ist austauschbar, damit Tests keph:-Verweise ohne Node
// lesen.
var projectDocLayers = project.ProjectDocLayers

func docReadTool(ctx context.Context, req *mcp.CallToolRequest, input docReadInput) (*mcp.CallToolResult, any, error) {
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return docErrorResult(projectDir, input.Ref, projectDirErrorCode(err), err), nil, nil
	}
	opts := project.DocReadOptions{Raw: input.Includes != nil && !*input.Includes, Lines: input.Lines, Section: input.Section}
	result, err := project.ResolveDocRefWith(ctx, projectDocLayers(projectDir), input.Ref, opts)
	if err != nil {
		code := project.DocRefErrorCode(err)
		if code == "" {
			code = "read_failed"
		}
		return docErrorResult(projectDir, input.Ref, code, err), nil, nil
	}
	return jsonToolResult(docEnvelope{
		OK: true, Tool: docToolRead, ProjectDir: projectDir,
		Ref: result.Ref, Directory: &result.Directory, Content: &result.Content,
		Disabled: &result.Disabled, Hint: result.Hint, Parts: &result.Parts, Problems: &result.Problems,
		Includes: &result.Includes, Revision: result.Revision, TotalLines: &result.TotalLines,
	}, false), nil, nil
}

func docErrorResult(projectDir string, ref string, code string, err error) *mcp.CallToolResult {
	return jsonToolResult(docEnvelope{
		OK: false, Tool: docToolRead, ProjectDir: projectDir, Ref: ref,
		Error: &errorEnvelope{Code: code, Message: err.Error()},
	}, true)
}

// Die Werkzeuge für nummerierte Dokumente in der Collection des Projekts —
// Hüllen über project.UserDocs, dem Weg, den auch `k-playbook doc` geht. Die
// erlaubten Werte von kind kommen aus der Sorten-Tabelle project.DocKinds.
const (
	docToolCreate = "k_playbook_doc_create"
	docToolList   = "k_playbook_doc_list"
	docToolDone   = "k_playbook_doc_done"
	docToolReopen = "k_playbook_doc_reopen"
)

// openUserDocs ist austauschbar, damit Tests den Node nicht fragen.
var openUserDocs = project.OpenUserDocs

type docCreateInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Kind       string `json:"kind" jsonschema:"Pflicht. Die Sorte des Dokuments."`
	Name       string `json:"name" jsonschema:"Pflicht. Der Kurzname; k-playbook macht ihn passend (Kleinbuchstaben, Bindestriche) und setzt die Nummer davor."`
}

type docListInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Kind       string `json:"kind" jsonschema:"Pflicht. Die Sorte."`
	User       string `json:"user,omitempty" jsonschema:"Wessen Dokumente: leer der eigene User, * alle, sonst ein Username. Greift nur bei Sorten mit Userbereich."`
	Done       bool   `json:"done,omitempty" jsonschema:"Auch die Erledigten unter done/ zeigen. Ohne weitere Angabe kommt eine Seite (Standard-limit), nicht alle."`
	Number     int    `json:"number,omitempty" jsonschema:"Nur Dokumente mit dieser Nummer (führende Ziffernfolge des Dateinamens, als Zahl verglichen: 7 und 007 sind gleich); trifft mehr als eines, kommen alle. Bei einer Sorte ohne Nummern invalid_input."`
	Name       string `json:"name,omitempty" jsonschema:"Nur Dokumente, deren Dateiname diesen Teilstring enthält, ohne Beachtung der Groß- und Kleinschreibung."`
	Limit      int    `json:"limit,omitempty" jsonschema:"Höchstens so viele Einträge; Standard 50, Obergrenze 200 mit compact, 50 ohne. Zusätzlich bricht die Seite bei etwa 15000 Zeichen ab (mindestens ein Eintrag); dann sind truncated und next gesetzt."`
	After      string `json:"after,omitempty" jsonschema:"Der ref des letzten Eintrags der vorigen Seite (next.after); geliefert werden Einträge mit größerem ref. Die Liste ist nach ref sortiert."`
	Compact    bool   `json:"compact,omitempty" jsonschema:"Nur ref, title und done je Eintrag (problem nur, wenn es eines gibt), ohne user, created und updated."`
}

type docMoveInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Ref        string `json:"ref" jsonschema:"Pflicht. Der keph:-Verweis auf ein eigenes Dokument, etwa keph:/user/~/tasks/100-name.md; ~ steht für den eigenen User."`
}

// docCreateEnvelope, docListEnvelope und docMoveEnvelope sind die
// Antwortformen; die Felder des Ergebnisses fehlen bei einem Fehler.
type docCreateEnvelope struct {
	OK         bool   `json:"ok"`
	Tool       string `json:"tool"`
	ProjectDir string `json:"projectDir"`
	*project.DocCreated
	Error *errorEnvelope `json:"error,omitempty"`
}

type docListEnvelope struct {
	OK         bool   `json:"ok"`
	Tool       string `json:"tool"`
	ProjectDir string `json:"projectDir"`
	*project.DocList
	Error *errorEnvelope `json:"error,omitempty"`
}

type docMoveEnvelope struct {
	OK         bool   `json:"ok"`
	Tool       string `json:"tool"`
	ProjectDir string `json:"projectDir"`
	*project.DocMoved
	Error *errorEnvelope `json:"error,omitempty"`
}

// docKindSchema bildet das Eingabeschema aus dem Typ und setzt die erlaubten
// Werte von kind aus der Sorten-Tabelle.
func docKindSchema[T any]() *jsonschema.Schema {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Sprintf("Schema für %T: %v", *new(T), err))
	}
	if prop, ok := schema.Properties["kind"]; ok {
		for _, name := range project.DocKindNames(project.DocKinds) {
			prop.Enum = append(prop.Enum, name)
		}
	}
	return schema
}

// docErrorCode liefert den Code eines Fehlers der doc-Werkzeuge; ohne Code
// ist es ein Fehler der Umgebung.
func docErrorCode(err error) string {
	if code := project.DocRefErrorCode(err); code != "" {
		return code
	}
	return "failed"
}

func addUserDocTools(server *mcp.Server) {
	kinds := strings.Join(project.DocKindNames(project.DocKinds), ", ")
	mcp.AddTool(server, &mcp.Tool{
		Name:        docToolCreate,
		InputSchema: docKindSchema[docCreateInput](),
		Description: "Legt ein leeres, nummeriertes Dokument einer Sorte (" + kinds + ") in der Kephalaion-Collection " +
			"des Projekts an: Nummer = höchste im Zählbereich plus eins, mindestens die Startnummer der Sorte, " +
			"dreistellig; bei name_taken die nächste. Antwort: ref (keph:-Verweis mit echtem Usernamen, bei Sorten " +
			"ohne Userbereich ohne User), kind, number, name, user. Den Inhalt schreibst du danach direkt über " +
			"Kephalaion (write mit collection = kephalaion.address). kephalaion_unavailable heißt: beim Hub ist nichts " +
			"angekommen (Anbindung nicht bereit, Node nicht erreichbar oder älter als v0.3.1 — dann `kephalaion " +
			"upgrade`), kein Rückfall auf die Platte. Jeder Aufruf trägt einen eigenen request_id und wird nach offenem " +
			"Ausgang einmal mit demselben Schlüssel wiederholt; bleibt er offen: outcome_unknown — dann nicht noch " +
			"einmal aufrufen, sondern mit k_playbook_doc_list nachsehen. Hülle über `k-playbook doc create`.",
	}, docCreateTool)
	mcp.AddTool(server, &mcp.Tool{
		Name:        docToolList,
		InputSchema: docKindSchema[docListInput](),
		Description: "Listet die nummerierten Dokumente einer Sorte (" + kinds + ") aus der Replica: standardmäßig " +
			"nur die eigenen, mit user * alle, mit done auch die Erledigten. Bei Sorten ohne Userbereich greift user " +
			"nicht; der User kommt dann aus den Autor-Metadaten. Jeder Eintrag trägt ref, title (Frontmatter title, " +
			"sonst Dateiname), user, created, updated, done (mit compact nur ref, title, done) — und problem, wenn Kephalaion das Frontmatter nicht lesen " +
			"konnte (title ist dann der Dateiname) oder der Titel vermutlich an ‚ #‘ abgeschnitten ist; gemeldet, nicht " +
			"repariert, Abhilfe: Titel in doppelte Anführungszeichen setzen. Was ein anderer Rechner gerade angelegt hat, kann fehlen, " +
			"bis die Replica abgeglichen ist; Eigenes steht sofort da. Gefiltert wird mit number (Nummer, auch mehrere " +
			"Treffer) und name (Teilstring im Dateinamen). Die Antwort ist eine Seite: limit hat den Standard 50 " +
			"(höchstens 200 mit compact, 50 ohne) und eine Zeichenobergrenze von etwa 15000; auch done: true ohne " +
			"weitere Angabe liefert nur eine Seite. total nennt alle Treffer; ist die Antwort abgeschnitten, sind " +
			"truncated und next gesetzt, und next.after geht als after in den nächsten Aufruf. Hülle über " +
			"`k-playbook doc list`.",
	}, docListTool)
	mcp.AddTool(server, &mcp.Tool{
		Name:        docToolDone,
		InputSchema: docKindSchema[docMoveInput](),
		Description: "Verschiebt ein eigenes Dokument aus seiner Ablage nach done/ (Kephalaion rename über den Hub, " +
			"die id bleibt). ref ist ein keph:-Verweis, ~ steht für den eigenen User. Abgelehnt: fremder User " +
			"(foreign_user), Sorte ohne done/ (done_unsupported), Dokument schon in done/ oder in keiner Ablage " +
			"(wrong_dir); belegtes Ziel: name_taken, nichts überschrieben. kephalaion_unavailable und outcome_unknown " +
			"wie bei k_playbook_doc_create: bei outcome_unknown nicht wiederholen, sondern mit k_playbook_doc_list " +
			"(done: true) nachsehen. Antwort: ref (neu, mit echtem Namen), from, kind und revision — die Revision nach dem " +
			"Verschieben (rename erzeugt eine neue), mit der du danach per since_revision weiterschreibst. Hülle über " +
			"`k-playbook doc done`.",
	}, docDoneTool)
	mcp.AddTool(server, &mcp.Tool{
		Name:        docToolReopen,
		InputSchema: docKindSchema[docMoveInput](),
		Description: "Holt ein eigenes Dokument aus done/ zurück in seine Ablage — der umgekehrte Weg von " +
			"k_playbook_doc_done, mit denselben Ablehnungen (wrong_dir, wenn es nicht in done/ liegt) und derselben " +
			"Antwort samt revision. Hülle über " +
			"`k-playbook doc reopen`.",
	}, docReopenTool)
}

func docCreateTool(ctx context.Context, _ *mcp.CallToolRequest, input docCreateInput) (*mcp.CallToolResult, any, error) {
	fail := func(dir string, code string, err error) *mcp.CallToolResult {
		return jsonToolResult(docCreateEnvelope{OK: false, Tool: docToolCreate, ProjectDir: dir,
			Error: &errorEnvelope{Code: code, Message: err.Error()}}, true)
	}
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return fail(projectDir, projectDirErrorCode(err), err), nil, nil
	}
	docs, err := openUserDocs(projectDir)
	if err != nil {
		return fail(projectDir, docErrorCode(err), err), nil, nil
	}
	created, err := docs.Create(ctx, input.Kind, input.Name)
	if err != nil {
		return fail(projectDir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(docCreateEnvelope{OK: true, Tool: docToolCreate, ProjectDir: projectDir, DocCreated: &created}, false), nil, nil
}

// docListLimit setzt den Standard-limit an der Außenkante: List selbst hat
// keinen, damit interne Aufrufer nicht still abgeschnitten werden.
func docListLimit(limit int) int {
	if limit == 0 {
		return project.DocListDefaultLimit
	}
	return limit
}

func docListTool(ctx context.Context, _ *mcp.CallToolRequest, input docListInput) (*mcp.CallToolResult, any, error) {
	fail := func(dir string, code string, err error) *mcp.CallToolResult {
		return jsonToolResult(docListEnvelope{OK: false, Tool: docToolList, ProjectDir: dir,
			Error: &errorEnvelope{Code: code, Message: err.Error()}}, true)
	}
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return fail(projectDir, projectDirErrorCode(err), err), nil, nil
	}
	docs, err := openUserDocs(projectDir)
	if err != nil {
		return fail(projectDir, docErrorCode(err), err), nil, nil
	}
	list, err := docs.List(ctx, project.DocListOptions{Kind: input.Kind, User: input.User, Done: input.Done,
		Number: input.Number, Name: input.Name, Limit: docListLimit(input.Limit), After: input.After, Compact: input.Compact})
	if err != nil {
		return fail(projectDir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(docListEnvelope{OK: true, Tool: docToolList, ProjectDir: projectDir, DocList: &list}, false), nil, nil
}

func docDoneTool(ctx context.Context, _ *mcp.CallToolRequest, input docMoveInput) (*mcp.CallToolResult, any, error) {
	return docMove(ctx, docToolDone, input, (*project.UserDocs).Done), nil, nil
}

func docReopenTool(ctx context.Context, _ *mcp.CallToolRequest, input docMoveInput) (*mcp.CallToolResult, any, error) {
	return docMove(ctx, docToolReopen, input, (*project.UserDocs).Reopen), nil, nil
}

func docMove(ctx context.Context, tool string, input docMoveInput,
	move func(*project.UserDocs, context.Context, string) (project.DocMoved, error)) *mcp.CallToolResult {
	fail := func(dir string, code string, err error) *mcp.CallToolResult {
		return jsonToolResult(docMoveEnvelope{OK: false, Tool: tool, ProjectDir: dir,
			Error: &errorEnvelope{Code: code, Message: err.Error()}}, true)
	}
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return fail(projectDir, projectDirErrorCode(err), err)
	}
	docs, err := openUserDocs(projectDir)
	if err != nil {
		return fail(projectDir, docErrorCode(err), err)
	}
	moved, err := move(docs, ctx, input.Ref)
	if err != nil {
		return fail(projectDir, docErrorCode(err), err)
	}
	return jsonToolResult(docMoveEnvelope{OK: true, Tool: tool, ProjectDir: projectDir, DocMoved: &moved}, false)
}
