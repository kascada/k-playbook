package project

import (
	"context"
	"strings"
	"testing"
)

func TestTaskSplitSelectionHidesSubtasksButKeepsResolution(t *testing.T) {
	ctx := context.Background()
	store := newFakeDocStore("kamran")
	store.put("user/kamran/tasks/001-parent.md", "---\ntitle: Parent\nsubtasks: [002-subtask-child.md]\n---\n")
	child := store.put("user/kamran/tasks/002-subtask-child.md", "---\ntitle: Child\nsubtask-of: 001-parent.md\n---\n")
	child.title = "Child" // List deliberately exposes title only.
	store.put("user/kamran/tasks/003-normal.md", "---\ntitle: Normal\n---\n\nsubtask-of: just a body example\n")
	store.put("user/kamran/tasks/done/004-subtask-done.md", "---\ntitle: Done\nsubtask-of: 001-parent.md\n---\n")
	docs := newTestUserDocs(t, store, DocKinds)
	for _, opts := range []DocListOptions{
		{Kind: "tasks"}, {Kind: "tasks", Done: true}, {Kind: "tasks", User: "*"},
	} {
		list, err := docs.List(ctx, opts)
		if err != nil || list.Total != 2 || len(list.Items) != 2 {
			t.Fatalf("default selection %+v: %+v, %v", opts, list, err)
		}
		for _, item := range list.Items {
			if strings.Contains(item.Ref, "subtask-") {
				t.Fatalf("subtask in default selection: %+v", item)
			}
		}
	}
	for _, opts := range []DocListOptions{
		{Kind: "tasks", Number: 2},
		{Kind: "tasks", Name: "subtask-child"},
		{Kind: "tasks", Number: 4, Done: true},
	} {
		list, err := docs.List(ctx, opts)
		if err != nil || list.Total != 1 || !strings.Contains(list.Items[0].Ref, "subtask-") {
			t.Fatalf("explicit resolution %+v: %+v, %v", opts, list, err)
		}
	}
	read, err := store.Read(ctx, "user/kamran/tasks/002-subtask-child.md")
	if err != nil || read.Content == nil || !strings.Contains(*read.Content, "subtask-of:") {
		t.Fatalf("explicit read: %+v, %v", read, err)
	}
	briefing, err := briefingDocs(ctx, docs, "tasks")
	if err != nil || len(briefing) != 2 {
		t.Fatalf("briefing selection: %+v, %v", briefing, err)
	}
	if len(store.creates)+len(store.writes)+len(store.renames) != 0 {
		t.Fatal("selection wrote documents")
	}
}
