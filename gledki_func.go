package gledki

import (
	"fmt"
	"go/token"
	"io"
	"reflect"
	"sync/atomic"

	"github.com/kberov/gledki/stavki"
)

// Function is a Go function, made ready to be called from templates by one
// of the adapters [StashFunc0], [StashFunc1] or [StashFunc2], and registered
// with [Func]. Only these adapters make a Function, which holds a function.
// The zero value (`var f Function` or `Function{}`) holds none, and Func
// panics with it.
type Function struct{ b *builtin }

// builtinsRead is set at the start of the first compile of a template (see
// [Gledki.compile]), before [parseCall] reads [builtins]. From then on [Func]
// refuses to register, so builtins is only read while many goroutines compile
// templates, without a lock.
var builtinsRead atomic.Bool

// Func registers the function `fn` under `name` for all templates of all
// [Gledki] instances of the program, so a template can call it, for example
// ${Selected(`currency`, `EUR`)}. Register the functions in init() (or in
// main before the first compile): Func panics, when any template was already
// compiled, when `name` is not a Go identifier or is already registered (also
// the builtins If, IfElse, Unless, Exec, Set, Each and Get), and when `fn`
// holds no function (the zero [Function]).
//
// Func is not safe for concurrent use. The init() functions of a program run
// one after another in one goroutine, before main, so registering there is
// safe.
//
// The function gets the stash of the current execution as its first
// argument. As a rule it only reads it and returns a result; Set is the
// builtin, which writes to the stash. Nothing checks this: a value, which the
// function writes, is seen by the tags after the call and by the templates
// executed with Exec after it.
func Func(name string, fn Function) {
	switch {
	case fn.b == nil:
		panic(fmt.Sprintf("gledki.Func(%q): no function", name))
	case !token.IsIdentifier(name):
		panic(fmt.Sprintf("gledki.Func(%q): not a Go identifier", name))
	case builtins[name] != nil:
		panic(fmt.Sprintf("gledki.Func(%q): already registered", name))
	case builtinsRead.Load():
		panic(fmt.Sprintf("gledki.Func(%q): templates are already compiled; register functions in init()", name))
	}
	builtins[name] = fn.b
}

// StashFunc0 makes a [Function] from `f`, which takes only the stash; it is
// called in a template without arguments: ${Today()}. The result of `f` is
// written like a stash value (nil, string, []byte, an integer, a float or
// [TagFunc]).
func StashFunc0[R any](f func(Stash) R) Function {
	return Function{&builtin{run: func(e *execution, w io.Writer, c *call, _ []any) (int, error) {
		return writeResult(w, c.text, f(e.stash))
	}, result: reflect.TypeFor[R](), value: func(e *execution, _ *call, _ []any) any {
		return f(e.stash)
	}}}
}

// StashFunc1 makes a [Function] from `f`, which takes the stash and one
// argument from the template: ${Upper(name)}. The number in the name is the
// count of arguments in the template, without the stash. A literal argument
// is converted to the type `A` when the template is compiled: for an int64
// ${Stars(3)} passes int64(3), and ${Stars(3.5)} is a compile error. A value
// from the stash must already be an `A`. See [StashFunc0].
func StashFunc1[A, R any](f func(Stash, A) R) Function {
	return Function{&builtin{params: []param{paramOf[A]()}, run: func(e *execution, w io.Writer, c *call, args []any) (int, error) {
		return writeResult(w, c.text, f(e.stash, arg[A](c, args, 0)))
	}, result: reflect.TypeFor[R](), value: func(e *execution, c *call, args []any) any {
		return f(e.stash, arg[A](c, args, 0))
	}}}
}

// StashFunc2 makes a [Function] from `f`, which takes the stash and two
// arguments from the template: ${Selected(`currency`, `EUR`)}. See
// [StashFunc0].
func StashFunc2[A, B, R any](f func(Stash, A, B) R) Function {
	return Function{&builtin{params: []param{paramOf[A](), paramOf[B]()}, run: func(e *execution, w io.Writer, c *call, args []any) (int, error) {
		return writeResult(w, c.text, f(e.stash, arg[A](c, args, 0), arg[B](c, args, 1)))
	}, result: reflect.TypeFor[R](), value: func(e *execution, c *call, args []any) any {
		return f(e.stash, arg[A](c, args, 0), arg[B](c, args, 1))
	}}}
}

// writeResult writes the result `r` of a function of the user like
// [stavki.WriteValue], but without putting a string or a []byte in an `any`
// first: that would be an allocation for every call. Only a result of another
// type goes to stavki.WriteValue (a nil `any` writes nothing, an integer or a
// float is written; any other type panics).
func writeResult[R any](w io.Writer, tag string, r R) (int, error) {
	switch v := any(r).(type) {
	case string:
		return io.WriteString(w, v)
	case []byte:
		return w.Write(v)
	case TagFunc:
		return v(w, tag)
	}
	return stavki.WriteValue(w, tag, any(r))
}
