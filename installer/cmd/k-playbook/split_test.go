package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSplitRejectsInvalidInput(t *testing.T) {
	for _, action := range []string{"status", "event", "validate"} {
		for _, input := range []string{"", `{} {}`, `{"unknown":true}`, `[]`} {
			t.Run(action+input, func(t *testing.T) {
				if err := runSplit([]string{action}, strings.NewReader(input)); err == nil {
					t.Fatalf("accepted %q", input)
				}
			})
		}
		for _, args := range [][]string{{action, "--dir"}, {action, "--unknown"}} {
			if err := runSplit(args, strings.NewReader(`{}`)); err == nil {
				t.Fatalf("accepted %v", args)
			}
		}
	}
	if err := runSplit([]string{"unknown"}, strings.NewReader(`{}`)); err == nil {
		t.Fatal("accepted unknown action")
	}
}

func TestSplitUsage(t *testing.T) {
	var out bytes.Buffer
	printSplitUsage(&out)
	for _, want := range []string{"split status [--dir ROOT]", "split event [--dir ROOT]", "since_revision", "stdin"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
}

func TestSplitCallsSharedAPIWithoutWriting(t *testing.T) {
	todoProject(t)
	store := useCLIDocs(t)
	for _, action := range []string{"status", "event", "validate"} {
		err := runSplit([]string{action, "--dir", "."}, strings.NewReader(`{"ref":"invalid"}`))
		if err == nil {
			t.Fatalf("%s accepted invalid ref", action)
		}
	}
	if len(store.content) != 0 {
		t.Fatal("invalid request wrote documents")
	}
}
