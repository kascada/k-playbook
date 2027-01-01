package project

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestResolveLeaseTargetsDoneAndMoved(t *testing.T) {
	for _, split := range []bool{false, true} {
		name := "ordinary"
		if split {
			name = "split"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			store := newFakeDocStore("tester")
			docs := splitTestDocs(t, store)
			parent := "keph:/user/tester/tasks/001-ordinary.md"
			targets := []string{parent}
			if split {
				made, err := docs.taskSplitWith(ctx, splitTestOptions())
				if err != nil {
					t.Fatal(err)
				}
				parent = made.Parent
				targets = []string{parent, "keph:/user/tester/tasks/002-subtask-a.md", "keph:/user/tester/tasks/003-subtask-b.md"}
			} else {
				store.put(strings.TrimPrefix(parent, "keph:/"), "---\ntitle: Ordinary\n---\n")
			}
			open := func(string) (*UserDocs, error) { return docs, nil }
			check := func(refs []string) {
				t.Helper()
				got, err := ResolveLeaseTargetsVia(ctx, "", refs, open)
				if err != nil || !reflect.DeepEqual(got, []string{parent}) {
					t.Fatalf("refs=%v: got %v, %v", refs, got, err)
				}
			}
			check(targets)
			var doneTargets []string
			for _, ref := range targets {
				old := strings.TrimPrefix(ref, "keph:/")
				done := strings.Replace(old, "/tasks/", "/tasks/done/", 1)
				store.docs[done] = store.docs[old]
				delete(store.docs, old)
				doneTargets = append(doneTargets, "keph:/"+done)
			}
			// A waiting acquire retries with its original refs after another run
			// moved the task; explicit done refs and aliases share that same key.
			check(targets)
			check(doneTargets)
			check(append(targets, doneTargets...))
			check([]string{strings.Replace(doneTargets[0], "/tester/", "/~/", 1)})
		})
	}
}
