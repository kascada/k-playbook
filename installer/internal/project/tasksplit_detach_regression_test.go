package project

import (
	"context"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

func TestSplitDetachRejectsUnorderedRemainingPaths(t *testing.T) {
	for _, dry := range []bool{true, false} {
		t.Run(map[bool]string{true: "dry", false: "apply"}[dry], func(t *testing.T) {
			ctx := context.Background()
			store := newFakeDocStore("tester")
			docs := splitTestDocs(t, store)
			o := splitTestOptions()
			o.Subtasks[0].Paths = []string{"same/"}
			o.Subtasks[1].After = []string{"a"}
			o.Subtasks = append(o.Subtasks, SplitDraft{Key: "c", Title: "C", Name: "c", Body: "Teil C.\n\n## Ziel\n\nC bauen.\n", Paths: []string{"same/"}, After: []string{"b"}})
			if _, err := docs.taskSplitWith(ctx, o); err != nil {
				t.Fatal(err)
			}
			revision := store.revision
			_, err := docs.taskSplitWith(ctx, TaskSplitOptions{Mode: "detach", Ref: "keph:/user/tester/tasks/003-subtask-b.md", SinceRevision: store.docs["user/tester/tasks/003-subtask-b.md"].revision, Intent: "B einzeln.", DryRun: dry})
			if err == nil || !strings.Contains(err.Error(), "ungeordnete Pfadüberschneidung") {
				t.Fatalf("expected graph conflict, got %v", err)
			}
			if store.revision != revision || len(store.renames) != 0 {
				t.Fatal("rejected detach changed documents")
			}
			if _, err := docs.splitInventory(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSplitDetachProtectsCompletedDependents(t *testing.T) {
	for _, marker := range []string{"child", "parent"} {
		for _, dry := range []bool{true, false} {
			t.Run(marker+map[bool]string{true: "/dry", false: "/apply"}[dry], func(t *testing.T) {
				ctx := context.Background()
				store := newFakeDocStore("tester")
				docs := splitTestDocs(t, store)
				o := splitTestOptions()
				o.Subtasks[1].After = []string{"a"}
				o.Subtasks = append(o.Subtasks, SplitDraft{Key: "c", Title: "C", Name: "c", Body: "Teil C.\n\n## Ziel\n\nC bauen.\n", Paths: []string{"c/"}, After: []string{"b"}})
				if _, err := docs.taskSplitWith(ctx, o); err != nil {
					t.Fatal(err)
				}
				name, text := "user/tester/tasks/004-subtask-c.md", "<!-- k-task-split: done 2026-12-30 -->"
				if marker == "parent" {
					name, text = "user/tester/tasks/001-verbund.md", "<!-- k-task-split: subtask 004-subtask-c.md done 2026-12-30 -->"
				}
				store.put(name, store.docs[name].content+"\n"+text+"\n")
				revision := store.revision
				_, err := docs.taskSplitWith(ctx, TaskSplitOptions{Mode: "detach", Ref: "keph:/user/tester/tasks/002-subtask-a.md", SinceRevision: store.docs["user/tester/tasks/002-subtask-a.md"].revision, Intent: "Einzeln.", DetachDependents: true, DryRun: dry})
				if err == nil || !strings.Contains(err.Error(), "bereits erledigter subtask") {
					t.Fatalf("expected completed dependent rejection, got %v", err)
				}
				if store.revision != revision || len(store.renames) != 0 {
					t.Fatal("rejected detach changed documents")
				}
			})
		}
	}
}

type splitConcurrentRenameStore struct {
	DocStore
	when    string
	unknown bool
}

func (s *splitConcurrentRenameStore) Rename(ctx context.Context, old, name string) (kephalaion.Document, error) {
	change := func(target string) error {
		r, err := s.DocStore.Read(ctx, target)
		if err != nil {
			return err
		}
		_, err = s.DocStore.Write(ctx, target, *r.Content+"\nImportant concurrent addition.\n", r.Revision)
		return err
	}
	if s.when == "before" {
		if err := change(old); err != nil {
			return kephalaion.Document{}, err
		}
	}
	d, err := s.DocStore.Rename(ctx, old, name)
	if err != nil {
		return d, err
	}
	if s.when == "after" {
		if err := change(name); err != nil {
			return d, err
		}
	}
	if s.unknown {
		return kephalaion.Document{}, &kephalaion.ToolError{Code: kephalaion.CodeOutcomeUnknown, Message: "Antwort verloren"}
	}
	return d, nil
}

func TestSplitDetachRenamePreservesConcurrentContent(t *testing.T) {
	for _, when := range []string{"before", "after"} {
		for _, unknown := range []bool{false, true} {
			t.Run(when+map[bool]string{true: "/unknown", false: "/known"}[unknown], func(t *testing.T) {
				ctx := context.Background()
				store := newFakeDocStore("tester")
				docs := splitTestDocs(t, store)
				if _, err := docs.taskSplitWith(ctx, splitTestOptions()); err != nil {
					t.Fatal(err)
				}
				docs.store = &splitConcurrentRenameStore{DocStore: store, when: when, unknown: unknown}
				_, err := docs.taskSplitWith(ctx, TaskSplitOptions{Mode: "detach", Ref: "keph:/user/tester/tasks/002-subtask-a.md", SinceRevision: store.docs["user/tester/tasks/002-subtask-a.md"].revision, Intent: "Einzeln."})
				wantCode(t, err, DocCodeStaleRevision)
				if !strings.Contains(store.docs["user/tester/tasks/002-a.md"].content, "Important concurrent addition.") {
					t.Fatal("concurrent content lost")
				}
				if len(store.renames) != 1 {
					t.Fatal("rename repeated", store.renames)
				}
				if _, err := splitTestDocs(t, store).splitInventory(ctx); err == nil {
					t.Fatal("incomplete detach must remain blocked")
				}
			})
		}
	}
}

func TestSplitDetachUnknownRenameReadsBack(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	if _, err := docs.taskSplitWith(ctx, splitTestOptions()); err != nil {
		t.Fatal(err)
	}
	docs.store = &splitConcurrentRenameStore{DocStore: store, unknown: true}
	if _, err := docs.taskSplitWith(ctx, TaskSplitOptions{Mode: "detach", Ref: "keph:/user/tester/tasks/002-subtask-a.md", SinceRevision: store.docs["user/tester/tasks/002-subtask-a.md"].revision, Intent: "Einzeln."}); err != nil {
		t.Fatal(err)
	}
	if len(store.renames) != 1 {
		t.Fatal("rename repeated", store.renames)
	}
	if _, err := docs.splitInventory(ctx); err != nil {
		t.Fatal(err)
	}
}
