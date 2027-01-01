package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/worklock"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRefineLeaseTool(t *testing.T) {
	noHolder(t)
	root := newLockProject(t)
	before := lockResolveTargets
	lockResolveTargets = func(_ context.Context, dir string, targets []string) ([]string, error) {
		if dir != root {
			t.Fatalf("dir: %s", dir)
		}
		for _, target := range targets {
			if target == "bad" {
				return nil, fmt.Errorf("invalid target")
			}
		}
		return []string{"parent"}, nil
	}
	t.Cleanup(func() { lockResolveTargets = before })
	call := func(input refineLeaseInput) lockAnswer {
		input.ProjectDir = root
		result, _, err := refineLeaseTool(context.Background(), nil, input)
		if err != nil {
			t.Fatal(err)
		}
		var answer lockAnswer
		if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &answer); err != nil {
			t.Fatal(err)
		}
		if result.IsError == answer.OK {
			t.Fatalf("envelope mismatch: %+v", answer)
		}
		return answer
	}
	taken := call(refineLeaseInput{Action: "acquire", Targets: []string{"child"}, Session: "s", Purpose: "review"})
	if !taken.OK || taken.State != worklock.StateAcquired {
		t.Fatalf("acquire: %+v", taken)
	}
	busy := call(refineLeaseInput{Action: "acquire", Targets: []string{"parent"}})
	if !busy.OK || busy.State != worklock.StateBusy || busy.Target != "parent" || busy.Reason != "refine_running" || busy.Holder.Session != "s" {
		t.Fatalf("busy: %+v", busy)
	}
	waited := call(refineLeaseInput{Action: "wait", Targets: []string{"child"}, Seconds: 1})
	if !waited.OK || waited.State != worklock.StateBusy || waited.Reason != "refine_running" {
		t.Fatalf("wait: %+v", waited)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelled, _, err := refineLeaseTool(ctx, nil, refineLeaseInput{ProjectDir: root, Action: "wait", Targets: []string{"child"}})
	if err != nil {
		t.Fatal(err)
	}
	var cancelledAnswer lockAnswer
	if err := json.Unmarshal([]byte(cancelled.Content[0].(*mcp.TextContent).Text), &cancelledAnswer); err != nil {
		t.Fatal(err)
	}
	if !cancelled.IsError || cancelledAnswer.Error == nil || cancelledAnswer.Error.Code != "cancelled" {
		t.Fatalf("cancelled: %+v", cancelledAnswer)
	}
	checked := call(refineLeaseInput{Action: "check", Token: taken.Token, Targets: []string{"bad"}})
	if !checked.OK || checked.State != worklock.StateHeld {
		t.Fatalf("check: %+v", checked)
	}
	status := call(refineLeaseInput{Action: "status", Targets: []string{"child"}})
	if !status.OK || status.Token != "" || status.Holder.Purpose != "review" {
		t.Fatalf("status: %+v", status)
	}
	released := call(refineLeaseInput{Action: "release", Token: taken.Token, Targets: []string{"bad"}})
	if !released.OK || released.State != worklock.StateReleased {
		t.Fatalf("release: %+v", released)
	}
	for _, input := range []refineLeaseInput{{Action: "acquire"}, {Action: "check"}, {Action: "release"}, {Action: "wait", Seconds: 101}, {Action: "unknown"}, {Action: "acquire", Targets: []string{"bad"}}} {
		answer := call(input)
		if answer.OK || answer.Error == nil {
			t.Fatalf("invalid: %+v", answer)
		}
	}
}

func TestLockToolTargetsAndRefineConflict(t *testing.T) {
	noHolder(t)
	root := newLockProject(t)
	before := lockResolveTargets
	lockResolveTargets = func(_ context.Context, _ string, _ []string) ([]string, error) { return []string{"parent"}, nil }
	t.Cleanup(func() { lockResolveTargets = before })
	session := lockSession(t, "test")
	taken := callLock(t, session, map[string]any{"projectDir": root, "action": "acquire", "targets": []string{"child"}})
	if !taken.OK || taken.State != worklock.StateAcquired {
		t.Fatalf("run: %+v", taken)
	}
	callLock(t, session, map[string]any{"projectDir": root, "action": "check", "token": taken.Token})
	callLock(t, session, map[string]any{"projectDir": root, "action": "acquire", "token": taken.Token})
	busy, err := worklock.New(root).RefineAcquire("", worklock.Holder{}, []string{"parent"})
	if err != nil || busy.Reason != "run_running" || busy.Target != "parent" {
		t.Fatalf("refine: %+v %v", busy, err)
	}
}

func TestLockWaitTimeoutOverflow(t *testing.T) {
	if _, err := lockWaitTimeout(int(^uint(0) >> 1)); err == nil {
		t.Fatal("overflow accepted")
	}
}
