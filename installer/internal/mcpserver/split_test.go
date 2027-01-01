package mcpserver

import (
	"context"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSplitWrappersRejectMissingProjectDir(t *testing.T) {
	for _, tool := range []string{splitToolStatus, splitToolEvent, "k_playbook_split_validate"} {
		t.Run(tool, func(t *testing.T) {
			var result *mcp.CallToolResult
			var err error
			if tool == splitToolStatus {
				result, _, err = splitStatusTool(context.Background(), nil, splitStatusInput{Ref: "invalid"})
			} else if tool == "k_playbook_split_validate" {
				result, _, err = splitValidateTool(context.Background(), nil, splitValidateInput{Ref: "invalid"})
			} else {
				result, _, err = splitEventTool(context.Background(), nil, splitEventInput{Ref: "invalid"})
			}
			if err != nil {
				t.Fatal(err)
			}
			var answer splitEnvelope
			decodeEnvelope(t, result, &answer)
			if !result.IsError || answer.OK || answer.Tool != tool || answer.Error == nil || answer.Error.Code != "invalid_input" {
				t.Fatalf("missing projectDir: %+v", answer)
			}
		})
	}
}

func TestSplitResultEnvelope(t *testing.T) {
	root := newDocProject(t)
	called := false
	result, _, err := splitToolResult(root, splitToolStatus, func(dir string) (project.SplitStatusResult, error) {
		called = true
		if dir != root {
			t.Fatalf("dir = %q, want %q", dir, root)
		}
		return project.SplitStatusResult{Parent: "parent", Revision: 7}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var answer splitEnvelope
	decodeEnvelope(t, result, &answer)
	if !called || result.IsError || !answer.OK || answer.Tool != splitToolStatus || answer.ProjectDir != root || answer.SplitStatusResult == nil || answer.Revision != 7 {
		t.Fatalf("success: %+v", answer)
	}
}

func TestSplitWrappersCallSharedAPIWithoutWriting(t *testing.T) {
	root := newDocProject(t)
	store := useMemDocs(t)
	status, _, statusErr := splitStatusTool(context.Background(), nil, splitStatusInput{ProjectDir: root, Ref: "invalid"})
	event, _, eventErr := splitEventTool(context.Background(), nil, splitEventInput{ProjectDir: root, Ref: "invalid"})
	if statusErr != nil || eventErr != nil || !status.IsError || !event.IsError {
		t.Fatalf("invalid refs: %v %v", statusErr, eventErr)
	}
	if len(store.docs) != 0 {
		t.Fatal("invalid request wrote documents")
	}
}
