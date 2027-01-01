package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func TestRefineLeaseCLI(t *testing.T) {
	root := newProject(t)
	before := lockResolveTargets
	lockResolveTargets = func(_ context.Context, dir string, targets []string) ([]string, error) {
		if dir != root || len(targets) != 2 {
			t.Fatalf("resolver: %s %v", dir, targets)
		}
		return []string{"parent"}, nil
	}
	t.Cleanup(func() { lockResolveTargets = before })
	call := func(args ...string) (worklock.Result, error) {
		var out bytes.Buffer
		err := runRefineLease(&out, append(args, "--dir", root, "--json"))
		var result worklock.Result
		if out.Len() > 0 {
			if e := json.Unmarshal(out.Bytes(), &result); e != nil {
				t.Fatal(e)
			}
		}
		return result, err
	}
	taken, err := call("acquire", "--target", "child-a", "--target", "child-b", "--session", "s")
	if err != nil || taken.State != worklock.StateAcquired {
		t.Fatalf("acquire: %+v %v", taken, err)
	}
	busy, err := worklock.New(root).Acquire("", worklock.Holder{Targets: []string{"parent"}})
	if err != nil || busy.Reason != "refine_running" {
		t.Fatalf("run: %+v %v", busy, err)
	}
	if text := describeLock(busy); !strings.Contains(text, "Refine läuft") || !strings.Contains(text, "parent") || !strings.Contains(text, "Halter:") {
		t.Fatal(text)
	}
	held, err := call("check", "--token", taken.Token)
	if err != nil || held.State != worklock.StateHeld {
		t.Fatalf("check: %+v %v", held, err)
	}
	again, err := call("acquire", "--token", taken.Token, "--target", "child-a", "--target", "child-b")
	if err != nil || !again.Reentrant {
		t.Fatalf("reentrant: %+v %v", again, err)
	}
	released, err := call("release", "--token", taken.Token)
	if err != nil || released.State != worklock.StateReleased {
		t.Fatalf("release: %+v %v", released, err)
	}
	lost, err := call("check", "--token", taken.Token)
	if exitCodeOf(err) != lockExitNotYours || lost.State != worklock.StateLost {
		t.Fatalf("lost: %+v %v", lost, err)
	}
}

func TestRefineLeaseCLIInvalid(t *testing.T) {
	root := newProject(t)
	for _, args := range [][]string{{"wait", "--seconds", "101"}, {"check"}, {"acquire"}, {"release", "--force"}, {"unknown"}} {
		var out bytes.Buffer
		if err := runRefineLease(&out, append(args, "--dir", root)); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestLockCLIWaitBoundsOverflow(t *testing.T) {
	var out bytes.Buffer
	if err := runLock(&out, []string{"wait", "--dir", newProject(t), "--seconds", "9223372036854775807"}); err == nil {
		t.Fatal("overflow accepted")
	}
}
