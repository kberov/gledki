package gledki

import (
	"io"
	"strings"
	"testing"
)

// registerDeferredFuncs registers the functions of the tests of Deferred
// parameters. It is called by [registerTestFuncs].
func registerDeferredFuncs() {
	Func("Repeat", StashFunc2(repeat))
	Func("Next", StashFunc0(next))
	Func("Render", StashFunc1(render))
}

// repeat writes `content` `n` times, so a test sees how many times a Deferred
// parameter runs its call.
func repeat(_ Stash, n int, content Deferred) TagFunc {
	return func(w io.Writer, tag string) (nn int, err error) {
		for range n {
			k, err := content(w, tag)
			nn += k
			if err != nil {
				return nn, err
			}
		}
		return nn, nil
	}
}

// next adds one to the int under "n" in the stash and returns it, so every
// run of the call gives another value.
func next(s Stash) int {
	n, _ := s["n"].(int)
	s["n"] = n + 1
	return n + 1
}

// render writes `content` and returns what it wrote, so a function with a
// Deferred parameter can itself be a nested call, which runs at once.
func render(_ Stash, content Deferred) string {
	var b strings.Builder
	if _, err := content(&b, "render"); err != nil {
		panic(err)
	}
	return b.String()
}

// deferredCases are the cases of [TestDeferredCalls].
var deferredCases = []callCase{
	{name: "exec repeated", files: map[string]string{"page.htm": "${Repeat(2, Exec(`p`))}", "p.htm": "P"},
		stash: Stash{}, want: "PP"},
	{name: "not run", files: page("[${Repeat(0, Exec(`missing`))}]"), stash: Stash{}, want: "[]"},
	{name: "runs every time", files: page("${Repeat(3, Next())}"), stash: Stash{"n": 0}, want: "123"},
	{name: "set kept call", files: map[string]string{"page.htm": "${Set(`row`, Exec(`p`))}${Repeat(2, row)}", "p.htm": "P"},
		stash: Stash{}, want: "PP"},
	{name: "deferred value in stash", files: page("${Repeat(2, row)}"), stash: Stash{"row": Deferred(writeTag)}, want: "rowrow"},
	{name: "field with tagfunc", files: page("${Repeat(2, page.Row)}"),
		stash: Stash{"page": struct{ Row TagFunc }{writeTag}}, want: "page.Rowpage.Row"},
	{name: "key not a call", files: page("${Repeat(1, name)}"), stash: Stash{"name": "Ana"},
		panics: "Repeat(1, name): argument 2 (name) is string, not a call; Deferred takes only a call"},
	{name: "missing key", files: page("${Repeat(1, name)}"), stash: Stash{},
		panics: "Repeat(1, name): argument 2 (name) is <nil>, not a call; Deferred takes only a call"},
	{name: "read when written", files: page("${Repeat(0, name)}"), stash: Stash{"name": "Ana"}, want: ""},
	{name: "nested run at once", files: map[string]string{"page.htm": "${Upper(Render(Exec(`p`)))}", "p.htm": "p"},
		stash: Stash{}, want: "P"},
}

// TestDeferredCalls checks that a function of the user gets a nested call
// for a Deferred parameter not yet run, and runs it as many times as it
// wants.
func TestDeferredCalls(t *testing.T) { runCallCases(t, deferredCases) }

// deferredCompileCases are the cases of [TestDeferredCompileErrors].
var deferredCompileCases = []nestedCompileCase{
	{"literal", "${Repeat(2, `-`)}", "Repeat(2, `-`): argument 2: Deferred takes only a call, not the literal `-`"},
}

// TestDeferredCompileErrors checks that only a call can be passed to a
// Deferred parameter.
func TestDeferredCompileErrors(t *testing.T) {
	for _, c := range deferredCompileCases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, page(c.text))
			_, err := newIn(t, root, tagsPair).Compile("page")
			want := "page.htm, line 1: " + c.want
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("the error must contain %q, got %v", want, err)
			}
		})
	}
}
