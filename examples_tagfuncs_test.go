package gledki_test

import (
	"fmt"
	"io"
	"os"

	gl "github.com/kberov/gledki"
)

// TagFuncs made in Go: the program decides everything and puts the results in
// the stash, and the template has only tags, no calls. If, IfElse and Unless
// choose when they are called in Go and return a TagFunc, which writes the
// chosen value. partial is a function of higher order, made by the program
// (a stavka): it returns a TagFunc, which executes a template file, when its
// tag is written. Its TagFunc is chosen by If, so the file examples/form is
// executed only when showForm is true.
func Example_tagFuncs() {
	tpls := newExamples()
	partial := func(path string, stash gl.Stash) gl.TagFunc {
		return func(w io.Writer, _ string) (int, error) {
			n, err := tpls.Exec(w, path, stash)
			return int(n), err
		}
	}
	// examples/tagfuncs.htm:
	// <header><img src="${avatar}"> ${welcome}${signIn}</header><main>${form}</main>
	// examples/form.htm:
	// <form><h2>${title}</h2></form>
	for _, signedIn := range []bool{true, false} {
		showForm := signedIn
		stash := gl.Stash{"title": "New book"}
		stash["avatar"] = gl.IfElse(signedIn, "/img/user.svg", "/img/users-plus.svg")
		stash["welcome"] = gl.If(signedIn, "Welcome back!")
		stash["signIn"] = gl.Unless(signedIn, `<a href="/signin">Sign in</a>`)
		stash["form"] = gl.If(showForm, partial("examples/form", stash))
		_, _ = tpls.Exec(os.Stdout, "examples/tagfuncs", stash)
		fmt.Println()
	}
	// Output:
	// <header><img src="/img/user.svg"> Welcome back!</header><main><form><h2>New book</h2></form></main>
	// <header><img src="/img/users-plus.svg"> <a href="/signin">Sign in</a></header><main></main>
}

// In Go Set writes the value at once, as stash["title"] = "Books" does. The
// TagFunc, which it returns, writes nothing, so it can stay under a tag in the
// template.
func ExampleSet_tagFunc() {
	tpls := newExamples()
	// examples/tagfuncs_set.htm:
	// ${setTitle}<h1>${title}</h1>
	stash := gl.Stash{}
	stash["setTitle"] = gl.Set(stash, "title", "Books")
	_, _ = tpls.Exec(os.Stdout, "examples/tagfuncs_set", stash)
	// Output:
	// <h1>Books</h1>
}
