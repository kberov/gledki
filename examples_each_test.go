package gledki_test

import (
	"io"
	"os"

	gl "github.com/kberov/gledki"
)

// init registers the functions Times and ForEachItem for the templates. See
// [ExampleDeferred] and [ExampleEach_forEachItem].
func init() {
	gl.Func("Times", gl.StashFunc2(times))
	gl.Func("ForEachItem", gl.StashFunc2(forEachItem))
}

// times writes `content` `n` times. Its parameter of type Deferred gets the
// call not yet run, so the call runs anew every time content is called.
func times(_ gl.Stash, n int, content gl.Deferred) gl.TagFunc {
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

// forEachItem writes `row` for every item, which is not hidden, and gives
// every row its number. The logic stays in Go; Each writes the rows.
func forEachItem(stash gl.Stash, items []gl.Stash, row gl.Deferred) gl.TagFunc {
	visible := make([]gl.Stash, 0, len(items))
	for _, item := range items {
		if item["hidden"] == true {
			continue
		}
		item["row_number"] = len(visible) + 1
		visible = append(visible, item)
	}
	return gl.Each(stash, visible, row)
}

// A function of the user with a Deferred parameter gets the call not yet run
// and runs it as many times as it wants. A call kept with Set is a call too.
// Times is registered in init() of this file:
//
//	gl.Func("Times", gl.StashFunc2(times))
func ExampleDeferred() {
	tpls := newExamples()
	// examples/deferred.htm:
	// <ul>${Times(2, Exec(`examples/each_row`))}</ul>
	// ${Set(`row`, Exec(`examples/each_row`))}<ul>${Times(1, row)}</ul>
	// examples/each_row.htm:
	// <li>${title}: ${name}</li>
	_, _ = tpls.Exec(os.Stdout, "examples/deferred", gl.Stash{"title": "Books", "name": "Go"})
	// Output:
	// <ul><li>Books: Go</li><li>Books: Go</li></ul>
	// <ul><li>Books: Go</li></ul>
}

// Each writes the row for every item. The row sees the keys of the page, and a
// key of the item shadows the key of the page with the same name: the second
// book has its own title.
func ExampleEach() {
	tpls := newExamples()
	// examples/each.htm:
	// <h2>${title}</h2><ul>${Each(books, Exec(`examples/each_row`))}</ul>
	// examples/each_row.htm:
	// <li>${title}: ${name}</li>
	_, _ = tpls.Exec(os.Stdout, "examples/each", gl.Stash{"title": "Books",
		"books": []gl.Stash{{"name": "Go"}, {"name": "Perl", "title": "Camel"}}})
	// Output:
	// <h2>Books</h2><ul><li>Books: Go</li><li>Camel: Perl</li></ul>
}

// In Go, Each gets a Deferred, here one that executes the template of a row,
// and returns a TagFunc, which is put in the stash.
func ExampleEach_go() {
	tpls := newExamples()
	stash := gl.Stash{"title": "Books", "books": []gl.Stash{{"name": "Go"}, {"name": "Perl", "title": "Camel"}}}
	row := gl.Deferred(func(w io.Writer, _ string) (int, error) {
		n, err := tpls.Exec(w, "examples/each_row", stash)
		return int(n), err
	})
	stash["list"] = gl.Each(stash, stash["books"].([]gl.Stash), row)
	// examples/each_go.htm:
	// <ul>${list}</ul>
	_, _ = tpls.Exec(os.Stdout, "examples/each_go", stash)
	// Output:
	// <ul><li>Books: Go</li><li>Camel: Perl</li></ul>
}

// A function of the user chooses and prepares the items in Go and passes them
// to Each with the Deferred it got. ForEachItem is registered in init() of
// this file:
//
//	gl.Func("ForEachItem", gl.StashFunc2(forEachItem))
func ExampleEach_forEachItem() {
	tpls := newExamples()
	// examples/foreach.htm:
	// <ol>${ForEachItem(books, Exec(`examples/foreach_row`))}</ol>
	// examples/foreach_row.htm:
	// <li>${row_number}. ${name}</li>
	_, _ = tpls.Exec(os.Stdout, "examples/foreach", gl.Stash{
		"books": []gl.Stash{{"name": "Go"}, {"name": "Perl", "hidden": true}, {"name": "C"}}})
	// Output:
	// <ol><li>1. Go</li><li>2. C</li></ol>
}
