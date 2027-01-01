package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskSplitJSONCheck(t *testing.T) {
	todoProject(t)
	store := useCLIDocs(t)
	out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	before := os.Stdout
	os.Stdout = out
	err = runTaskSplit([]string{"--dir", "."}, strings.NewReader(`{"mode":"check","dryRun":true}`))
	os.Stdout = before
	out.Close()
	data, _ := os.ReadFile(out.Name())
	var answer struct {
		DryRun bool `json:"dryRun"`
	}
	if err != nil || json.Unmarshal(data, &answer) != nil || !answer.DryRun {
		t.Fatalf("check: %s %v", data, err)
	}
	if len(store.content) != 0 {
		t.Fatal("check hat geschrieben")
	}
}

func TestTaskSplitRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{"", `{"mode":"check"} {}`, `{"mode":"check","unknown":true}`} {
		if err := runTaskSplit(nil, strings.NewReader(input)); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	if err := runTaskSplit([]string{"--dir"}, strings.NewReader(`{}`)); err == nil {
		t.Fatal("accepted missing --dir value")
	}
}
