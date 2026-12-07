package gledki

import (
	"fmt"
	"io"
	"reflect"
)

// Deferred is the type of a parameter of a function of the user, which gets
// a call not yet run. The function runs the call by calling the Deferred, as
// many times as it wants: never, once, or once for every item of a list.
// Every time the call runs anew, so it sees the stash as it is then.
//
//	func times(_ gledki.Stash, n int, content gledki.Deferred) gledki.TagFunc
//
// With ${Times(2, Exec(`row`))} times gets Exec(`row`) not yet run. Only a
// call can be deferred (Deferred takes only a call): a literal is a compile
// error.
//
// A Deferred writes only to the writer, which the function gives it. Usually
// that is the writer of the TagFunc, which the function returns, so the
// output is at the place of the tag in the template. In
// ${Upper(Render(Exec(`p`)))} Render gives it a buffer of its own and returns
// the text, and Upper writes it at the place of the tag. A function, which
// gives it another writer, or keeps it to call it later, writes elsewhere:
// that is the business of the programmer.
//
// Why a type of its own and not TagFunc: a parameter of type TagFunc gets the
// TagFunc, which the nested call returns, run at once, as f(g()) in Go. A
// Deferred parameter says in the signature of the function, that the call
// must wait. An alias of TagFunc would be the same type, so the two could not
// be told apart. It has the same signature, so TagFunc(d) converts it without
// a cost.
type Deferred func(w io.Writer, tag string) (int, error)

// deferredType is the type of a [Deferred] parameter, which [paramOf] marks
// as written.
var deferredType = reflect.TypeFor[Deferred]()

// deferred returns the Deferred for the argument `a`, `i` of the call `c`,
// in the execution `e`. For a nested call it runs the call every time it is
// called. For a stash key or a dotted name it reads the value every time it
// is called, not when `c` runs, and runs it: the value must be a TagFunc or a
// Deferred, for example a call kept with Set. It gets the key or the dotted
// name as its tag, not the tag given to the Deferred, as a TagFunc in the
// stash does (see [withTag]). Any other value panics with the call and the
// argument, as [arg] does.
func (a *argument) deferred(e *execution, c *call, i int) Deferred {
	if a.call != nil {
		return Deferred(a.call.tagFunc(e))
	}
	return func(w io.Writer, _ string) (int, error) {
		var v any
		if a.field != nil {
			v = a.field.value(e.stash)
		} else {
			v = e.stash[a.text]
		}
		switch f := v.(type) {
		case TagFunc:
			return f(w, a.text)
		case Deferred:
			return f(w, a.text)
		}
		panic(fmt.Sprintf("%s: argument %d (%s) is %T, not a call; Deferred takes only a call", c.text, i+1, a.text, v))
	}
}
