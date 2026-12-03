package gledki

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// registerNestedFuncs registers the functions of the tests of nested calls.
// It is called by [registerTestFuncs].
func registerNestedFuncs() {
	Func("Anything", StashFunc0(anything))
	Func("IsRoot", StashFunc0(isRoot))
	Func("Is", StashFunc1(is))
	Func("PathP", StashFunc0(pathP))
	Func("Bold", StashFunc0(bold))
	Func("Day", StashFunc0(day))
	Func("Show", StashFunc1(show))
	Func("Wrap", StashFunc1(wrap))
	Func("Tagged", StashFunc0(tagged))
}

// anything returns the value of "a" in the stash, so its result has the type
// any.
func anything(s Stash) any { return s["a"] }

// isRoot returns the bool under "admin" in the stash.
func isRoot(s Stash) bool { b, _ := s["admin"].(bool); return b }

// is returns the bool under `key` in the stash.
func is(s Stash, key string) bool { b, _ := s[key].(bool); return b }

func pathP(Stash) string { return "p" }

// markup is a named []byte: it is assignable to []byte, but is not the same
// type.
type markup []byte

func bold(Stash) markup { return markup("<b>") }

// day returns a value, which implements fmt.Stringer.
func day(Stash) time.Weekday { return time.Monday }

func show(_ Stash, s fmt.Stringer) string { return s.String() }

// wrap returns the TagFunc it gets, so it writes the nested call.
func wrap(_ Stash, f TagFunc) TagFunc { return f }

// tagged returns [writeTag], so the output shows the tag it gets.
func tagged(Stash) TagFunc { return writeTag }

// nestedCases are the cases of [TestNestedCalls].
var nestedCases = []callCase{
	{name: "message names nested call", files: page("${If(Anything(), `x`)}"),
		stash: Stash{"a": "yes"}, panics: "If(Anything(), `x`): argument 1 (Anything()) is string, not bool"},
	{name: "if true", files: page("[${If(IsRoot(), `a`)}]"), stash: Stash{"admin": true}, want: "[a]"},
	{name: "if false", files: page("[${If(IsRoot(), `a`)}]"), stash: Stash{"admin": false}, want: "[]"},
	{name: "ifelse", files: page("${IfElse(IsRoot(), `a`, `b`)}"), stash: Stash{"admin": false}, want: "b"},
	{name: "unless", files: page("${Unless(IsRoot(), `a`)}"), stash: Stash{"admin": false}, want: "a"},
	{name: "unchosen exec not run", files: page("[${If(IsRoot(), Exec(`missing`))}]"),
		stash: Stash{"admin": false}, want: "[]"},
	{name: "string param", files: page("${Upper(Hello())}"), stash: Stash{"name": "Ana"}, want: "HELLO, ANA"},
	{name: "two arguments", files: page("${Upper(Pick(`t`, `1`))}"), stash: Stash{"t": "1"}, want: "SELECTED"},
	{name: "exec path", files: map[string]string{"page.htm": "${Exec(PathP())}", "p.htm": "P"},
		stash: Stash{}, want: "P"},
	{name: "nested args then next call",
		files: page("[${IfElse(Is(`k`), Pick(`t`, `1`), `c`)}|${IfElse(n, `x`, `y`)}]"),
		stash: Stash{"k": true, "t": "1", "n": false}, want: "[selected|y]"},
	{name: "key inside now", files: page("${If(Is(k), `x`)}"), stash: Stash{"k": "f", "f": true}, want: "x"},
	{name: "field inside now", files: page("${If(Is(p.FirstName), `x`)}"),
		stash: Stash{"p": &person{FirstName: "f"}, "f": true}, want: "x"},
	{name: "now inside now", files: page("${If(Is(PathP()), `x`)}"), stash: Stash{"p": true}, want: "x"},
	{name: "eager inside unchosen branch", files: page("[${If(u, Upper(Hello()))}]"),
		stash: Stash{"u": false, "name": "Ana"}, want: "[]"},
	{name: "any fits", files: page("${If(Anything(), `x`)}"), stash: Stash{"a": true}, want: "x"},
	{name: "any nil", files: page("${If(Anything(), `x`)}"),
		stash: Stash{}, panics: "argument 1 (Anything()) is <nil>, not bool"},
	{name: "assignable converted", files: page("${Raw(Bold())}"), stash: Stash{}, want: "<b>"},
	{name: "interface param", files: page("${Show(Day())}"), stash: Stash{}, want: "Monday"},
	{name: "any gets value", files: page("${Type(IsRoot())}"), stash: Stash{"admin": true}, want: "bool true"},
	{name: "any gets string", files: page("${Type(Hello())}"), stash: Stash{"name": "Ana"}, want: "string Hello, Ana"},
	{name: "tagfunc passed", files: page("${Wrap(Tagged())}"), stash: Stash{}, want: "Wrap(Tagged())"},
	{name: "set keeps call", files: page("${Set(`x`, Hello())}${x}|${Set(`name`, `Bo`)}${x}"),
		stash: Stash{"name": "Ana"}, want: "Hello, Ana|Hello, Bo"},
}

// TestNestedCalls checks the calls, which are arguments of other calls.
func TestNestedCalls(t *testing.T) { runCallCases(t, nestedCases) }

// nestedCompileCase is one case of [TestNestedCompileErrors]: a template and
// the expected error after "page.htm, line 1: ".
type nestedCompileCase struct {
	name, text, want string
}

// nestedCompileCases are the cases of [TestNestedCompileErrors].
var nestedCompileCases = []nestedCompileCase{
	{"string for bool", "${If(Hello(), `x`)}", "If(Hello(), `x`): argument 1: Hello() returns string, not bool"},
	{"if has no value", "${If(If(u, `a`), `x`)}",
		"If(If(u, `a`), `x`): argument 1: If(u, `a`) has no value; only a part of If, IfElse or Unless and the value of Set can be such a call"},
	{"exec has no value", "${Upper(Exec(`p`))}",
		"Upper(Exec(`p`)): argument 1: Exec(`p`) has no value; only a part of If, IfElse or Unless and the value of Set can be such a call"},
	{"set has no value", "${If(Set(`k`, `v`), `x`)}", "If(Set(`k`, `v`), `x`): argument 1: Set(`k`, `v`) has no value; only a part of If, IfElse or Unless and the value of Set can be such a call"},
	{"named type", "${Label(Hello())}", "Label(Hello()): argument 1: Hello() returns string, not gledki.code"},
	{"tagfunc for bool", "${If(Mark(`k`), `x`)}",
		"If(Mark(`k`), `x`): argument 1: Mark(`k`) returns fasttemplate.TagFunc, not bool"},
	{"string for tagfunc", "${Wrap(Hello())}", "Wrap(Hello()): argument 1: Hello() returns string, not fasttemplate.TagFunc"},
	{"exec for any", "${Type(Exec(`p`))}", "Type(Exec(`p`)): argument 1: Exec(`p`) has no value; only a part of If, IfElse or Unless and the value of Set can be such a call"},
	{"if for any", "${Type(If(u, `a`))}", "Type(If(u, `a`)): argument 1: If(u, `a`) has no value; only a part of If, IfElse or Unless and the value of Set can be such a call"},
	{"deep error", "${IfElse(u, `a`, Upper(Count()))}", "Upper(Count()): argument 1: Count() returns int, not string"},
}

// TestNestedCompileErrors checks that a nested call, whose result does not fit
// its parameter, is a compile error with the template file and the line.
func TestNestedCompileErrors(t *testing.T) {
	for _, c := range nestedCompileCases {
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

// TestNestedAllocs checks what a nested call, which runs at once, costs: a
// bool result nothing more than a bool from the stash, because a bool is put
// in an any without an allocation; a string result one allocation more than
// the same string from the stash, which is already in an any.
func TestNestedAllocs(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"ifkey.htm":    "<p>${If(u, `a`)}</p>",
		"ifnow.htm":    "<p>${If(IsRoot(), `a`)}</p>",
		"upperkey.htm": "<p>${Upper(v)}</p>",
		"uppernow.htm": "<p>${Upper(Hello())}</p>",
	})
	tpls := newIn(t, root, tagsPair)
	stash := Stash{"u": true, "admin": true, "name": "Ana", "v": "Hello, Ana"}
	allocs := func(path string) float64 {
		if _, err := tpls.Exec(io.Discard, path, stash); err != nil {
			t.Fatal(err)
		}
		return testing.AllocsPerRun(100, func() { _, _ = tpls.Exec(io.Discard, path, stash) })
	}
	for _, c := range []struct {
		now, key string
		want     float64
	}{
		{"ifnow", "ifkey", 0},
		// Hello makes two strings, and its result is put in an any.
		{"uppernow", "upperkey", 3},
	} {
		if got := allocs(c.now) - allocs(c.key); got != c.want {
			t.Errorf("%s allocates %v times more than %s, want %v", c.now, got, c.key, c.want)
		}
	}
}

// TestNestedOldCompiledFile checks a compiled file, written by v0.7.13, with a
// call, which was allowed then and is a compile error now: the call is parsed
// again from the compiled text, so the template is compiled again from its
// file, and the error names the file and the line. It does not panic at
// execution.
func TestNestedOldCompiledFile(t *testing.T) {
	root := t.TempDir()
	const text = "<p>\n${If(Hello(), `x`)}</p>"
	writeFiles(t, root, page(text))
	tpls := newIn(t, root, tagsPair)
	compiledFile := tpls.toFullPath("page") + CompiledSuffix
	if err := os.WriteFile(compiledFile, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	var err error
	msg := panicMessage(func() { _, err = tpls.Exec(&out, "page", Stash{"name": "Ana"}) })
	const want = "page.htm, line 2: If(Hello(), `x`): argument 1: Hello() returns string, not bool"
	if msg != "" || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("the error must contain %q, got %v (panic %q)", want, err, msg)
	}
}

// TestValueDeferredArgument checks that [call.value] panics with the call and
// the argument, when an argument is a deferred call: only a part of If,
// IfElse or Unless or the value of Set can be one, and they have no value, so
// this is a mistake in gledki, which must not become nil silently.
func TestValueDeferredArgument(t *testing.T) {
	inner := &call{text: "G()", fn: &builtin{}}
	c := &call{text: "F(G())", fn: &builtin{value: func(*execution, *call, []any) any { return nil }},
		args: []argument{{kind: argCall, text: "G()", call: inner}}}
	e := newExecution(nil, Stash{}, nil)
	msg := panicMessage(func() { c.value(e) })
	const want = "F(G()): argument 1 (G()) is a deferred call, which cannot be passed to a call run at once"
	if msg != want {
		t.Fatalf("got %q, want %q", msg, want)
	}
}
