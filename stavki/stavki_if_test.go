package stavki

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// ifCase is one case of [TestIf]: a TagFunc, returned by [If], [IfElse] or
// [Unless], and what it writes.
type ifCase struct {
	name string
	f    TagFunc
	want string
}

// ifCases are the cases of [TestIf].
var ifCases = []ifCase{
	{"if true string", If(true, "x"), "x"},
	{"if false", If(false, "x"), ""},
	{"if true bytes", If(true, []byte("b")), "b"},
	{"if true TagFunc", If(true, IfElse(false, "a", "e")), "e"},
	{"if true nil", If(true, nil), ""},
	{"if true number", If(true, 5), "5"},
	{"if false string", If(false, `selected`), ""},
	{"ifelse true", IfElse(true, "a", "e"), "a"},
	{"ifelse false empty", IfElse(false, "a", ""), ""},
	{"ifelse true empty string", IfElse(true, ``, `no`), ""},
	{"ifelse false empty bytes", IfElse(false, `no`, []byte{}), ""},
	{"ifelse false float", IfElse(false, 1, 2.5), "2.5"},
	{"unless false", Unless(false, "x"), "x"},
	{"unless true", Unless(true, "x"), ""},
	{"unless false nil", Unless(false, nil), ""},
}

// TestIf checks what the TagFuncs, returned by [If], [IfElse] and [Unless],
// write.
func TestIf(t *testing.T) {
	for _, c := range ifCases {
		t.Run(c.name, func(t *testing.T) {
			var out strings.Builder
			if _, err := c.f(&out, "t"); err != nil {
				t.Fatal(err)
			}
			if out.String() != c.want {
				t.Fatalf("got %q, want %q", out.String(), c.want)
			}
		})
	}
}

// TestValueEmptyIsNoop checks that [value] allocates nothing for an empty
// value.
func TestValueEmptyIsNoop(t *testing.T) {
	for name, v := range map[string]any{"nil": nil, "string": "", "bytes": []byte{}} {
		t.Run(name, func(t *testing.T) {
			if n := testing.AllocsPerRun(100, func() { sink = value(v) }); n != 0 {
				t.Fatalf("value(%#v) allocates %v times, want 0", v, n)
			}
		})
	}
}

// TestSet checks that [Set] puts the value in the map and writes nothing.
func TestSet(t *testing.T) {
	s := map[string]any{}
	var out strings.Builder
	if _, err := Set(s, "k", 1)(&out, "t"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "" {
		t.Fatalf("Set wrote %q, want nothing", out.String())
	}
	if s["k"] != 1 {
		t.Fatalf(`s["k"] = %#v, want 1`, s["k"])
	}
}

// TestSetNilPanics checks that [Set] panics with a nil map.
func TestSetNilPanics(t *testing.T) {
	msg := panicMessage(func() { Set(nil, "k", 1) })
	if !strings.Contains(msg, `Set("k"): the stash is nil`) {
		t.Fatalf("panic message %q", msg)
	}
}

// sink keeps the TagFunc alive outside the loop, like a value in a stash, so
// that the closure escapes to the heap as it does in an application.
var sink TagFunc

func BenchmarkIf(b *testing.B) {
	var buf bytes.Buffer
	cond := false
	for b.Loop() {
		cond = !cond
		buf.Reset()
		sink = If(cond, `/img/user.svg`)
		_, _ = sink(&buf, `if`)
	}
}

func BenchmarkIfTagFunc(b *testing.B) {
	var buf bytes.Buffer
	tf := TagFunc(func(w io.Writer, _ string) (int, error) {
		return io.WriteString(w, `/img/user.svg`)
	})
	cond := false
	for b.Loop() {
		cond = !cond
		buf.Reset()
		sink = If(cond, tf)
		_, _ = sink(&buf, `if`)
	}
}

func BenchmarkIfElse(b *testing.B) {
	var buf bytes.Buffer
	cond := false
	for b.Loop() {
		cond = !cond
		buf.Reset()
		sink = IfElse(cond, `/img/user.svg`, ``)
		_, _ = sink(&buf, `if_else`)
	}
}
