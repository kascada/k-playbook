package project

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSplitHeader(t *testing.T) {
	for _, input := range []string{"subtasks: []", "subtasks:\n  - 002-subtask-code.md"} {
		h, err := ParseSplitTaskHeader("---\n" + input + "\n---\n")
		if err != nil || !h.HasSubtasks {
			t.Fatalf("parent detection: %#v, %v", h, err)
		}
	}
	h, err := ParseSplitTaskHeader("---\ntitle: Test\nsubtasks: [002-subtask-code.md]\nrigor: full\n---\nsubtask-of: ignored.md\n")
	if err != nil || len(h.Subtasks) != 1 || h.SubtaskOf != "" || h.Rigor != "full" {
		t.Fatalf("header = %#v, %v", h, err)
	}
	for _, input := range []string{"no header", "---\nrigor: full", "---\n- list\n---", "---\nafter: one\n---", "---\npaths: [a\n---", "---\nrigor: full\nrigor: light\n---"} {
		if _, err := ParseSplitTaskHeader(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

const splitTestParent = "001-parent.md"

func splitTestTasks() map[string]SplitTaskHeader {
	return map[string]SplitTaskHeader{
		"002-subtask-a.md": {SubtaskOf: splitTestParent, Paths: []string{"src/a"}},
		"003-subtask-b.md": {SubtaskOf: splitTestParent, Paths: []string{"src/b"}},
		"004-subtask-c.md": {SubtaskOf: splitTestParent, After: []string{"002-subtask-a.md", "003-subtask-b.md"}, Paths: []string{"src/"}},
	}
}

func TestSplitGraphWaves(t *testing.T) {
	want := [][]string{{"002-subtask-a.md", "003-subtask-b.md"}, {"004-subtask-c.md"}}
	for range 20 {
		got, err := ValidateSplitGraph(splitTestParent, splitTestTasks())
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("waves = %v, %v", got, err)
		}
	}
}

func TestSplitGraphInvalid(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]SplitTaskHeader)
	}{
		{"parent mismatch", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.SubtaskOf = "../001-parent.md"
			m["002-subtask-a.md"] = h
		}},
		{"foreign predecessor", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.After = []string{"009-subtask-other.md"}
			m["002-subtask-a.md"] = h
		}},
		{"self", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.After = []string{"002-subtask-a.md"}
			m["002-subtask-a.md"] = h
		}},
		{"cycle", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.After = []string{"004-subtask-c.md"}
			m["002-subtask-a.md"] = h
		}},
		{"nested", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.Subtasks = []string{"005-subtask-nested.md"}
			m["002-subtask-a.md"] = h
		}},
		{"overlap", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.Paths = []string{"src"}
			m["002-subtask-a.md"] = h
		}},
		{"filename", func(m map[string]SplitTaskHeader) { m["../005-subtask-x.md"] = m["002-subtask-a.md"] }},
		{"missing paths", func(m map[string]SplitTaskHeader) {
			h := m["002-subtask-a.md"]
			h.Paths = nil
			m["002-subtask-a.md"] = h
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := splitTestTasks()
			tc.edit(m)
			if _, err := ValidateSplitGraph(splitTestParent, m); err == nil {
				t.Fatal("accepted invalid graph")
			}
		})
	}
	for _, p := range []string{"", ".", "../a", "a/../b", "/tmp/a", "a//b", "C:/a", "a\\b", "a/*", "project:/a", "~/.ssh", "a\nb"} {
		t.Run(p, func(t *testing.T) {
			m := splitTestTasks()
			h := m["002-subtask-a.md"]
			h.Paths = []string{p}
			m["002-subtask-a.md"] = h
			if _, err := ValidateSplitGraph(splitTestParent, m); err == nil {
				t.Fatalf("accepted path %q", p)
			}
		})
	}
	for _, parent := range []string{"../001-parent.md", "001-subtask-a.md", "parent.md"} {
		if _, err := ValidateSplitGraph(parent, splitTestTasks()); err == nil {
			t.Errorf("accepted parent %q", parent)
		}
	}
	if waves, err := ValidateSplitGraph(splitTestParent, nil); err != nil || len(waves) != 0 {
		t.Fatalf("empty parent: %v, %v", waves, err)
	}
}

func TestSplitGraphTransitiveOrdering(t *testing.T) {
	m := splitTestTasks()
	h := m["003-subtask-b.md"]
	h.After = []string{"002-subtask-a.md"}
	m["003-subtask-b.md"] = h
	h = m["004-subtask-c.md"]
	h.After = []string{"003-subtask-b.md"}
	m["004-subtask-c.md"] = h
	if waves, err := ValidateSplitGraph(splitTestParent, m); err != nil || len(waves) != 3 {
		t.Fatalf("%v, %v", waves, err)
	}
	// Different waves alone do not order two independent tasks.
	h = m["004-subtask-c.md"]
	h.After = []string{"003-subtask-b.md"}
	h.Paths = []string{"src/a"}
	m["004-subtask-c.md"] = h
	h = m["003-subtask-b.md"]
	h.After = nil
	m["003-subtask-b.md"] = h
	if _, err := ValidateSplitGraph(splitTestParent, m); err == nil {
		t.Fatal("accepted unrelated overlapping tasks in different waves")
	}
}

const splitTestFrame = "## Ausführungskontext\n\nFull validation commands: [\"go test ./...\"]\nSubtask commands:\n  - 'go test ./internal/project -run TestSplit'\nBudget: 'one retry; replacement limit min(original count, 5)'\nDirty worktree policy: 'ask before accepting existing changes'\n\n"

func TestSplitFrameValid(t *testing.T) {
	if _, _, err := SplitFrame("## Ausführungskontext\nFull validation commands: [\"go test ./...\"]\nSubtask commands: [\"go test ./internal/project\"]\nDirty worktree policy: confirmed\nBudget: 2\n"); err != nil {
		t.Fatal(err)
	}
	input := "# Task\n\n```markdown\n## Ausführungskontext\nignored\n```\n\n" + splitTestFrame + "## Ziel\nText\n"
	section, checksum, err := SplitFrame(input)
	if err != nil || section != strings.TrimRight(splitTestFrame, "\n")+"\n" || checksum != fmt.Sprintf("%x", sha256.Sum256([]byte(section))) {
		t.Fatalf("%q, %q, %v", section, checksum, err)
	}
	_, changed, err := SplitFrame(strings.ReplaceAll(splitTestFrame, "one retry", "two retries"))
	if err != nil || changed == checksum {
		t.Fatalf("changed checksum = %s, %v", changed, err)
	}
	if _, _, err := SplitFrame(strings.Replace(splitTestFrame, "Subtask commands:\n  - 'go test ./internal/project -run TestSplit'", "Subtask commands: []", 1)); err != nil {
		t.Fatal(err)
	}
}

func TestSplitFrameInvalid(t *testing.T) {
	for _, input := range []string{
		"# no frame", splitTestFrame + splitTestFrame,
		strings.Replace(splitTestFrame, `["go test ./..."]`, `[]`, 1),
		strings.Replace(splitTestFrame, `["go test ./..."]`, `go test ./...`, 1),
		strings.Replace(splitTestFrame, `["go test ./..."]`, `[42]`, 1),
		strings.Replace(splitTestFrame, "Budget:", "Other:", 1),
		strings.Replace(splitTestFrame, "Dirty worktree policy:", "Other:", 1),
		splitTestFrame + "Budget: duplicate\n",
	} {
		if _, _, err := SplitFrame(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestSplitFrameCommands(t *testing.T) {
	for _, command := range []string{"gh pr list", "gh", "git fetch", "go test ./... && git push", "true; gh api /user", "true | git -C repo remote update", "true\ngit pull", "/usr/bin/gh issue list", "'gh' pr list", "env gh pr list", "bash -c 'gh pr list'", "echo $(gh pr list)", "echo `gh pr list`", "git fet\\ch", "git -c foo=bar fetch"} {
		if err := splitCheckCommand(command); err == nil {
			t.Errorf("accepted blocked command %q", command)
		}
	}
	for _, command := range []string{"go test ./...", "go test ./... && go vet ./...", "git status --short", "git -C repo diff", "k-playbook github run service -- git fetch", `echo "gh pr list"`} {
		if err := splitCheckCommand(command); err != nil {
			t.Errorf("rejected %q: %v", command, err)
		}
	}
	for _, key := range []string{"Full validation commands", "Subtask commands"} {
		input := splitTestFrame
		if key == "Full validation commands" {
			input = strings.Replace(input, `go test ./...`, `true && gh pr list`, 1)
		} else {
			input = strings.Replace(input, "go test ./internal/project -run TestSplit", "git push", 1)
		}
		if _, _, err := SplitFrame(input); err == nil {
			t.Errorf("%s not checked", key)
		}
	}
}
