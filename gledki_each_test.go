package gledki

import (
	"io"
	"maps"
	"strings"
	"testing"
)

// eachFiles returns the files of a case of [TestEach]: the main template
// `text` and the template of a row `row`.
func eachFiles(text, row string) map[string]string {
	return map[string]string{"page.htm": text, "row.htm": row}
}

// eachTwo are two items with a name.
var eachTwo = []Stash{{"name": "a"}, {"name": "b"}}

// eachCases are the cases of [TestEach].
var eachCases = []callCase{
	{name: "exec", files: eachFiles("${Each(items, Exec(`row`))}", "[${name}]"),
		stash: Stash{"items": eachTwo}, want: "[a][b]"},
	{name: "page key visible", files: eachFiles("${Each(items, Exec(`row`))}", "${title}:${name};"),
		stash: Stash{"title": "T", "items": eachTwo}, want: "T:a;T:b;"},
	{name: "item shadows page", files: eachFiles("${Each(items, Exec(`row`))}|${title}", "${title}:${name};"),
		stash: Stash{"title": "T", "items": []Stash{{"name": "a"}, {"name": "b", "title": "C"}}}, want: "T:a;C:b;|T"},
	{name: "item key removed after", files: eachFiles("${Each(items, Exec(`row`))}[${name}]", "${name}"),
		stash: Stash{"items": eachTwo}, want: "ab[]"},
	{name: "set of item key vanishes", files: eachFiles("${Each(items, Exec(`row`))}[${name}]", "${Set(`name`, `x`)}${name}"),
		stash: Stash{"items": eachTwo}, want: "xx[]"},
	{name: "set of other key stays", files: eachFiles("${Each(items, Exec(`row`))}${seen}", "${Set(`seen`, name)}"),
		stash: Stash{"items": eachTwo}, want: "b"},
	{name: "nested each same key", files: map[string]string{"page.htm": "${Each(items, Exec(`row`))}",
		"row.htm": "${name}(${Each(cells, Exec(`cell`))})${name};", "cell.htm": "${name}"},
		stash: Stash{"items": []Stash{{"name": "a", "cells": []Stash{{"name": "x"}}}}}, want: "a(x)a;"},
	{name: "kept row", files: eachFiles("${Set(`r`, Exec(`row`))}${Each(items, r)}", "${name}"),
		stash: Stash{"items": eachTwo}, want: "ab"},
	{name: "empty", files: eachFiles("[${Each(items, Exec(`row`))}]", "${name}"),
		stash: Stash{"items": []Stash{}}, want: "[]"},
	{name: "nil literal", files: eachFiles("[${Each(nil, Exec(`row`))}]", "${name}"), stash: Stash{}, want: "[]"},
	{name: "missing items", files: eachFiles("${Each(items, Exec(`row`))}", "${name}"), stash: Stash{},
		panics: "Each(items, Exec(`row`)): argument 1 (items) is <nil>, not []map[string]interface {}"},
}

// TestEach checks what the builtin Each writes for every item, and what the
// stash has during and after it.
func TestEach(t *testing.T) { runCallCases(t, eachCases) }

// eachRestoreCase is one case of [TestEachRestore]: what the content of the
// row does.
type eachRestoreCase struct {
	name    string
	content Deferred
}

// eachRestoreCases are the cases of [TestEachRestore].
var eachRestoreCases = []eachRestoreCase{
	{"written", func(w io.Writer, _ string) (int, error) { return io.WriteString(w, "x") }},
	{"panic", func(io.Writer, string) (int, error) { panic("row") }},
}

// TestEachRestore checks that after Each, also after a panic in a row, the
// stash has exactly the values of the page again: a shadowed key has its
// value back, and a key of the item, which the page did not have, is gone.
func TestEachRestore(t *testing.T) {
	for _, c := range eachRestoreCases {
		t.Run(c.name, func(t *testing.T) {
			stash := Stash{"title": "T"}
			want := maps.Clone(stash)
			items := []Stash{{"name": "a", "title": "C"}}
			_ = panicMessage(func() { _, _ = Each(stash, items, c.content)(io.Discard, "each") })
			if !maps.Equal(stash, want) {
				t.Fatalf("the stash is %v, want %v", stash, want)
			}
			if _, ok := stash["name"]; ok {
				t.Fatal("the key name of the item must be gone")
			}
		})
	}
}

// TestEachAllocs checks that Each allocates nothing for every item: with
// four items it allocates as much as with two.
func TestEachAllocs(t *testing.T) {
	content := Deferred(func(io.Writer, string) (int, error) { return 0, nil })
	allocs := func(n int) float64 {
		items := make([]Stash, n)
		for i := range items {
			items[i] = Stash{"name": "a"}
		}
		write := Each(Stash{}, items, content)
		return testing.AllocsPerRun(100, func() { _, _ = write(io.Discard, "each") })
	}
	if two, four := allocs(2), allocs(4); two != four {
		t.Fatalf("Each allocates %v times with two items and %v with four", two, four)
	}
}

// TestEachRegistered checks that Each is a builtin: a function of the user
// cannot be registered under its name.
func TestEachRegistered(t *testing.T) {
	const want = `gledki.Func("Each"): already registered`
	if msg := panicMessage(func() { Func("Each", StashFunc0(hello)) }); !strings.Contains(msg, want) {
		t.Fatalf("the panic must contain %q, got %q", want, msg)
	}
}
