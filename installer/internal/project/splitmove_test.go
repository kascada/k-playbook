package project

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

type splitMoveFailStore struct {
	*fakeDocStore
	failName string
}

func (s *splitMoveFailStore) Rename(ctx context.Context, from, to string) (kephalaion.Document, error) {
	if from == s.failName {
		return kephalaion.Document{}, errors.New("injected rename failure")
	}
	return s.fakeDocStore.Rename(ctx, from, to)
}

func completedSplitMoveFixture(t *testing.T) (*UserDocs, *fakeDocStore, string) {
	t.Helper()
	u, store, ref, h, root := splitValidationFixture(t, `["true"]`)
	for _, child := range []string{"002-subtask-a.md", "003-subtask-b.md"} {
		splitSendOK(t, u, ref, h, SplitEventData{Type: "started", Subtask: child})
		splitSendOK(t, u, ref, h, SplitEventData{Type: "done", Subtask: child})
		splitValidateTest(t, u, ref, root, h, context.Background())
	}
	splitSendOK(t, u, ref, h, SplitEventData{Type: "review", Message: "reviewed"})
	splitSendOK(t, u, ref, h, SplitEventData{Type: "intent", Intent: true, Message: "intent met"})
	return u, store, ref
}

func TestSplitMovePartialFailureRetry(t *testing.T) {
	for _, reopen := range []bool{false, true} {
		for _, failFile := range []string{"003-subtask-b.md", "001-verbund.md"} {
			t.Run(strings.Join([]string{map[bool]string{false: "done", true: "reopen"}[reopen], failFile}, "/"), func(t *testing.T) {
				ctx := context.Background()
				u, store, ref := completedSplitMoveFixture(t)
				from, to := "user/tester/tasks/", "user/tester/tasks/done/"
				if reopen {
					if _, err := u.Done(ctx, ref); err != nil {
						t.Fatal(err)
					}
					from, to = to, from
					ref = "keph:/" + from + "001-verbund.md"
				}
				failing := &splitMoveFailStore{fakeDocStore: store, failName: from + failFile}
				u.store = failing
				if _, err := u.move(ctx, ref, !reopen); err == nil {
					t.Fatal("expected partial failure")
				}
				if store.docs[to+"002-subtask-a.md"] == nil || store.docs[from+"001-verbund.md"] == nil {
					t.Fatal("expected moved first child and unmoved parent")
				}
				if _, err := u.splitInventory(ctx); err == nil {
					t.Fatal("partial inventory must still block ordinary operations")
				}
				failing.failName = ""
				if _, err := u.move(ctx, ref, !reopen); err != nil {
					t.Fatalf("retry failed: %v", err)
				}
				if _, err := u.splitInventory(ctx); err != nil {
					t.Fatalf("inventory after retry: %v", err)
				}
				for _, file := range []string{"001-verbund.md", "002-subtask-a.md", "003-subtask-b.md"} {
					if store.docs[from+file] != nil || store.docs[to+file] == nil {
						t.Fatalf("wrong final location: %s", file)
					}
				}
			})
		}
	}
}

func TestSplitMoveRetryPreservesChecks(t *testing.T) {
	for _, reopen := range []bool{false, true} {
		for _, damage := range []string{"collision", "wrong-parent", "missing", "stale-evidence"} {
			if reopen && damage == "stale-evidence" {
				continue
			}
			t.Run(map[bool]string{false: "done", true: "reopen"}[reopen]+"/"+damage, func(t *testing.T) {
				ctx := context.Background()
				u, store, ref := completedSplitMoveFixture(t)
				from, to := "user/tester/tasks/", "user/tester/tasks/done/"
				if reopen {
					if _, err := u.Done(ctx, ref); err != nil {
						t.Fatal(err)
					}
					from, to = to, from
					ref = "keph:/" + from + "001-verbund.md"
				}
				failing := &splitMoveFailStore{fakeDocStore: store, failName: from + "003-subtask-b.md"}
				u.store = failing
				if _, err := u.move(ctx, ref, !reopen); err == nil {
					t.Fatal("expected failure")
				}
				failing.failName = ""
				child := to + "002-subtask-a.md"
				switch damage {
				case "collision":
					store.put(from+"002-subtask-a.md", "foreign content")
				case "wrong-parent":
					store.put(child, strings.ReplaceAll(store.docs[child].content, "001-verbund.md", "999-other.md"))
				case "missing":
					delete(store.docs, child)
				case "stale-evidence":
					store.put(child, store.docs[child].content+"\nChanged specification.\n")
				}
				renamed, written := len(store.renames), len(store.writes)
				if _, err := u.move(ctx, ref, !reopen); err == nil {
					t.Fatal("unsafe retry accepted")
				}
				if len(store.renames) != renamed || len(store.writes) != written {
					t.Fatal("rejected retry must not write")
				}
				if damage == "collision" && store.docs[from+"002-subtask-a.md"].content != "foreign content" {
					t.Fatal("foreign content overwritten")
				}
			})
		}
	}
}
