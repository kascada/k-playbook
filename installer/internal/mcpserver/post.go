package mcpserver

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// Die Post-Werkzeuge (Task 222) sind dünne Hüllen über denselben Funktionen
// in project/, die auch `k-playbook post` benutzt. Über MCP sendet immer
// eine KI: von ist fest ki, client kommt aus der clientInfo der
// Initialisierung, wenn der Aufruf keinen nennt.
const (
	postToolSend   = "k_playbook_post_send"
	postToolList   = "k_playbook_post_list"
	postToolRead   = "k_playbook_post_read"
	postToolDone   = "k_playbook_post_done"
	postToolDelete = "k_playbook_post_delete"
)

type postListInput struct {
	ProjectDir  string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	IncludeDone bool   `json:"includeDone,omitempty" jsonschema:"Nimmt die abgelegten Nachrichten unter inbox/done/ mit auf. Ohne Angabe nur die neuen."`
	Ausgang     bool   `json:"ausgang,omitempty" jsonschema:"Listet statt des eigenen Eingangs die Sendungen, die im Ausgang queue/post/ der eigenen Collection auf den Zusteller warten (von allen Usern)."`
}

type postTargetInput struct {
	ProjectDir    string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Ref           string `json:"ref,omitempty" jsonschema:"Der keph:-Verweis einer Nachricht im eigenen Eingang (keph:/user/~/inbox/…, auch done/) oder einer Sendung im Ausgang (keph:/queue/post/<id>.md). Entweder ref oder number."`
	Number        int    `json:"number,omitempty" jsonschema:"Die Nummer einer Nachricht im eigenen Eingang. Entweder ref oder number."`
	SinceRevision int64  `json:"since_revision,omitempty" jsonschema:"Nur bei done und delete: die Revision, die du zuletzt gesehen hast (revision aus list oder read). Weicht die Nachricht davon ab, ist das foreign_change und nichts wird geschrieben."`
}

type postSendInput struct {
	ProjectDir    string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
	Sorte         string `json:"sorte" jsonschema:"Pflicht. nachricht (an eine Person) oder feedback (eine Meldung an das Projekt der Ziel-Collection)."`
	An            string `json:"an,omitempty" jsonschema:"Bei nachricht Pflicht: der Kephalaion-User des Empfängers. Bei feedback leer."`
	Ziel          string `json:"ziel,omitempty" jsonschema:"Die Ziel-Collection als <hub>:<collection>, etwa vm:omni. Leer heißt die eigene Collection (kephalaion.address)."`
	Title         string `json:"title" jsonschema:"Pflicht. Der Betreff in einer Zeile."`
	Body          string `json:"body" jsonschema:"Pflicht. Der Text in Markdown, ohne Frontmatter und ohne Überschrift."`
	Art           string `json:"art,omitempty" jsonschema:"Nur bei feedback, dort Pflicht: fehler oder wunsch."`
	Dringlichkeit string `json:"dringlichkeit,omitempty" jsonschema:"Nur bei feedback, dort Pflicht: hoch, mittel oder niedrig."`
	Sitzung       string `json:"sitzung" jsonschema:"Pflicht. Die Sitzungs-ID aus der Zeile Sitzung: des Briefings."`
	Modell        string `json:"modell" jsonschema:"Pflicht. Die Modell-ID der Sitzung, etwa claude-opus-5-5."`
	Client        string `json:"client,omitempty" jsonschema:"Der Client, etwa claude-code oder opencode. Ohne Angabe der Name aus der clientInfo der Initialisierung."`
}

// postEnvelope ist die Antwortform der Post-Werkzeuge.
type postEnvelope struct {
	OK         bool          `json:"ok"`
	Tool       string        `json:"tool"`
	ProjectDir string        `json:"projectDir"`
	Ref        string        `json:"ref,omitempty"`
	ID         string        `json:"id,omitempty"`
	Zugestellt *bool         `json:"zugestellt,omitempty"`
	Number     int           `json:"number,omitempty"`
	Name       string        `json:"name,omitempty"`
	Revision   int64         `json:"revision,omitempty"`
	Post       *project.Post `json:"post,omitempty"`
	From       string        `json:"from,omitempty"`
	Changed    *bool         `json:"changed,omitempty"`
	Deleted    bool          `json:"deleted,omitempty"`
	// SinceRevision und UpdatedAt stehen bei foreign_change.
	SinceRevision int64          `json:"sinceRevision,omitempty"`
	UpdatedAt     string         `json:"updatedAt,omitempty"`
	Error         *errorEnvelope `json:"error,omitempty"`
}

// postListEnvelope ist die Antwort von list: items auch leer als [], dazu
// unread.
type postListEnvelope struct {
	postEnvelope
	project.PostListing
}

// postHelp ist der gemeinsame Teil der Beschreibungen: Ablage, Rechte und
// Codes.
const postHelp = " Ausgang (queue/post/) und Eingang (user/<name>/inbox/, abgelegt inbox/done/) liegen in den " +
	"Kephalaion-Collections und werden nur über diese Werkzeuge gelesen und geschrieben. Ein Eingang ist für jeden " +
	"sichtbar, der die Collection lesen darf. forbidden: Dem Account fehlt ein Recht (eine fremde Sendung ablegen " +
	"oder löschen braucht read und supersede, eine eigene und das Senden in einen fremden Eingang read und write, " +
	"oder jeweils read und einen Verzeichnis-Scope über dem Ziel) — nichts geschrieben, die Meldung nennt die " +
	"Abhilfe. " +
	"kephalaion_unavailable heißt: Kephalaion ist nicht erreichbar, kein Rückfall auf die Platte."

// postWriteHelp ergänzt die Beschreibungen der schreibenden Werkzeuge.
const postWriteHelp = " outcome_unknown: Der Vorgang kann angekommen sein — nicht wiederholen, sondern mit " +
	"k_playbook_post_list (includeDone bzw. ausgang) nachsehen."

func addPostTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name: postToolSend,
		Description: "Sendet eine Nachricht an eine Person (sorte nachricht, an = User) oder eine Meldung an ein Projekt " +
			"(sorte feedback, mit art und dringlichkeit). Ist ziel die eigene Collection (oder leer), liegt die Sendung " +
			"sofort im Eingang des Empfängers bzw. in feedback/, mit der nächsten Nummer des Ziels (zugestellt true); " +
			"eine Nachricht an einen anderen User prüft vorher die Rechte. Sonst wartet sie als queue/post/<id>.md im " +
			"eigenen Ausgang, bis der Zusteller am Hub sie abholt (zugestellt false). Den Umschlag (id als ULID, " +
			"absender, gesendet) und die Herkunft (von ki, client, user, account, version) setzt das Werkzeug. " +
			"Antwort: ref, id, zugestellt, number, name, revision, post." + postHelp + postWriteHelp +
			" Hülle über `k-playbook post send`.",
	}, postSendTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: postToolList,
		Description: "Listet den eigenen Eingang user/<user>/inbox/: neue Nachrichten zuerst, je nach Nummer, mit Umschlag " +
			"(sorte, id, an, ziel, absender, gesendet, zugestellt, unzustellbar), Herkunft, title und revision, ohne Text " +
			"(items); unread ist die Zahl der neuen. includeDone nimmt die abgelegten unter inbox/done/ mit. Mit ausgang " +
			"statt dessen die Sendungen, die im Ausgang queue/post/ der eigenen Collection auf den Zusteller warten. " +
			"Eine Rücksendung trägt unzustellbar mit dem Grund." + postHelp + " Hülle über `k-playbook post list`.",
	}, postListTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: postToolRead,
		Description: "Liest eine Nachricht samt Text (post.body): im eigenen Eingang über number oder ref, im Ausgang " +
			"über ref. Ein Verweis in den Eingang eines anderen ist foreign_user. Lesen ändert nichts; eine gelesene " +
			"Nachricht bleibt neu, bis sie mit k_playbook_post_done abgelegt wird." + postHelp +
			" Hülle über `k-playbook post read`.",
	}, postReadTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: postToolDone,
		Description: "Legt eine Nachricht des eigenen Eingangs nach inbox/done/ ab, gewählt über number oder ref; eine " +
			"schon abgelegte schreibt nichts (changed false). Prüft vorab die Rechte nach dem Urheber (fremde Nachricht: read " +
			"und supersede, eigene: read und write, oder ein Verzeichnis-Scope über dem Eingang), denn die Nachricht " +
			"gehört meist dem Absender oder admin; fehlt das Recht, kommt forbidden mit Abhilfe. since_revision: weicht die Nachricht ab, ist das foreign_change " +
			"mit revision und updatedAt — nicht still nachziehen. Antwort: post (neuer ref, revision), from, changed." +
			postHelp + postWriteHelp + " Hülle über `k-playbook post done`.",
	}, postDoneTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: postToolDelete,
		Description: "Löscht eine Nachricht des eigenen Eingangs (neu oder abgelegt) über number oder ref, oder zieht " +
			"eine wartende Sendung aus dem Ausgang zurück (ref keph:/queue/post/<id>.md). Prüft vorab die Rechte wie " +
			"k_playbook_post_done. since_revision wie dort. Antwort: post (wie zuletzt gelesen), from, deleted." +
			postHelp + postWriteHelp + " Hülle über `k-playbook post delete`.",
	}, postDeleteTool)
}

// postFailure ist die Fehlerantwort; bei foreign_change mit dem Stand der
// Nachricht.
func postFailure(tool, projectDir, code string, err error) *mcp.CallToolResult {
	envelope := postEnvelope{OK: false, Tool: tool, ProjectDir: projectDir,
		Error: &errorEnvelope{Code: code, Message: err.Error()}}
	if change, ok := project.DocForeignChangeOf(err); ok {
		envelope.Ref, envelope.Revision = change.Ref, change.Revision
		envelope.SinceRevision, envelope.UpdatedAt = change.SinceRevision, change.UpdatedAt
	}
	return jsonToolResult(envelope, true)
}

// postTarget ist ref oder number als ein Ziel; genau eines muss stehen.
func postTarget(input postTargetInput) (string, error) {
	ref := strings.TrimSpace(input.Ref)
	if (ref == "") == (input.Number == 0) {
		return "", errors.New("entweder ref oder number angeben, genau eines")
	}
	if ref != "" {
		return ref, nil
	}
	return strconv.Itoa(input.Number), nil
}

func postListTool(ctx context.Context, _ *mcp.CallToolRequest, input postListInput) (*mcp.CallToolResult, any, error) {
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return postFailure(postToolList, projectDir, projectDirErrorCode(err), err), nil, nil
	}
	listing, err := project.ListPost(ctx, projectDir, project.PostListOptions{IncludeDone: input.IncludeDone, Ausgang: input.Ausgang})
	if err != nil {
		return postFailure(postToolList, projectDir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(postListEnvelope{postEnvelope: postEnvelope{OK: true, Tool: postToolList, ProjectDir: projectDir},
		PostListing: listing}, false), nil, nil
}

func postReadTool(ctx context.Context, _ *mcp.CallToolRequest, input postTargetInput) (*mcp.CallToolResult, any, error) {
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return postFailure(postToolRead, projectDir, projectDirErrorCode(err), err), nil, nil
	}
	target, err := postTarget(input)
	if err != nil {
		return postFailure(postToolRead, projectDir, project.DocCodeInvalidInput, err), nil, nil
	}
	p, err := project.ReadPost(ctx, projectDir, target)
	if err != nil {
		return postFailure(postToolRead, projectDir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(postEnvelope{OK: true, Tool: postToolRead, ProjectDir: projectDir, Ref: p.Ref,
		Revision: p.Revision, Post: &p}, false), nil, nil
}

func postDoneTool(ctx context.Context, _ *mcp.CallToolRequest, input postTargetInput) (*mcp.CallToolResult, any, error) {
	return postChangeTool(ctx, postToolDone, input, project.DonePost)
}

func postDeleteTool(ctx context.Context, _ *mcp.CallToolRequest, input postTargetInput) (*mcp.CallToolResult, any, error) {
	return postChangeTool(ctx, postToolDelete, input, project.DeletePost)
}

// postChangeTool ist der gemeinsame Ablauf von done und delete.
func postChangeTool(ctx context.Context, tool string, input postTargetInput,
	change func(context.Context, string, string, int64) (project.PostChanged, error)) (*mcp.CallToolResult, any, error) {
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return postFailure(tool, projectDir, projectDirErrorCode(err), err), nil, nil
	}
	target, err := postTarget(input)
	if err != nil {
		return postFailure(tool, projectDir, project.DocCodeInvalidInput, err), nil, nil
	}
	changed, err := change(ctx, projectDir, target, input.SinceRevision)
	if err != nil {
		return postFailure(tool, projectDir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(postEnvelope{OK: true, Tool: tool, ProjectDir: projectDir, Ref: changed.Post.Ref,
		Revision: changed.Post.Revision, Post: &changed.Post, From: changed.From, Changed: &changed.Changed,
		Deleted: changed.Deleted}, false), nil, nil
}

func postSendTool(ctx context.Context, req *mcp.CallToolRequest, input postSendInput) (*mcp.CallToolResult, any, error) {
	projectDir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return postFailure(postToolSend, projectDir, projectDirErrorCode(err), err), nil, nil
	}
	sent, err := project.SendPost(ctx, projectDir, project.PostSendOptions{
		Sorte: input.Sorte, An: input.An, Ziel: input.Ziel, Title: input.Title, Body: input.Body, Art: input.Art,
		Dringlichkeit: input.Dringlichkeit, Von: project.FeedbackVonKI, Client: feedbackClient(req, input.Client),
		Modell: input.Modell, Sitzung: input.Sitzung,
	})
	if err != nil {
		return postFailure(postToolSend, projectDir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(postEnvelope{OK: true, Tool: postToolSend, ProjectDir: projectDir, Ref: sent.Ref, ID: sent.ID,
		Zugestellt: &sent.Zugestellt, Number: sent.Number, Name: sent.Name, Revision: sent.Revision, Post: &sent.Post}, false), nil, nil
}
