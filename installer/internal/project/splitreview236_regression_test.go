package project

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReview236GlobPolicyWholeListAndDryRun(t *testing.T) {
	// All payloads are harmless even if the guard regresses. None is executed.
	for _, command := range []string{"/local/p[r]intf ignored", "/local/pr?ntf ignored", "/local/pr* ignored"} {
		if err := splitCheckCommand(command); err == nil {
			t.Fatalf("glob accepted: %s", command)
		}
		store := newFakeDocStore("tester")
		u := splitTestDocs(t, store)
		o := splitTestOptions()
		o.DryRun = true
		o.Body = strings.Replace(o.Body, "go test ./...", command, 1)
		if _, err := u.taskSplitWith(context.Background(), o); err == nil {
			t.Fatal("dry run accepted glob")
		}
		if len(store.writes) != 0 {
			t.Fatal("dry run wrote")
		}
	}
	for _, command := range []string{`printf '%s' '*'`, `printf '%s' "?"`, `printf '%s' \[`} {
		if err := splitCheckCommand(command); err != nil {
			t.Fatalf("literal rejected: %s: %v", command, err)
		}
	}
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	p := store.docs["user/tester/tasks/001-verbund.md"]
	store.put("user/tester/tasks/001-verbund.md", strings.Replace(p.content, `["true"]`, `["touch marker", "/local/p[r]intf ignored"]`, 1))
	p = store.docs["user/tester/tasks/001-verbund.md"]
	// Simulate an already-confirmed frame, so rejection cannot rely on mismatch.
	section, ok := splitSection(p.content, "Ausführungskontext")
	if !ok {
		t.Fatal("frame missing")
	}
	content := strings.Replace(p.content, splitLastFrame(p.content), fmt.Sprintf("<!-- k-task-split: frame %x -->", sha256.Sum256([]byte(section))), 1)
	store.put("user/tester/tasks/001-verbund.md", content)
	p = store.docs["user/tester/tasks/001-verbund.md"]
	if _, err := u.splitValidate(context.Background(), root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h); err == nil {
		t.Fatalf("glob not prechecked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "marker")); !os.IsNotExist(err) {
		t.Fatal("earlier command ran")
	}
}

func TestReview236RedBlocksIndependentButAllowsRepair(t *testing.T) {
	for _, outcome := range []string{"done", "failed"} {
		t.Run(outcome, func(t *testing.T) {
			u, store, ref, h, root := splitValidationFixture(t, `["false"]`)
			name := "user/tester/tasks/003-subtask-b.md"
			p := store.docs[name]
			store.put(name, splitHeaderFields(p.content, map[string]any{"after": []string{}}))
			splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
			splitSendOK(t, u, ref, h, SplitEventData{Type: outcome, Subtask: "002-subtask-a.md"})
			splitValidateTest(t, u, ref, root, h, context.Background())
			if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
				t.Fatal("independent subtask started after red")
			}
			if outcome == "failed" {
				splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: "002-subtask-a.md"})
				splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
				splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
			}
			// Revalidation after a local repair remains possible; only green releases b.
			p = store.docs["user/tester/tasks/001-verbund.md"]
			store.put("user/tester/tasks/001-verbund.md", strings.Replace(p.content, `["false"]`, `["true"]`, 1))
			splitSendOK(t, u, ref, h, SplitEventData{Type: "frame-confirmed", Message: "Nutzer: ja"})
			splitValidateTest(t, u, ref, root, h, context.Background())
			splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"})
		})
	}
}

func TestReview236RedAllowsReplacementRepair(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["false"]`)
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: "002-subtask-a.md"})
		}
		splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
		splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: "002-subtask-a.md"})
		splitValidateTest(t, u, ref, root, h, context.Background())
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "new-subtask", Replaces: "002-subtask-a.md", Draft: &SplitDraft{Name: "repair", Title: "Reparatur", Body: "Teil reparieren.\n\n## Ziel\n\nRepariert.\n"}})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "004-subtask-repair.md"})
}

func TestReview236RevalidationDoesNotRefreshReviewAndIntent(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	splitValidateTest(t, u, ref, root, h, context.Background())
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"})
	if err := os.Mkdir(filepath.Join(root, "b"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b/new"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "003-subtask-b.md", ChangedPaths: []string{"b/new"}})
	splitValidateTest(t, u, ref, root, h, context.Background())
	review := SplitEventData{Type: "review", Message: "reviewed"}
	intent := SplitEventData{Type: "intent", Message: "intent checked", Intent: true}
	splitSendOK(t, u, ref, h, review)
	splitSendOK(t, u, ref, h, intent)
	got, err := u.splitStatus(context.Background(), ref, h)
	if err != nil || !got.Finished {
		t.Fatalf("initial evidence: %+v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, "b/new"), []byte("repair"), 0600); err != nil {
		t.Fatal(err)
	}
	got = splitValidateTest(t, u, ref, root, h, context.Background())
	if got.Validation == nil || !got.Validation.Green || got.Finished {
		t.Fatalf("old evidence reused: %+v", got)
	}
	for _, kind := range []string{"review", "intent"} {
		if !strings.Contains(strings.Join(got.Missing, ";"), "Arbeitsbaum-Prüfbeleg: "+kind) {
			t.Fatalf("missing stale %s: %+v", kind, got)
		}
	}
	splitSendOK(t, u, ref, h, review)
	got, err = u.splitStatus(context.Background(), ref, h)
	if err != nil || got.Finished {
		t.Fatal("old intent reused", got, err)
	}
	splitSendOK(t, u, ref, h, intent)
	got, err = u.splitStatus(context.Background(), ref, h)
	if err != nil || !got.Finished {
		t.Fatal("fresh evidence rejected", got, err)
	}
}
