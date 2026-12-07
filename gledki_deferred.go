package gledki

import (
	"io"
	"reflect"
)

// Deferred is the type of a parameter of a function of the user, which gets
// a call not yet run. The function runs the call by calling the Deferred, as
// many times as it wants: never, once, or once for every item of a list.
// Every time the call runs anew, so it sees the stash as it is then.
//
//	func repeat(_ gledki.Stash, n int, content gledki.Deferred) gledki.TagFunc
//
// With ${Repeat(2, Exec(`row`))} repeat gets Exec(`row`) not yet run. Only a
// call can be deferred (Deferred takes only a call): a literal is a compile
// error.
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

// deferred returns the Deferred, which runs the nested call of the argument
// `a` in the execution `e` every time it is called.
func (a *argument) deferred(e *execution) Deferred {
	return Deferred(a.call.tagFunc(e))
}
