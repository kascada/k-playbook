package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

const (
	splitToolStatus = "k_playbook_split_status"
	splitToolEvent  = "k_playbook_split_event"
)

type splitStatusInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Projektverzeichnis mit K-PLAYBOOK.yaml."`
	Ref        string `json:"ref"`
	Token      string `json:"token,omitempty"`
}

type splitEventInput struct {
	ProjectDir    string                 `json:"projectDir,omitempty" jsonschema:"Pflicht. Projektverzeichnis mit K-PLAYBOOK.yaml."`
	Ref           string                 `json:"ref"`
	Token         string                 `json:"token"`
	SinceRevision int64                  `json:"since_revision"`
	Event         project.SplitEventData `json:"event"`
}

type splitEnvelope struct {
	OK         bool   `json:"ok"`
	Tool       string `json:"tool"`
	ProjectDir string `json:"projectDir"`
	*project.SplitStatusResult
	Error *errorEnvelope `json:"error,omitempty"`
}

type splitValidateInput struct {
	ProjectDir    string `json:"projectDir,omitempty" jsonschema:"Pflicht. Projektverzeichnis mit K-PLAYBOOK.yaml."`
	Ref           string `json:"ref"`
	Token         string `json:"token"`
	SinceRevision int64  `json:"since_revision"`
}

func addSplitTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "k_playbook_split_validate", Description: "Prüft die Wellenpfade und führt die bestätigte volle Validierung selbst aus. Nur bei ruhendem Arbeitsbaum; schreibt Programmbelege und ein lokales Protokoll."}, splitValidateTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: splitToolStatus,
		Description: "Liest den Stand eines Task-Verbunds: Zustände, nächste Welle, Budget und Abschlussbedingungen. " +
			"Zu Beginn, nach Rückgaben und zur Wiederaufnahme aufrufen. Hülle über k-playbook split status.",
	}, splitStatusTool)
	mcp.AddTool(server, &mcp.Tool{
		Name: splitToolEvent,
		Description: "Meldet ein Ereignis im Task-Verbund mit Sperrtoken und since_revision. " +
			"Die gemeinsame Programmlogik prüft Übergang und Budget und schreibt die Ereigniszeile. " +
			"Bei outcome_unknown erst den Stand nachlesen, nicht blind wiederholen. Hülle über k-playbook split event.",
	}, splitEventTool)
}

func splitValidateTool(ctx context.Context, _ *mcp.CallToolRequest, input splitValidateInput) (*mcp.CallToolResult, any, error) {
	return splitToolResult(input.ProjectDir, "k_playbook_split_validate", func(dir string) (project.SplitStatusResult, error) {
		return project.SplitValidateVia(ctx, dir, project.SplitValidateOptions{Ref: input.Ref, Token: input.Token, SinceRevision: input.SinceRevision}, openUserDocs)
	})
}

func splitStatusTool(ctx context.Context, _ *mcp.CallToolRequest, input splitStatusInput) (*mcp.CallToolResult, any, error) {
	return splitToolResult(input.ProjectDir, splitToolStatus, func(dir string) (project.SplitStatusResult, error) {
		return project.SplitStatusVia(ctx, dir, project.SplitStatusOptions{Ref: input.Ref, Token: input.Token}, openUserDocs)
	})
}

func splitEventTool(ctx context.Context, _ *mcp.CallToolRequest, input splitEventInput) (*mcp.CallToolResult, any, error) {
	return splitToolResult(input.ProjectDir, splitToolEvent, func(dir string) (project.SplitStatusResult, error) {
		return project.SplitEventVia(ctx, dir, project.SplitEventOptions{
			Ref: input.Ref, Token: input.Token, SinceRevision: input.SinceRevision, Event: input.Event,
		}, openUserDocs)
	})
}

func splitToolResult(projectDir, tool string, call func(string) (project.SplitStatusResult, error)) (*mcp.CallToolResult, any, error) {
	fail := func(dir, code string, err error) (*mcp.CallToolResult, any, error) {
		return jsonToolResult(splitEnvelope{OK: false, Tool: tool, ProjectDir: dir,
			Error: &errorEnvelope{Code: code, Message: err.Error()}}, true), nil, nil
	}
	dir, err := resolveProjectDir(projectDir)
	if err != nil {
		return fail(dir, projectDirErrorCode(err), err)
	}
	result, err := call(dir)
	if err != nil {
		return fail(dir, docErrorCode(err), err)
	}
	return jsonToolResult(splitEnvelope{OK: true, Tool: tool, ProjectDir: dir, SplitStatusResult: &result}, false), nil, nil
}
