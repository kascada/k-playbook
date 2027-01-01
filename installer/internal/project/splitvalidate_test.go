package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func splitValidationFixture(t *testing.T, commands string) (*UserDocs, *fakeDocStore, string, *worklock.HolderView, string) {
	t.Helper()
	root := t.TempDir()
	cmd := exec.Command("git", "init", "-q", root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if err := os.MkdirAll(filepath.Join(root, "a"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "dirty"), []byte("preexisting\n"), 0600); err != nil {
		t.Fatal(err)
	}
	u, store, ref, h := splitRunFixture(t, true)
	p := store.docs["user/tester/tasks/001-verbund.md"]
	content := strings.Replace(p.content, "Full validation commands: [\"go test ./...\"]", "Full validation commands: "+commands, 1)
	_, sum, err := SplitFrame(content)
	if err != nil {
		t.Fatal(err)
	}
	content = strings.Replace(content, splitLastFrame(p.content), "<!-- k-task-split: frame "+sum+" -->", 1)
	store.put("user/tester/tasks/001-verbund.md", content)
	u.splitProjectDir = root
	return u, store, ref, h, root
}
func splitLastFrame(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "<!-- k-task-split: frame ") {
			return line
		}
	}
	return ""
}
func splitValidateTest(t *testing.T, u *UserDocs, ref, root string, h *worklock.HolderView, ctx context.Context) SplitStatusResult {
	t.Helper()
	_, p, _, _, err := u.splitLoad(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	got, err := u.splitValidate(ctx, root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func splitSendOK(t *testing.T, u *UserDocs, ref string, h *worklock.HolderView, e SplitEventData) {
	t.Helper()
	if _, err := splitSend(t, u, ref, h, e); err != nil {
		t.Fatal(err)
	}
}
func TestSplitValidateTwoWavesDirtyNewFilesAndRepair(t *testing.T) {
	u, _, ref, h, root := splitValidationFixture(t, `["test -f a/new", "test -f a/dirty"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	if err := os.WriteFile(filepath.Join(root, "a/new"), []byte("wave one"), 0600); err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md", ChangedPaths: []string{"a/new"}})
	got := splitValidateTest(t, u, ref, root, h, context.Background())
	_, _, _, r, err := u.splitLoad(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	e := splitLastEvent(r, "wave-validated")
	if !e.Green || e.Tree == "" || len(e.Commands) != 2 || e.Commands[0].ExitCode != 0 || e.Log == "" {
		t.Fatalf("%+v %+v", got, e)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(e.Log))); err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"})
	if err := os.MkdirAll(filepath.Join(root, "b"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b/new"), []byte("wave two"), 0600); err != nil {
		t.Fatal(err)
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "003-subtask-b.md", ChangedPaths: []string{"b/new"}})
	splitValidateTest(t, u, ref, root, h, context.Background())
	_, _, _, r, _ = u.splitLoad(context.Background(), ref)
	if !splitLastEvent(r, "wave-validated").Green {
		t.Fatal("previous wave or dirty preexisting file leaked into second wave")
	}
	if err := os.WriteFile(filepath.Join(root, "b/new"), []byte("repair"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = u.splitStatus(context.Background(), ref, h)
	if err != nil || !strings.Contains(strings.Join(got.Missing, ";"), "Arbeitsbaum seit Validierung") {
		t.Fatal(got, err)
	}
	splitValidateTest(t, u, ref, root, h, context.Background())
	_, _, _, r, _ = u.splitLoad(context.Background(), ref)
	if !splitLastEvent(r, "wave-validated").Green {
		t.Fatal("repair did not revalidate")
	}
}

func TestSplitValidateUnassignedForeignAndAmbiguousPaths(t *testing.T) {
	for _, test := range []struct {
		name  string
		path  string
		claim []string
	}{
		{"unassigned", "a/new", nil}, {"foreign", "b/new", []string{"b/new"}}, {"unclaimed-extra", "a/new", []string{"a/missing"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			u, _, ref, h, root := splitValidationFixture(t, `["true"]`)
			splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, test.path)), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, test.path), []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md", ChangedPaths: test.claim})
			splitValidateTest(t, u, ref, root, h, context.Background())
			_, _, _, r, _ := u.splitLoad(context.Background(), ref)
			if splitLastEvent(r, "paths-checked").Green || splitLastEvent(r, "wave-validated").Green {
				t.Fatal("invalid paths green")
			}
			if _, err := splitSend(t, u, ref, h, SplitEventData{Type: "started", Subtask: "003-subtask-b.md"}); err == nil {
				t.Fatal("red admitted successor")
			}
		})
	}
}

func TestSplitValidateRedCancelledAndRunning(t *testing.T) {
	for _, commands := range []string{`["false"]`, `["sleep 5"]`} {
		t.Run(commands, func(t *testing.T) {
			u, _, ref, h, root := splitValidationFixture(t, commands)
			splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
			_, p, _, _, _ := u.splitLoad(context.Background(), ref)
			if _, err := u.splitValidate(context.Background(), root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h); err == nil {
				t.Fatal("running validated")
			}
			splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			splitValidateTest(t, u, ref, root, h, ctx)
			_, _, _, r, _ := u.splitLoad(context.Background(), ref)
			e := splitLastEvent(r, "wave-validated")
			if e.Green || len(e.Commands) != 1 || e.Commands[0].ExitCode == 0 {
				t.Fatal(e)
			}
		})
	}
}

func TestSplitValidateFrameChangeAndWholeListPrecheck(t *testing.T) {
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: "002-subtask-a.md"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	p := store.docs["user/tester/tasks/001-verbund.md"]
	store.put("user/tester/tasks/001-verbund.md", strings.Replace(p.content, `["true"]`, `["touch marker", "true && /usr/bin/git fetch"]`, 1))
	p = store.docs["user/tester/tasks/001-verbund.md"]
	if _, err := u.splitValidate(context.Background(), root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h); err == nil {
		t.Fatal("blocked list accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "marker")); !os.IsNotExist(err) {
		t.Fatal("first command ran")
	}
	store.put("user/tester/tasks/001-verbund.md", strings.Replace(p.content, `["touch marker", "true && /usr/bin/git fetch"]`, `["true", "true"]`, 1))
	p = store.docs["user/tester/tasks/001-verbund.md"]
	if _, err := u.splitValidate(context.Background(), root, SplitValidateOptions{Ref: ref, SinceRevision: p.revision}, h); err == nil {
		t.Fatal("unconfirmed frame ran")
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "frame-confirmed", Message: "Nutzer: ja"})
	splitValidateTest(t, u, ref, root, h, context.Background())
}

func TestSplitValidateCommandPolicyDryRun(t *testing.T) {
	for _, command := range []string{"true && gh api user", "true; /usr/bin/git fetch", "true | git push", "env git pull", "/usr/bin/env gh api user"} {
		store := newFakeDocStore("tester")
		u := splitTestDocs(t, store)
		o := splitTestOptions()
		o.DryRun = true
		o.Body = strings.Replace(o.Body, "go test ./...", command, 1)
		if _, err := u.taskSplitWith(context.Background(), o); err == nil {
			t.Fatal("accepted", command)
		}
		if len(store.writes) != 0 {
			t.Fatal("dry run wrote")
		}
	}
}
