package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/worklock"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const refineLeaseToolName = "k_playbook_refine_lease"

type refineLeaseInput struct {
	ProjectDir string   `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird."`
	Action     string   `json:"action,omitempty" jsonschema:"Pflicht. acquire, wait, check, release oder status."`
	Targets    []string `json:"targets,omitempty" jsonschema:"acquire und wait: mindestens ein eigener Task-Verweis. subtasks werden auf ihren parent kanonisiert. status: optionaler Zielfilter."`
	Token      string   `json:"token,omitempty" jsonschema:"Eigene Marke; Pflicht für check und release, optional für reentrant acquire und wait."`
	Seconds    int      `json:"seconds,omitempty" jsonschema:"Nur wait: Frist in Sekunden, Standard 90, höchstens 100."`
	Session    string   `json:"session,omitempty" jsonschema:"Sitzungskennung aus dem Briefing zur Anzeige."`
	Purpose    string   `json:"purpose,omitempty" jsonschema:"Wozu, im Klartext zur Anzeige."`
}

func addRefineLeaseTool(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: refineLeaseToolName, Description: "Lease je Task oder Verbund vor Refine nehmen. acquire nimmt alle targets atomar; wait wartet höchstens seconds (Standard 90, höchstens 100). Bei Konkurrenz: busy mit reason refine_running oder run_running, target und holder. Nach Warten Zielzustand neu lesen. token merken; check prüft den Halter, release gibt mit token frei. status zeigt belegte Ziele ohne Marke. Verwaiste Halter werden sicher übernommen; Halter-Ermittlung wie k_playbook_lock. CLI: k-playbook refine-lease."}, refineLeaseTool)
}

func refineLeaseTool(ctx context.Context, req *mcp.CallToolRequest, input refineLeaseInput) (*mcp.CallToolResult, any, error) {
	action := strings.TrimSpace(input.Action)
	fail := func(dir, code string, err error) *mcp.CallToolResult {
		return jsonToolResult(lockEnvelope{OK: false, Tool: refineLeaseToolName, ProjectDir: dir, Action: action, Error: &errorEnvelope{Code: code, Message: err.Error()}}, true)
	}
	dir, err := resolveProjectDir(input.ProjectDir)
	if err != nil {
		return fail(dir, projectDirErrorCode(err), err), nil, nil
	}
	if (action == "acquire" || action == "wait" || action == "status") && len(input.Targets) > 0 {
		input.Targets, err = lockResolveTargets(ctx, dir, input.Targets)
		if err != nil {
			return fail(dir, docErrorCode(err), err), nil, nil
		}
	}
	holder := lockHolder(req, lockInput{Session: input.Session, Purpose: input.Purpose})
	lock := worklock.New(dir)
	var result worklock.Result
	switch action {
	case "acquire":
		result, err = lock.RefineAcquire(input.Token, holder, input.Targets)
	case "wait":
		timeout, terr := lockWaitTimeout(input.Seconds)
		if terr != nil {
			return fail(dir, "invalid_input", terr), nil, nil
		}
		result, err = lock.RefineWait(ctx, input.Token, holder, input.Targets, timeout, lockWaitInterval)
	case "check":
		result, err = lock.RefineCheck(input.Token, holder)
	case "release":
		result, err = lock.RefineRelease(input.Token)
	case "status":
		result, err = lock.RefineStatus(input.Targets)
	default:
		return fail(dir, "invalid_input", fmt.Errorf("action muss acquire, wait, check, release oder status sein, nicht %q", action)), nil, nil
	}
	if err != nil {
		code := "failed"
		switch {
		case errors.Is(err, worklock.ErrInvalidInput):
			code = "invalid_input"
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			code = "cancelled"
		}
		return fail(dir, code, err), nil, nil
	}
	return jsonToolResult(lockEnvelope{OK: true, Tool: refineLeaseToolName, ProjectDir: dir, Action: action, Result: &result}, false), nil, nil
}
