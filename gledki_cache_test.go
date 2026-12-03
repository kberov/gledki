package gledki

import (
	"io"
	"testing"
)

// TestCompileCachedByName checks that a compiled template is kept under the
// name, which the program gives to Exec, so the next Exec finds it at once,
// and that nothing is kept, when [CacheTemplates] is false.
func TestCompileCachedByName(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("<p>${v}</p>"))
	tpls := newIn(t, root, tagsPair)
	if _, err := tpls.Exec(io.Discard, "page", Stash{"v": "x"}); err != nil {
		t.Fatal(err)
	}
	cached, ok := tpls.byName.load("page")
	if !ok {
		t.Fatal(`"page" is not kept by its name`)
	}
	compiledT, err := tpls.compile("page")
	if err != nil {
		t.Fatal(err)
	}
	if cached != compiledT {
		t.Fatal("compile does not return the template kept by its name")
	}
}

// TestCompileNotCachedByName checks that nothing is kept by name, when
// [CacheTemplates] is false (during development).
func TestCompileNotCachedByName(t *testing.T) {
	CacheTemplates = false
	t.Cleanup(func() { CacheTemplates = true })
	root := t.TempDir()
	writeFiles(t, root, page("<p>${v}</p>"))
	tpls := newIn(t, root, tagsPair)
	if _, err := tpls.Exec(io.Discard, "page", Stash{"v": "x"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := tpls.byName.load("page"); ok {
		t.Fatal(`"page" is kept by its name, but CacheTemplates is false`)
	}
}
