package mcpserver

import (
	"context"
	"errors"
	"time"

	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type checksProject struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird. Relative Pfade werden relativ zum Arbeitsverzeichnis des MCP-Servers aufgelöst."`
}
type checksListInput struct {
	checksProject
	Grade string `json:"grade,omitempty" jsonschema:"schnell, release oder aufwendig; ohne Grad alle. Die Auswahl enthält niedrigere Grade."`
}
type checksRunInput struct {
	checksProject
	Grade string `json:"grade" jsonschema:"schnell, release, aufwendig oder due (fällige Grade)."`
}
type checksShowInput struct {
	checksProject
	Selection string `json:"selection,omitempty" jsonschema:"Lauf-ID oder Grad; sonst jüngster Abschluss über alle Grade."`
}
type checksFinishInput struct {
	checksProject
	Run string `json:"run" jsonschema:"ID des Laufs."`
}
type checksReportInput struct {
	checksFinishInput
	Check  string `json:"check" jsonschema:"Projektbezogener Check-Pfad, unverändert aus checks[].path."`
	Status string `json:"status" jsonschema:"ok, warn, fehler oder unbekannt."`
	Text   string `json:"text" jsonschema:"Ergebnis und kurzer Beleg oder Grund bei unbekannt."`
}

type checksReply struct {
	OK          bool                      `json:"ok"`
	Tool        string                    `json:"tool"`
	ProjectDir  string                    `json:"projectDir"`
	Catalog     *project.CheckCatalog     `json:"catalog,omitempty"`
	Batch       *project.CheckRunBatch    `json:"batch,omitempty"`
	Run         *project.CheckRun         `json:"run,omitempty"`
	Problems    []project.CheckRunProblem `json:"problems,omitempty"`
	Message     string                    `json:"message,omitempty"`
	Trusted     *bool                     `json:"trusted,omitempty"`
	TrustReason string                    `json:"trustReason,omitempty"`
	Error       *errorEnvelope            `json:"error,omitempty"`
}

func registerChecksTool[I any](server *mcp.Server, suffix, description string, readOnly bool, inputs func(I) string, action func(context.Context, string, I, *checksReply) error) {
	name := "k_playbook_checks_" + suffix
	annotations := &mcp.ToolAnnotations{ReadOnlyHint: readOnly}
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: annotations}, func(ctx context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		dir, err := resolveProjectDir(inputs(in))
		reply := checksReply{OK: true, Tool: name, ProjectDir: dir}
		code := "checks_error"
		if err != nil {
			code = projectDirErrorCode(err)
		} else {
			err = action(ctx, dir, in, &reply)
		}
		if err != nil {
			reply.OK = false
			reply.Error = &errorEnvelope{Code: code, Message: err.Error()}
		}
		return jsonToolResult(reply, !reply.OK), nil, nil
	})
}

func addChecksTools(server *mcp.Server) {
	registerChecksTool(server, "list", "Listet projekteigene Checks in Grad- und Dateinamen-Reihenfolge samt Katalogproblemen. Führt nichts aus.", true,
		func(i checksListInput) string { return i.ProjectDir }, func(_ context.Context, dir string, i checksListInput, out *checksReply) error {
			catalog, err := project.ListChecks(dir, i.Grade)
			out.Catalog = &catalog
			return err
		})
	registerChecksTool(server, "run", "Startet freigegebene Projektchecks wie checks run. Führt Shell-Checks mit lokalen Benutzerrechten aus; keine KI-Ausführung. Nur nach lokaler Freigabe durch den Menschen; kein Werkzeugparameter erteilt sie. batch.attempts je Grad enthält run oder error, batch.nothingDue bedeutet Nichtlauf; batch.problems nennt ignorierte Laufartefakte mit ID und Grund. Ein Lauf ohne completed ist offen; KI-Checks ohne status sind ungemeldet. Bei shellDone: false ist die Shell-Phase nicht abgeschlossen und nicht fortsetzbar.", false,
		func(i checksRunInput) string { return i.ProjectDir }, func(ctx context.Context, dir string, i checksRunInput, out *checksReply) error {
			batch, err := project.RunChecks(ctx, dir, i.Grade, time.Now())
			out.Batch = &batch
			return err
		})
	registerChecksTool(server, "show", "Liest einen Lauf per ID oder den letzten Abschluss eines Grads bzw. des Projekts. run.checks enthält Vergleich (change) oder bei offenen Checks keinen status. Ohne gültigen Abschluss: noch nie gelaufen. Bei einer Suche nach Abschlüssen nennt problems ignorierte Laufartefakte mit ID und Grund. Startet nichts.", true,
		func(i checksShowInput) string { return i.ProjectDir }, func(_ context.Context, dir string, i checksShowInput, out *checksReply) error {
			r, problems, err := project.ShowChecks(dir, i.Selection)
			out.Run = r
			out.Problems = problems
			if r != nil && r.Completed == nil {
				trustErr := project.CheckTrustError(dir)
				trusted := trustErr == nil
				out.Trusted = &trusted
				if trustErr != nil {
					out.TrustReason = trustErr.Error()
				}
			}
			if r == nil && err == nil {
				out.Message = "Noch nie gelaufen."
			}
			return err
		})
	registerChecksTool(server, "report", "Deaktiviert: KI-Meldungen erfordern einen technisch an den delegierten Check gebundenen Zugriff.", false,
		func(i checksReportInput) string { return i.ProjectDir }, func(_ context.Context, _ string, _ checksReportInput, _ *checksReply) error {
			return errors.New("KI-Meldungen über MCP sind ohne checkgebundenen Zugriff deaktiviert")
		})
	registerChecksTool(server, "finish", "Schließt einen offenen Lauf ab; fehlende Ergebnisse werden unbekannt. Bei noch aktiver Shell-Phase bleibt der Lauf offen. Bereits abgeschlossene Ergebnisse werden nicht verändert.", false,
		func(i checksFinishInput) string { return i.ProjectDir }, func(_ context.Context, dir string, i checksFinishInput, out *checksReply) error {
			r, err := project.FinishChecks(dir, i.Run)
			out.Run = r
			return err
		})
}
