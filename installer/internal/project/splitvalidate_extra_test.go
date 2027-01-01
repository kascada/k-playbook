package project

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSplitValidateMutationAndLockGuard(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["touch a/generated"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	_, p, _, _, _ := u.splitLoad(context.Background(), ref)
	if _, err := SplitValidateVia(context.Background(), root, SplitValidateOptions{Ref: ref, Token: "invalid", SinceRevision: p.revision}, func(string) (*UserDocs, error) { return u, nil }); err == nil {
		t.Fatal("invalid lock authorized commands")
	}
	if _, err := os.Stat(filepath.Join(root, "a/generated")); !os.IsNotExist(err) {
		t.Fatal("invalid token ran command")
	}
	splitValidateTest(t, u, ref, root, h, context.Background())
	_, _, _, r, _ := u.splitLoad(context.Background(), ref)
	if splitLastEvent(r, "wave-validated").Green {
		t.Fatal("tree mutation accepted")
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
		t.Fatal("mutating validation admitted successor")
	}
}

func TestSplitValidateAssignmentsAndAmbiguousClaims(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "path-assigned", Subtask: "002-subtask-a.md", Paths: []string{"b"}})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	if err := os.Mkdir(filepath.Join(root, "b"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b/new"), []byte("assigned"), 0600); err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md", ChangedPaths: []string{"b/new"}})
	splitValidateTest(t, u, ref, root, h, context.Background())
	_, _, _, r, _ := u.splitLoad(context.Background(), ref)
	if !splitLastEvent(r, "paths-checked").Green {
		t.Fatal("assignment not honored")
	}
	r.events = append(r.events, SplitEventData{Type: "done", Subtask: "003-subtask-b.md", ChangedPaths: []string{"b/new"}})
	tree, err := splitWorktree(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	problems, err := splitPathProblems(context.Background(), root, tree, r)
	if err != nil || len(problems) == 0 {
		t.Fatal("ambiguous authorship accepted", problems, err)
	}
}

func TestSplitValidateStaleGreenCannotAdmitNextWave(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	splitValidateTest(t, u, ref, root, h, context.Background())
	if err := os.WriteFile(filepath.Join(root, "a/dirty"), []byte("later"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
		t.Fatal("stale tree admitted start")
	}
}
