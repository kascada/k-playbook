package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// Die vier Todo-Werkzeuge sind dünne Hüllen über denselben Funktionen in
// project/, die auch das Subkommando `k-playbook todo` und die Oberfläche
// benutzen. Zweite Fachlogik gibt es hier nicht.
//
// Tragende Schicht ist das Subkommando: der MCP-Server wird pro Projekt
// registriert und kann fehlen, das Binary ist mit der Installation da.
const (
	todoToolList   = "k_playbook_todo_list"
	todoToolAdd    = "k_playbook_todo_add"
	todoToolUpdate = "k_playbook_todo_update"
	todoToolDelete = "k_playbook_todo_delete"
)

// todoBaseInput trägt projectDir. Im Vertrag ist das Feld Pflicht, im Schema
// optional (omitempty): sonst weist die Schemaprüfung des SDK einen Aufruf ohne
// projectDir ab, bevor die Hülle läuft, und der Aufrufer bekommt nur deren
// nackten Text statt des Umschlags. Geprüft wird in checkProjectDir.
type todoBaseInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
}

type todoListInput struct {
	todoBaseInput
	IncludeDone bool   `json:"includeDone,omitempty" jsonschema:"Nimmt die erledigten Einträge mit auf. Ohne Angabe kommen nur die offenen."`
	Search      string `json:"search,omitempty" jsonschema:"Teilstring in Titel, Zusammenfassung oder Text, unabhängig von Großschreibung."`
	IDs         []int  `json:"ids,omitempty" jsonschema:"Diese Kennungen ganz lesen; mit allen übrigen Filtern kombinierbar."`
	Full        bool   `json:"full,omitempty" jsonschema:"Voller Inhalt statt Kurzliste."`
	Limit       int    `json:"limit,omitempty" jsonschema:"Höchstens 200 Einträge (Standard 200), zusätzlich etwa 15000 Zeichen; mindestens ein Eintrag."`
	After       int    `json:"after,omitempty" jsonschema:"next.after der vorigen Seite; dieselben Filter beibehalten."`
}

type todoAddInput struct {
	todoBaseInput
	Title   string `json:"title" jsonschema:"Pflicht. Einzeiliger Titel, höchstens 100 Zeichen."`
	Summary string `json:"summary,omitempty" jsonschema:"Einzeilige Zusammenfassung, höchstens 300 Zeichen; Pflicht bei text."`
	Text    string `json:"text,omitempty" jsonschema:"Langer Inhalt; kurze Inhalte gehören nur in summary."`
	Origin  string `json:"origin,omitempty" jsonschema:"Optionale Herkunftsnotiz, etwa \"Task 026\"."`
}

type todoUpdateInput struct {
	todoBaseInput
	Title   *string `json:"title,omitempty" jsonschema:"Neuer Titel (einzeilig, maximal 100 Zeichen, nicht leer)."`
	Summary *string `json:"summary,omitempty" jsonschema:"Neue Zusammenfassung (einzeilig, maximal 300 Zeichen); leer entfernt sie, aber nicht solange text steht."`
	ID      int     `json:"id" jsonschema:"Pflicht. Kennung des Eintrags."`
	Text    *string `json:"text,omitempty" jsonschema:"Neuer Text; leer entfernt ihn. Text braucht summary. Ohne Angabe bleibt der bestehende."`
	Done    *bool   `json:"done,omitempty" jsonschema:"true hakt ab, false öffnet wieder. Ohne Angabe bleibt der Erledigt-Zustand."`
	// Origin ist ein Zeiger wie Text und Done: Nur so sind ein fehlendes Feld
	// (Herkunft bleibt) und ein leerer Wert (Herkunft wird entfernt)
	// unterscheidbar — anders als bei todoAddInput.Origin.
	Origin *string `json:"origin,omitempty" jsonschema:"Neue Herkunftsnotiz, etwa \"Task 026\". Ein leerer Wert entfernt sie. Ohne Angabe bleibt die bestehende."`
}

type todoDeleteInput struct {
	todoBaseInput
	ID int `json:"id" jsonschema:"Pflicht. Kennung des Eintrags. Löschen entfernt ihn endgültig; zum Abhaken dient k_playbook_todo_update."`
}

// todoEnvelope ist die Antwortform aller vier Werkzeuge.
type todoEnvelope struct {
	OK         bool                  `json:"ok"`
	Tool       string                `json:"tool"`
	ProjectDir string                `json:"projectDir"`
	Todos      []map[string]any      `json:"todos,omitempty"`
	Truncated  bool                  `json:"truncated,omitempty"`
	Next       *project.TodoListNext `json:"next,omitempty"`
	Todo       *project.Todo         `json:"todo,omitempty"`
	Error      *todoErrorEnvelope    `json:"error,omitempty"`
}

type todoErrorEnvelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// todoStateHelp ist der gemeinsame Teil der Beschreibungen: Ablage und
// Zustände.
const todoStateHelp = " Die Todos liegen als Dokumente in der Kephalaion-Collection des Projekts (todos/, erledigt " +
	"todos/done/). kephalaion_unavailable heißt: Kephalaion ist nicht erreichbar, es gibt dann keine Todos und " +
	"keinen Rückfall auf die Platte."

// todoWriteHelp ergänzt die Beschreibungen der schreibenden Werkzeuge.
const todoWriteHelp = " outcome_unknown: " +
	"Der Vorgang kann angekommen sein — nicht wiederholen, sondern mit k_playbook_todo_list (includeDone) nachsehen."

func addTodoTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name: todoToolList,
		Description: "Listet die Todos des Projekts, nach Kennung. Ohne includeDone nur die offenen; search filtert " +
			"über Titel, Zusammenfassung und Text. Standard: nur id, title, summary (problem bei alten Todos). ids: gezielte volle Inhalte; full: volle Liste. Alle Formen seitenweise, etwa 15000 Zeichen mit truncated und next, fortsetzen mit after." + todoStateHelp + " Hülle über `k-playbook todo list`.",
	}, todoListTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: todoToolAdd,
		Description: "Legt ein Todo an und vergibt die nächste Kennung: höchste Nummer unter todos/ samt done/ plus " +
			"eins. Nach dem Löschen des Todos mit der höchsten Nummer wird diese wieder vergeben." + todoStateHelp +
			todoWriteHelp + " Hülle über `k-playbook todo add`.",
	}, todoAddTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: todoToolUpdate,
		Description: "Ändert Titel, Zusammenfassung, Text, Erledigt-Zustand oder Herkunft (origin) eines Todos; ein leerer origin entfernt " +
			"die Herkunft. Abhaken behält den Eintrag und verschiebt ihn nach todos/done/; stale_revision: Das Todo hat sich seit dem Lesen geändert, neu listen und noch einmal." +
			todoStateHelp + todoWriteHelp + " Hülle über `k-playbook todo update`.",
	}, todoUpdateTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: todoToolDelete,
		Description: "Entfernt ein Todo endgültig — der Fall für Fehleingaben, nicht für Erledigtes." + todoStateHelp +
			todoWriteHelp + " Hülle über `k-playbook todo delete`.",
	}, todoDeleteTool)
}

func todoListTool(ctx context.Context, req *mcp.CallToolRequest, input todoListInput) (*mcp.CallToolResult, any, error) {
	return wrapTodoTool(todoToolList, input.ProjectDir, func(projectDir string) *mcp.CallToolResult {
		page, err := project.ListTodoPage(ctx, projectDir, project.TodoListOptions{IncludeDone: input.IncludeDone, Search: input.Search, IDs: input.IDs, Full: input.Full, Limit: input.Limit, After: input.After})
		if err != nil {
			return todoErrorResult(todoToolList, projectDir, todoErrorCode(err, "read_failed"), err)
		}
		return todoResult(todoEnvelope{
			OK: true, Tool: todoToolList, ProjectDir: projectDir,
			Todos: page.Todos, Truncated: page.Truncated, Next: page.Next,
		}, false)
	}), nil, nil
}

// todoErrorCode ist der Code eines Fehlers der Fachlogik
// (kephalaion_unavailable, not_found, …); ohne Code gilt
// fallback.
func todoErrorCode(err error, fallback string) string {
	if code := project.DocRefErrorCode(err); code != "" {
		return code
	}
	return fallback
}

func todoAddTool(ctx context.Context, req *mcp.CallToolRequest, input todoAddInput) (*mcp.CallToolResult, any, error) {
	return wrapTodoTool(todoToolAdd, input.ProjectDir, func(projectDir string) *mcp.CallToolResult {
		todo, err := project.AddTodo(ctx, projectDir, input.Title, input.Origin, input.Summary, input.Text)
		if err != nil {
			return todoErrorResult(todoToolAdd, projectDir, todoErrorCode(err, "failed"), err)
		}
		return todoResult(todoEnvelope{
			OK: true, Tool: todoToolAdd, ProjectDir: projectDir,
			Todo: &todo,
		}, false)
	}), nil, nil
}

func todoUpdateTool(ctx context.Context, req *mcp.CallToolRequest, input todoUpdateInput) (*mcp.CallToolResult, any, error) {
	return wrapTodoTool(todoToolUpdate, input.ProjectDir, func(projectDir string) *mcp.CallToolResult {
		if input.Text == nil && input.Done == nil && input.Origin == nil && input.Title == nil && input.Summary == nil {
			return todoErrorResult(todoToolUpdate, projectDir, "invalid_input",
				fmt.Errorf("nichts zu ändern: erwartet wird text, done oder origin"))
		}
		todo, err := project.UpdateTodo(ctx, projectDir, input.ID, input.Text, input.Done, input.Origin, input.Title, input.Summary)
		if err != nil {
			return todoErrorResult(todoToolUpdate, projectDir, todoErrorCode(err, "failed"), err)
		}
		return todoResult(todoEnvelope{
			OK: true, Tool: todoToolUpdate, ProjectDir: projectDir,
			Todo: &todo,
		}, false)
	}), nil, nil
}

func todoDeleteTool(ctx context.Context, req *mcp.CallToolRequest, input todoDeleteInput) (*mcp.CallToolResult, any, error) {
	return wrapTodoTool(todoToolDelete, input.ProjectDir, func(projectDir string) *mcp.CallToolResult {
		todo, err := project.DeleteTodo(ctx, projectDir, input.ID)
		if err != nil {
			return todoErrorResult(todoToolDelete, projectDir, todoErrorCode(err, "failed"), err)
		}
		return todoResult(todoEnvelope{
			OK: true, Tool: todoToolDelete, ProjectDir: projectDir,
			Todo: &todo,
		}, false)
	}), nil, nil
}

// wrapTodoTool löst das Projekt auf und übergibt dessen Hauptverzeichnis.
// Aufgelöst wird über resolveProjectDir, gemeinsam mit den übrigen
// Werkzeugfamilien.
func wrapTodoTool(tool string, inputDir string, fn func(projectDir string) *mcp.CallToolResult) *mcp.CallToolResult {
	projectDir, err := resolveProjectDir(inputDir)
	if err != nil {
		return todoErrorResult(tool, projectDir, projectDirErrorCode(err), err)
	}
	return fn(projectDir)
}

func todoErrorResult(tool string, projectDir string, code string, err error) *mcp.CallToolResult {
	return todoResult(todoEnvelope{
		OK:         false,
		Tool:       tool,
		ProjectDir: projectDir,
		Error:      &todoErrorEnvelope{Code: code, Message: err.Error()},
	}, true)
}

func todoResult(envelope todoEnvelope, toolError bool) *mcp.CallToolResult {
	return jsonToolResult(envelope, toolError)
}
