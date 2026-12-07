package gledki

import (
	"strings"
	"testing"

	"github.com/kberov/gledki/stavki"
)

// wrapperCase is one case of [TestWrappers]: what a wrapper of Gledki returns
// and what the function of stavki, which it calls, returns.
type wrapperCase struct {
	name      string
	got, want stavki.TagFunc
}

// TestWrappers checks that [If], [IfElse], [Unless] and [Set] write the same
// as the functions of stavki, which they call.
func TestWrappers(t *testing.T) {
	s := Stash{}
	for _, c := range []wrapperCase{
		{"If", If(true, "x"), stavki.If(true, "x")},
		{"IfElse", IfElse(false, "a", 5), stavki.IfElse(false, "a", 5)},
		{"Unless", Unless(false, "x"), stavki.Unless(false, "x")},
		{"Set", Set(s, "k", 1), stavki.Set(map[string]any{}, "k", 1)},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got, want strings.Builder
			if _, err := c.got(&got, "t"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.want(&want, "t"); err != nil {
				t.Fatal(err)
			}
			if got.String() != want.String() {
				t.Errorf("got %q, want %q", got.String(), want.String())
			}
		})
	}
	if s["k"] != 1 {
		t.Errorf(`s["k"] = %#v, want 1`, s["k"])
	}
	msg := panicMessage(func() { Set(nil, "k", 1) })
	if !strings.Contains(msg, `Set("k"): the stash is nil`) {
		t.Errorf("panic message %q", msg)
	}
}
