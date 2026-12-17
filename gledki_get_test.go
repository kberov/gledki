package gledki

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

func init() {
	Func("getKind", StashFunc1(getKind))
	Func("getTwice", StashFunc1(getTwice))
}

// getKind returns the type of `v`, so a test sees, what a function gets.
func getKind(_ Stash, v any) string { return fmt.Sprintf("%T", v) }

// getTwice returns a TagFunc, which writes `f` twice.
func getTwice(_ Stash, f TagFunc) TagFunc {
	return func(w io.Writer, tag string) (int, error) {
		n, err := f(w, tag)
		if err != nil {
			return n, err
		}
		m, err := f(w, tag)
		return n + m, err
	}
}

// getTag is a TagFunc, which writes its tag in brackets.
var getTag = TagFunc(func(w io.Writer, tag string) (int, error) {
	return io.WriteString(w, "<"+tag+">")
})

// getCases are the cases of [TestGet].
var getCases = []callCase{
	{name: "a keyword", files: page("${If(Get(`app.spec.type`), `x`)}"),
		stash: Stash{"app.spec.type": true}, want: "x"},
	{name: "a dash", files: page("${IfElse(Get(`app.node-name`), `x`, `y`)}"),
		stash: Stash{"app.node-name": false}, want: "y"},
	{name: "a number", files: page("${If(Get(`app.ports.0`), `x`)}"),
		stash: Stash{"app.ports.0": true}, want: "x"},
	{name: "in a tag", files: page("[${Get(`app.spec.type`)}]"),
		stash: Stash{"app.spec.type": "web"}, want: "[web]"},
	{name: "a missing key in a tag", files: page("[${Get(`app.spec.type`)}]"),
		stash: Stash{}, want: "[]"},
	{name: "a missing key as a condition", files: page("${If(Get(`app.spec.type`), `x`)}"),
		stash: Stash{}, panics: "argument 1 (Get(`app.spec.type`)) is <nil>, not bool"},
	{name: "a key from the stash", files: page("${Get(k)}"),
		stash: Stash{"k": "app.spec.type", "app.spec.type": "web"}, want: "web"},
	{name: "the items of Each", files: eachFiles("${Each(Get(`app.items`), Exec(`row`))}", "[${name}]"),
		stash: Stash{"app.items": eachTwo}, want: "[a][b]"},
	{name: "an item sees its own key", files: eachFiles("${Each(items, Exec(`row`))}", "[${Get(`name`)}]"),
		stash: Stash{"items": eachTwo, "name": "page"}, want: "[a][b]"},
	{name: "the row of Each", files: eachFiles("${Set(`r`, Exec(`row`))}${Each(items, Get(`r`))}", "${name}"),
		stash: Stash{"items": eachTwo}, want: "ab"},
	{name: "a TagFunc in a tag gets the key", files: page("${Get(`tf`)}"),
		stash: Stash{"tf": getTag}, want: "<tf>"},
	{name: "a TagFunc in a part gets the key", files: page("${If(true, Get(`tf`))}"),
		stash: Stash{"tf": getTag}, want: "<tf>"},
	{name: "a TagFunc is passed as a value", files: page("${getKind(Get(`tf`))}"),
		stash: Stash{"tf": getTag}, want: "stavki.TagFunc"},
	{name: "a passed TagFunc gets the key", files: page("${getTwice(Get(`tf`))}"),
		stash: Stash{"tf": getTag}, want: "<tf><tf>"},
	{name: "Set keeps the call", files: page("${Set(`k`, Get(`x`))}${Set(`x`, `b`)}${k}"),
		stash: Stash{"x": "a"}, want: "b"},
	{name: "Set of a name is a bool", files: page("${Set(`on`, app.tls)}${If(on, `x`)}"),
		stash: Stash{"app.tls": true}, want: "x"},
	{name: "Set of the call is not a bool", files: page("${Set(`k`, Get(`on`))}${If(k, `x`)}"),
		stash: Stash{"on": true}, panics: "argument 1 (k) is stavki.TagFunc, not bool"},
}

// TestGet checks the builtin Get: in a tag, as an argument, with Each and
// Set, and that a TagFunc gets the key, as without Get.
func TestGet(t *testing.T) {
	runCallCases(t, getCases)
}

// TestGetCompileErrors checks that Get takes one string.
func TestGetCompileErrors(t *testing.T) {
	for content, want := range map[string]string{
		"Get()":            "Get takes 1 arguments, got 0",
		"Get(`a`, `b`)":    "Get takes 1 arguments, got 2",
		"Get(1)":           "argument 1",
		"Get(app.spec.ty)": "",
	} {
		_, err := parseCall(content)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", content, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the error must contain %q, got %v", content, want, err)
		}
	}
}

// TestGetRegistered checks that a function of the user cannot be named Get.
func TestGetRegistered(t *testing.T) {
	const want = `gledki.Func("Get"): already registered`
	if msg := panicMessage(func() { Func("Get", StashFunc0(hello)) }); !strings.Contains(msg, want) {
		t.Fatalf("the panic must contain %q, got %q", want, msg)
	}
}
