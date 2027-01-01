package project

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/worklock"
)

const splitTestBody = "Ein Verbund.\n\n## Intent\n\nGemeinsames Ziel.\n\n## Ziel\n\nZwei Teile.\n\n## Zu bauen\n\nTeil A und Teil B.\n\n## Ausführungskontext\n\nFull validation commands: [\"go test ./...\"]\nSubtask commands: [\"go test ./internal/project\"]\nDirty worktree policy: confirmed\nBudget: 2\n"

func splitTestOptions() TaskSplitOptions {
	return TaskSplitOptions{Mode: "new", Title: "Verbund", Name: "verbund", Body: splitTestBody, Subtasks: []SplitDraft{{Key: "a", Title: "A", Name: "a", Body: "Teil A.\n\n## Ziel\n\nA bauen.\n", Paths: []string{"a/"}}, {Key: "b", Title: "B", Name: "b", Body: "Teil B.\n\n## Ziel\n\nB bauen.\n", Paths: []string{"b/"}}}}
}
func splitTestDocs(t *testing.T, store DocStore) *UserDocs {
	t.Helper()
	docs, err := NewUserDocs(DocKinds, store, "tester")
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestSplitNewDryAndApply(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	o := splitTestOptions()
	o.DryRun = true
	dry, err := docs.taskSplitWith(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.creates) != 0 || len(dry.Documents) != 3 || len(dry.Waves) != 1 {
		t.Fatalf("dry: %+v", dry)
	}
	o.DryRun = false
	got, err := docs.taskSplitWith(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.creates) != 3 || !strings.HasSuffix(store.creates[2], "001-verbund.md") {
		t.Fatal(store.creates)
	}
	if !strings.Contains(store.docs["user/tester/tasks/001-verbund.md"].content, "<!-- k-task-split: frame ") {
		t.Fatal(got)
	}
	if _, err := docs.splitInventory(ctx); err != nil {
		t.Fatal(err)
	}
	text := store.docs["user/tester/tasks/001-verbund.md"].content
	_, sum, err := SplitFrame(text)
	if err != nil || !strings.Contains(text, "<!-- k-task-split: frame "+sum+" -->") {
		t.Fatal("Prüfsumme passt nicht", err)
	}
}

func TestSplitConvertPreservesIdentity(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	old := composeTask("010", "Alt", "light", "Ein Auftrag.\n\n## Intent\n\nUnveränderter Intent.\n\n## Referenzen\n\n- `project:/README.md`\n\n## Ziel\n\nBauen.\n\n## Zu bauen\n\n### Etappe 1 — Alt\n\nErledigt.\n\n### Etappe 2 — Neu\n\nOffen.\n\n## Review-Log (2026-01-01)\n\nGeschichte.\n\n<!-- k-task-run: etappe 1 erledigt 2026-01-01 --> fertig\n<!-- k-task-run: snapshot 010-alt.md abc -->\n")
	d := store.put("user/tester/tasks/010-alt.md", old)
	docs := splitTestDocs(t, store)
	o := splitTestOptions()
	o.Mode = "convert"
	o.Ref = "keph:/user/tester/tasks/010-alt.md"
	o.SinceRevision = d.revision
	if _, err := docs.taskSplitWith(ctx, o); err == nil {
		t.Fatal("light akzeptiert")
	}
	o.AllowFull = true
	if _, err := docs.taskSplitWith(ctx, o); err != nil {
		t.Fatal(err)
	}
	text := store.docs["user/tester/tasks/010-alt.md"].content
	for _, want := range []string{"Unveränderter Intent.", "project:/README.md", "### Etappe 1 — Alt", "Geschichte.", "snapshot 010-alt.md abc", "<!-- k-task-split: split 010-alt.md -->"} {
		if !strings.Contains(text, want) {
			t.Errorf("fehlt: %s", want)
		}
	}
	if strings.Contains(text, "### Etappe 2 — Neu") {
		t.Fatal("offene alte Etappe blieb")
	}
}

func TestSplitDetachKeepsNumberAndRemainingParent(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	o := splitTestOptions()
	o.Subtasks[1].After = []string{"a"}
	if _, err := docs.taskSplitWith(ctx, o); err != nil {
		t.Fatal(err)
	}
	child := store.docs["user/tester/tasks/002-subtask-a.md"]
	detach := TaskSplitOptions{Mode: "detach", Ref: "keph:/user/tester/tasks/002-subtask-a.md", SinceRevision: child.revision, Intent: "A einzeln erreichen."}
	if _, err := docs.taskSplitWith(ctx, detach); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.docs["user/tester/tasks/002-a.md"]; !ok {
		t.Fatal("nicht umbenannt")
	}
	if len(store.renames) != 1 {
		t.Fatal(store.renames)
	}
	if _, err := docs.splitInventory(ctx); err != nil {
		t.Fatal(err)
	}
	parent := store.docs["user/tester/tasks/001-verbund.md"].content
	if !strings.Contains(parent, "003-subtask-b.md") {
		t.Fatal("Rest verloren")
	}
	h, err := ParseSplitTaskHeader(store.docs["user/tester/tasks/003-subtask-b.md"].content)
	if err != nil || len(h.After) != 0 {
		t.Fatal(h, err)
	}
}

type splitInterruptStore struct {
	DocStore
	calls, stop int
}

func (s *splitInterruptStore) before() error {
	s.calls++
	if s.calls > s.stop {
		return errors.New("Abbruch")
	}
	return nil
}
func (s *splitInterruptStore) Create(c context.Context, n, b string) (kephalaion.Document, error) {
	if e := s.before(); e != nil {
		return kephalaion.Document{}, e
	}
	return s.DocStore.Create(c, n, b)
}
func (s *splitInterruptStore) Write(c context.Context, n, b string, r int64) (kephalaion.Document, error) {
	if e := s.before(); e != nil {
		return kephalaion.Document{}, e
	}
	return s.DocStore.Write(c, n, b, r)
}
func (s *splitInterruptStore) Rename(c context.Context, n, b string) (kephalaion.Document, error) {
	if e := s.before(); e != nil {
		return kephalaion.Document{}, e
	}
	return s.DocStore.Rename(c, n, b)
}
func TestSplitInterruptionsBlockIncompleteGraphs(t *testing.T) {
	for _, mode := range []string{"new", "convert", "detach"} {
		for stop := 0; stop < 4; stop++ {
			t.Run(mode+string(rune('0'+stop)), func(t *testing.T) {
				ctx := context.Background()
				store := newFakeDocStore("tester")
				docs := splitTestDocs(t, store)
				o := splitTestOptions()
				total := 3
				if mode == "convert" {
					d := store.put("user/tester/tasks/010-alt.md", composeTask("010", "Alt", "", splitTestBody))
					o.Mode = mode
					o.Ref = "keph:/user/tester/tasks/010-alt.md"
					o.SinceRevision = d.revision
				}
				if mode == "detach" {
					o.Subtasks[1].After = []string{"a"}
					if _, err := docs.taskSplitWith(ctx, o); err != nil {
						t.Fatal(err)
					}
					d := store.docs["user/tester/tasks/002-subtask-a.md"]
					o = TaskSplitOptions{Mode: mode, Ref: "keph:/user/tester/tasks/002-subtask-a.md", SinceRevision: d.revision, Intent: "Einzeln."}
					total = 4
				}
				docs.store = &splitInterruptStore{DocStore: store, stop: stop}
				_, err := docs.taskSplitWith(ctx, o)
				if stop >= total {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				if err == nil {
					t.Fatal("Abbruch fehlt")
				}
				_, check := splitTestDocs(t, store).splitInventory(ctx)
				if stop > 0 && check == nil {
					t.Fatal("halber Verbund nicht blockiert")
				}
			})
		}
	}
}

func TestSplitDetachDryAndDependents(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	o := splitTestOptions()
	o.Subtasks[1].After = []string{"a"}
	if _, err := docs.taskSplitWith(ctx, o); err != nil {
		t.Fatal(err)
	}
	revision := store.revision
	detach := TaskSplitOptions{Mode: "detach", Ref: "keph:/user/tester/tasks/002-subtask-a.md", SinceRevision: store.docs["user/tester/tasks/002-subtask-a.md"].revision, Intent: "Einzeln.", DetachDependents: true, DryRun: true}
	dry, err := docs.taskSplitWith(ctx, detach)
	if err != nil {
		t.Fatal(err)
	}
	if store.revision != revision || len(dry.Documents) != 3 {
		t.Fatal(dry)
	}
	detach.DryRun = false
	if _, err := docs.taskSplitWith(ctx, detach); err != nil {
		t.Fatal(err)
	}
	all, err := docs.splitInventory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !all["001-verbund.md"].header.HasSubtasks || len(all["001-verbund.md"].header.Subtasks) != 0 {
		t.Fatal("leerer parent verloren")
	}
	for _, file := range []string{"002-a.md", "003-b.md"} {
		text := all[file].content
		if strings.Index(text, "## Intent") > strings.Index(text, "## Ziel") {
			t.Fatal("Intent-Reihenfolge", file)
		}
	}
}

type splitUncertainStore struct {
	DocStore
	once bool
}

func (s *splitUncertainStore) Create(ctx context.Context, n, b string) (kephalaion.Document, error) {
	d, e := s.DocStore.Create(ctx, n, b)
	if e == nil && !s.once {
		s.once = true
		return kephalaion.Document{}, &kephalaion.ToolError{Code: kephalaion.CodeOutcomeUnknown, Message: "Antwort verloren"}
	}
	return d, e
}
func TestSplitUnknownCreateReadsBack(t *testing.T) {
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, &splitUncertainStore{DocStore: store})
	if _, err := docs.taskSplitWith(context.Background(), splitTestOptions()); err != nil {
		t.Fatal(err)
	}
	if len(store.creates) != 3 {
		t.Fatal("Anlegen wiederholt", store.creates)
	}
}

func TestSplitApplyRespectsWorktreeLock(t *testing.T) {
	root := t.TempDir()
	lock := worklock.New(root)
	held, err := lock.Acquire("", worklock.Holder{Client: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release(held.Token, false, 0)
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	_, err = TaskSplitVia(context.Background(), root, splitTestOptions(), func(string) (*UserDocs, error) { return docs, nil })
	if err == nil || len(store.creates) > 0 {
		t.Fatal(err, store.creates)
	}
}
