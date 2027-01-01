package worklock

import (
	"errors"
	"testing"
)

func TestSplitTransitionRequiresStableOwnership(t *testing.T) {
	lock := New(t.TempDir())
	held, err := lock.Acquire("", Holder{Client: "test"})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	if err := lock.WithHeld("wrong", func(HolderView) error { called = true; return nil }); err == nil || called {
		t.Fatal("wrong token authorized")
	}
	sentinel := errors.New("write failed")
	if err := lock.WithHeld(held.Token, func(view HolderView) error {
		called = true
		if view.Number != held.Number {
			t.Fatal(view)
		}
		return sentinel
	}); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	check, err := lock.Check(held.Token, Holder{})
	if err != nil || check.State != StateHeld {
		t.Fatal(check, err)
	}
	if _, err := lock.Release(held.Token, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := lock.WithHeld(held.Token, func(HolderView) error { t.Fatal("lost token called"); return nil }); err == nil {
		t.Fatal("lost token accepted")
	}
}
