package gledki

import "testing"

// registerNestedFuncs registers the functions of the tests of nested calls.
// It is called by [registerTestFuncs].
func registerNestedFuncs() {
	Func("Anything", StashFunc0(anything))
}

// anything returns the value of "a" in the stash, so its result has the type
// any.
func anything(s Stash) any { return s["a"] }

// nestedCases are the cases of [TestNestedCalls].
var nestedCases = []callCase{
	{name: "message names nested call", files: page("${If(Anything(), `x`)}"),
		stash: Stash{"a": "yes"}, panics: "If(Anything(), `x`): argument 1 (Anything()) is "},
}

// TestNestedCalls checks the calls, which are arguments of other calls.
func TestNestedCalls(t *testing.T) { runCallCases(t, nestedCases) }
