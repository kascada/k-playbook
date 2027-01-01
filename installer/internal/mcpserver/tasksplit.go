package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

const taskToolSplit = "k_playbook_task_split"

type taskSplitInput struct {
	ProjectDir       string               `json:"projectDir,omitempty" jsonschema:"Pflicht. Projektverzeichnis mit K-PLAYBOOK.yaml."`
	Mode             string               `json:"mode" jsonschema:"new, convert, detach oder check. check gleicht den Verbund vor Run und Refine ab."`
	Ref              string               `json:"ref,omitempty"`
	Title            string               `json:"title,omitempty"`
	Name             string               `json:"name,omitempty"`
	Body             string               `json:"body,omitempty"`
	Subtasks         []project.SplitDraft `json:"subtasks,omitempty"`
	DryRun           bool                 `json:"dryRun,omitempty" jsonschema:"Prüfen ohne zu schreiben; für den Abgleich vor Run und Refine true setzen."`
	SinceRevision    int64                `json:"since_revision,omitempty"`
	AllowFull        bool                 `json:"allowFull,omitempty"`
	Intent           string               `json:"intent,omitempty"`
	DetachDependents bool                 `json:"detachDependents,omitempty"`
}

type taskSplitEnvelope struct {
	OK         bool   `json:"ok"`
	Tool       string `json:"tool"`
	ProjectDir string `json:"projectDir"`
	*project.TaskSplitResult
	Error *errorEnvelope `json:"error,omitempty"`
}

func addTaskSplitTool(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name: taskToolSplit,
		Description: "Prüft, erstellt oder ändert einen Task-Verbund. mode: new (neu), convert (bestehenden Task aufteilen), " +
			"detach (subtask lösen), check (Verbundkonsistenz abgleichen). dryRun prüft ohne Schreibzugriff. " +
			"Vor Run und Refine mit mode check, ref des Ziels und dryRun true aufrufen; bei Widersprüchen nichts starten. " +
			"Anwenden hält die Arbeitsbaumsperre. Bei outcome_unknown erst nachlesen, nicht blind wiederholen. " +
			"Hülle über k-playbook task split; alle Prüfungen führt die gemeinsame Programmlogik aus.",
	}, taskSplitTool)
}

func taskSplitTool(ctx context.Context, _ *mcp.CallToolRequest, input taskSplitInput) (*mcp.CallToolResult, any, error) {
	fail := func(dir, code string, err error) *mcp.CallToolResult {
		return jsonToolResult(taskSplitEnvelope{OK: false, Tool: taskToolSplit, ProjectDir: dir,
			Error: &errorEnvelope{Code: code, Message: err.Error()}}, true)
	}
	dir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return fail(dir, projectDirErrorCode(err), err), nil, nil
	}
	result, err := project.TaskSplitVia(ctx, dir, project.TaskSplitOptions{
		Mode: input.Mode, Ref: input.Ref, Title: input.Title, Name: input.Name, Body: input.Body,
		Subtasks: input.Subtasks, DryRun: input.DryRun, SinceRevision: input.SinceRevision,
		AllowFull: input.AllowFull, Intent: input.Intent, DetachDependents: input.DetachDependents,
	}, openUserDocs)
	if err != nil {
		return fail(dir, docErrorCode(err), err), nil, nil
	}
	return jsonToolResult(taskSplitEnvelope{OK: true, Tool: taskToolSplit, ProjectDir: dir, TaskSplitResult: &result}, false), nil, nil
}
