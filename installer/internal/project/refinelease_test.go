package project

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestResolveLeaseTargetsOwnOpenTasks(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	made, err := docs.taskSplitWith(ctx, splitTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	store.put("user/tester/tasks/010-ordinary.md", "---\ntitle: Ordinary\n---\n\nAn ordinary task.\n")
	store.put("user/tester/tasks/done/011-done.md", "---\ntitle: Done\n---\n")
	open := func(string) (*UserDocs, error) { return docs, nil }
	got, err := ResolveLeaseTargetsVia(ctx, t.TempDir(), []string{
		"keph:/user/~/tasks/002-subtask-a.md", made.Parent,
		"keph:/user/tester/tasks/003-subtask-b.md", "keph:/user/~/tasks/010-ordinary.md",
		"keph:/user/tester/tasks/010-ordinary.md",
	}, open)
	want := []string{made.Parent, "keph:/user/tester/tasks/010-ordinary.md"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
	for _, target := range []string{
		"keph:/user/other/tasks/010-ordinary.md", "keph:/user/other/tasks/done/011-done.md",
		"keph:/user/tester/tasks/099-missing.md", "project:/010-ordinary.md",
		"keph:/user/tester/tasks/../010-ordinary.md",
	} {
		t.Run(target, func(t *testing.T) {
			if result, err := ResolveLeaseTargetsVia(ctx, "", []string{target}, open); err == nil || result != nil {
				t.Fatalf("invalid target accepted: %v, %v", result, err)
			}
		})
	}
	if _, err := ResolveLeaseTargetsVia(ctx, "", nil, open); err == nil {
		t.Fatal("empty targets accepted")
	}
}

func TestResolveLeaseTargetsRejectsOrphanSubtask(t *testing.T) {
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	store.put("user/tester/tasks/002-subtask-a.md", "---\ntitle: A\nsubtask-of: 001-missing.md\npaths: [a/]\n---\n")
	_, err := ResolveLeaseTargetsVia(context.Background(), "", []string{"keph:/user/~/tasks/002-subtask-a.md"}, func(string) (*UserDocs, error) { return docs, nil })
	if err == nil || !strings.Contains(err.Error(), "Rest") {
		t.Fatal(err)
	}
}

func TestBriefingTaskSplitProgress(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	made, err := docs.taskSplitWith(ctx, splitTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	parent := store.docs[strings.TrimPrefix(made.Parent, "keph:/")]
	line, _ := splitEventLine(SplitEventData{Type: "done", Subtask: "002-subtask-a.md"})
	parent.content = strings.TrimRight(parent.content, "\n") + "\n## Split runtime\n" + line + "\n"
	store.docs[strings.TrimPrefix(made.Parent, "keph:/")] = parent
	items, err := briefingDocs(ctx, docs, "tasks")
	if err != nil || len(items) != 1 || items[0].Progress != "1/2 subtasks erledigt" || items[0].WaitReason != "1 subtasks bereit" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestSplitStatusRefineLease(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("tester")
	docs := splitTestDocs(t, store)
	made, err := docs.taskSplitWith(ctx, splitTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	docs.splitProjectDir = root
	lock := worklock.New(root)
	held, err := lock.RefineAcquire("", worklock.Holder{Session: "test", Client: "opencode", Process: worklock.FindHolder()}, []string{made.Parent})
	if err != nil || held.State != worklock.StateAcquired {
		t.Fatalf("%+v %v", held, err)
	}
	t.Cleanup(func() { lock.RefineRelease(held.Token) })
	status, err := docs.splitStatus(ctx, made.Parent, nil)
	if err != nil || !status.RefineRunning || len(status.Ready) != 0 || status.Finished {
		t.Fatalf("%+v %v", status, err)
	}
	if _, err := lock.RefineRelease(held.Token); err != nil {
		t.Fatal(err)
	}
	status, err = docs.splitStatus(ctx, made.Parent, nil)
	if err != nil || status.RefineRunning || len(status.Ready) != 2 {
		t.Fatalf("%+v %v", status, err)
	}
}
