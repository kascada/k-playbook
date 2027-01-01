package mcpserver

import (
	"context"
	"testing"
)

func TestTaskSplitCheckHuelle(t *testing.T) {
	root := newDocProject(t)
	store := useMemDocs(t)
	result, _, err := taskSplitTool(context.Background(), nil, taskSplitInput{ProjectDir: root, Mode: "check", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		OK     bool   `json:"ok"`
		Tool   string `json:"tool"`
		DryRun bool   `json:"dryRun"`
	}
	decodeEnvelope(t, result, &answer)
	if result.IsError || !answer.OK || !answer.DryRun || answer.Tool != taskToolSplit {
		t.Fatalf("check: %+v", answer)
	}
	if len(store.docs) != 0 {
		t.Fatal("check hat geschrieben")
	}
}
