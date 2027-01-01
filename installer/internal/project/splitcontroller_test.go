package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

// Exercise controller event sequences against the runtime, including real Git
// snapshots and executable full validations rather than fabricated green events.
func controllerFixture(t *testing.T, commands string) (*UserDocs, *fakeDocStore, string, *worklock.HolderView, string) {
	t.Helper()
	u, store, ref, h, root := splitValidationFixture(t, commands)
	b := store.docs["user/tester/tasks/003-subtask-b.md"]
	store.put("user/tester/tasks/003-subtask-b.md", splitHeaderFields(b.content, map[string]any{"after": []string{}}))
	store.put("user/tester/tasks/004-subtask-finish.md", splitHeaderFields(composeTask("004", "Finish", "", "Gemeinsame Schlussarbeit.\n\n## Ziel\n\nAbschließen.\n"), map[string]any{"subtask-of": "001-verbund.md", "after": []string{"002-subtask-a.md", "003-subtask-b.md"}, "paths": []string{"finish"}}))
	p := store.docs["user/tester/tasks/001-verbund.md"]
	store.put("user/tester/tasks/001-verbund.md", splitHeaderFields(p.content, map[string]any{"subtasks": []string{"002-subtask-a.md", "003-subtask-b.md", "004-subtask-finish.md"}}))
	return u, store, ref, h, root
}

func controllerWrite(t *testing.T, root, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSplitControllerParallelFinishAndCompletion(t *testing.T) {
	u, _, ref, h, root := controllerFixture(t, `["test ! -f a/result || grep -qx ok a/result", "test ! -f b/result || grep -qx ok b/result"]`)
	ctx := context.Background()
	splitSendOK(t, u, ref, h, SplitEventData{Type: "decision", Message: "snapshot 001-verbund.md preserved-tree"})
	got, err := u.splitStatus(ctx, ref, h)
	if len(got.Decisions) != 1 || got.Decisions[0] != "snapshot 001-verbund.md preserved-tree" {
		t.Fatal("snapshot decision lost on status reload", got)
	}
	if err != nil || len(got.Ready) != 2 {
		t.Fatal(got, err)
	}
	for _, name := range []string{"002-subtask-a.md", "003-subtask-b.md"} {
		splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: name})
	}
	_, p, _, _, _ := u.splitLoad(ctx, ref)
	if _, err := u.splitValidate(ctx, root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h); err == nil {
		t.Fatal("validated while parallel writers were running")
	}
	// Two actual processes write disjoint paths concurrently, like the workers.
	var cmds []*exec.Cmd
	for _, dir := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-c", "printf 'ok\\n' > "+dir+"/result")
		cmd.Dir = root
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		name, path := "002-subtask-a.md", "a/result"
		if i == 1 {
			name, path = "003-subtask-b.md", "b/result"
		}
		splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: name, ChangedPaths: []string{path}})
		if _, err := u.splitStatus(ctx, ref, h); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "004-subtask-finish.md"}); err == nil {
		t.Fatal("finish started before full wave validation")
	}
	got = splitValidateTest(t, u, ref, root, h, ctx)
	if got.Validation == nil || !got.Validation.Green || got.PathCheck == nil || !got.PathCheck.Green {
		t.Fatal(got)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "004-subtask-finish.md"})
	controllerWrite(t, root, "finish/result", "integrated\n")
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "004-subtask-finish.md", ChangedPaths: []string{"finish/result"}})
	got = splitValidateTest(t, u, ref, root, h, ctx)
	if got.Finished {
		t.Fatal("finished without review and intent")
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "review", Message: "valid common review", Critical: 0})
	got, err = splitSend(t, u, ref, h, SplitEventData{Type: "intent", Intent: true, Message: "whole group intent met"})
	if err != nil || !got.Finished {
		t.Fatal(got, err)
	}
	if _, err := u.Done(ctx, ref); err != nil {
		t.Fatal(err)
	}
}

func TestSplitControllerAbortReconcileAndRestart(t *testing.T) {
	u, _, ref, h, root := controllerFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	next := &worklock.HolderView{Number: 2}
	got, err := u.splitStatus(context.Background(), ref, next)
	if err != nil || !got.AskUser || got.Subtasks[0].State != "unclear" {
		t.Fatal(got, err)
	}
	if _, err := splitSend(t, u, ref, next, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
		t.Fatal("new owner started before reconciling delegated writer")
	}
	_, p, _, _, _ := u.splitLoad(context.Background(), ref)
	if _, err := u.splitValidate(context.Background(), root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, next); err == nil {
		t.Fatal("unclear writer allowed full validation")
	}
	splitSendOK(t, u, ref, next, SplitEventData{Type: "user-answer", Subtask: "002-subtask-a.md", Answer: "ended", Message: "Nutzer: keine Sitzung arbeitet mehr"})
	splitSendOK(t, u, ref, next, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	got, err = u.splitStatus(context.Background(), ref, next)
	if err != nil || got.Subtasks[0].Attempts != 1 || got.BudgetUsed != 0 {
		t.Fatal(got, err)
	}
}

func TestSplitControllerRedWaveRetryReplacementAndBudgetEnd(t *testing.T) {
	u, _, ref, h, root := controllerFixture(t, `["printf 'check\\n' | tee -a .k-playbook/work/budget-checks", "grep -qx ok a/result"]`)
	ctx := context.Background()
	name := "002-subtask-a.md"
	var proofs []SplitEventData
	// Exhaust all three replacement slots, with the same tree after each return.
	for replacement := 0; replacement <= 3; replacement++ {
		for attempt := 0; attempt < 2; attempt++ {
			if attempt > 0 {
				splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: name})
			}
			splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: name})
			controllerWrite(t, root, "a/result", "bad\n")
			splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: name, ChangedPaths: []string{"a/result"}})
			before, err := u.splitStatus(ctx, ref, h)
			if err != nil || !before.ValidationRequired {
				t.Fatal("no check requested after failed", before, err)
			}
			got := splitValidateTest(t, u, ref, root, h, ctx)
			if got.Validation == nil || got.Validation.Green || got.ValidationRequired || got.PathCheck == nil || !got.PathCheck.Green || len(got.Validation.Commands) != 2 || got.Validation.Commands[1].ExitCode != 1 {
				t.Fatal("red command did not produce a usable validation", got)
			}
			if previous := len(proofs) - 1; previous >= 0 && (got.Validation.Generation <= proofs[previous].Generation || got.Validation.Tree != proofs[previous].Tree) {
				t.Fatal("expected new generation and unchanged tree", got.Validation, proofs[previous])
			}
			proofs = append(proofs, *got.Validation)
			if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
				t.Fatal("red wave admitted unrelated pending work")
			}
			if got.Subtasks[0].State == "done" || slices.Contains(got.Ready, "004-subtask-finish.md") {
				t.Fatal("red check released follow-up work", got)
			}
		}
		if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "retry", Subtask: name}); err == nil {
			t.Fatal("third attempt admitted")
		}
		e := SplitEventData{Type: "new-subtask", Replaces: name, Draft: &SplitDraft{Name: "repair", Title: "Repair", Body: "Gesamte fehlende Leistung liefern.\n\n## Ziel\n\nErgebnis und enge Prüfung.\n"}, Message: "analysis and Critic complete"}
		got, err := splitSend(t, u, ref, h, e)
		if replacement == 3 {
			if err == nil || !strings.Contains(err.Error(), "Nutzer fragen") {
				t.Fatal("budget exhaustion did not request user", got, err)
			}
			break
		}
		if err != nil || got.BudgetUsed != replacement+1 {
			t.Fatal(got, err)
		}
		for _, s := range got.Subtasks {
			if s.Name == name {
				name = s.Replacement
				break
			}
		}
	}
	counts, err := os.ReadFile(filepath.Join(root, ".k-playbook/work/budget-checks"))
	if err != nil || string(counts) != strings.Repeat("check\n", 8) || len(proofs) != 8 {
		t.Fatalf("expected eight actual validations, got %q with %d receipts: %v", counts, len(proofs), err)
	}
	_, _, _, run, err := u.splitLoad(ctx, ref)
	if err != nil || run.tasks[name].State != "failed" || run.tasks[name].Attempts != 2 || run.tasks["004-subtask-finish.md"].Attempts != 0 {
		t.Fatal("budget stop changed the last failure or started the final work", err)
	}
}

func TestSplitControllerRejectFailureOfGreenOrOlderWave(t *testing.T) {
	u, _, ref, h, root := controllerFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "failed", Subtask: "002-subtask-a.md"}); err == nil {
		t.Fatal("done reopened without red full validation")
	}
	splitValidateTest(t, u, ref, root, h, context.Background())
	if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "failed", Subtask: "002-subtask-a.md"}); err == nil {
		t.Fatal("green completed task reopened")
	}
}

func TestSplitControllerReviewCorrectionInvalidatesCompletion(t *testing.T) {
	u, _, ref, h, root := controllerFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	splitValidateTest(t, u, ref, root, h, context.Background())
	splitSendOK(t, u, ref, h, SplitEventData{Type: "review", Message: "important finding in a"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "failed", Subtask: "002-subtask-a.md", Message: "delegate important finding"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "retry", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	got := splitValidateTest(t, u, ref, root, h, context.Background())
	if got.Finished || got.Subtasks[0].Attempts != 2 {
		t.Fatal(got)
	}
}
