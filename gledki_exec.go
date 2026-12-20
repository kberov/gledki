package gledki

import (
	"fmt"
	"io"

	"github.com/kberov/gledki/stavki"
)

// Exec takes the compiled template of the template file `path` (making it
// first, if needed – see [Gledki.Compile]) and executes its parsed template
// (its steps) with the values from `stash`. The compiled text is cut into
// steps only once, when the compiled template is made, so executing it only
// writes the output to `w`. String values are not copied,
// when `w` has a WriteString method: they are written with [io.WriteString].
//
// For a tag, whose key is not in `stash`, Exec runs the ready call of a
// builtin, if the tag is one (see Calls in the package documentation), or
// writes a field of a struct in `stash`, if the tag is a dotted name, such as
// ${user.FirstName} (see Dot notation there).
//
// Unlike [Gledki.Execute], Exec does not use, change or clear [Gledki.Stash].
// So one Gledki can be used by many goroutines at the same time (for example
// one per HTTP request), when each of them passes its own `stash`. Each must
// pass its own, also because the template may write `stash`: the builtin Set
// and the functions of the user (see [Func]) write in it, so one stash, shared
// by executions at the same time, is a data race. A [TagFunc] in `stash`,
// which needs other values while the template is executed, can take them from
// the same `stash`.
//
// A start delimiter without an end delimiter is written as it is (see
// [Gledki.Compile]).
//
// Exec panics, when:
//   - a value to write is not a []byte, a string, an integer, a float or a
//     [TagFunc] (see Values in the package documentation);
//   - [Gledki.IncludeLimit] is reached while compiling or by nested calls of
//     the builtin Exec;
//   - a condition of If, IfElse or Unless is not a bool;
//   - a path of Exec or a key of Set is not a string;
//   - an argument of a function of the user (see [Func]) has the wrong type;
//   - Set is called with a nil `stash`.
//
// `path` is the path of the template file in a root, for example
// partials/form; an absolute path or a path out of the roots is an error (see
// Roots in the package documentation).
//
// In v0.8.0 Exec becomes Execute: Execute will take the stash as an argument
// and Exec will be removed.
func (t *Gledki) Exec(w io.Writer, path string, stash Stash) (int64, error) {
	return t.exec(w, path, stash, nil)
}

// exec does the work of [Gledki.Exec]. `top` is the [topExecution], from which
// the builtin Exec executes the template (nil for Gledki.Exec itself).
// For every tag it writes the value from `stash`, when `stash` has the key
// (even with a nil value); otherwise it runs the ready call of a builtin, if
// the tag is one (see [call.run]); otherwise it writes the field of a struct,
// if the tag is a dotted name (see [field.write]); otherwise it writes
// nothing.
//
// It writes the piece of each step (see [step]) and then the value of its
// tag. The tag is looked for only in `stash`: its ready call or dotted name is
// in the step.
//
// The [execution] is made only when the first call of the template runs,
// because only calls need it, and it is always allocated in the heap. So a
// template with values only allocates nothing here.
func (t *Gledki) exec(w io.Writer, path string, stash Stash, top *topExecution) (int64, error) {
	compiledT, err := t.compile(path)
	if err != nil {
		return 0, err
	}
	var e *execution
	var nn int64
	last := len(compiledT.steps) - 1
	for i := range compiledT.steps {
		s := &compiledT.steps[i]
		n, err := w.Write(s.text)
		nn += int64(n)
		if err != nil || i == last {
			return nn, err
		}
		if v, ok := stash[s.tag]; ok {
			// The values, which fasttemplate also writes, are written here,
			// without calling [stavki.WriteValue], which is not inlined: so a
			// page with them does not do more than fasttemplate does.
			switch value := v.(type) {
			case string:
				n, err = io.WriteString(w, value)
			case []byte:
				n, err = w.Write(value)
			case TagFunc:
				n, err = value(w, s.tag)
			default:
				n, err = stavki.WriteValue(w, s.tag, v)
			}
		} else if s.call != nil {
			if e == nil {
				e = newExecution(t, stash, top)
			}
			n, err = runIn(path, s.call, e, w)
		} else if s.field != nil {
			n, err = s.field.write(w, stash)
		} else {
			n = 0
		}
		nn += int64(n)
		if err != nil {
			return nn, err
		}
	}
	return nn, nil
}

// runIn runs the call `c` of the template `path` in the execution `e`. A
// panic of the call gets the name of the template in front of its message,
// so a nested Exec shows the whole chain:
//
//	template "page": template "partials/form": If(u, `x`): argument 1 (u) is <nil>, not bool
//
// A panic with an error stays an error, which wraps it, so [errors.Is] and
// [errors.As] find it, when the panic is recovered; any other value becomes a
// string.
func runIn(path string, c *call, e *execution, w io.Writer) (int, error) {
	defer func() {
		if r := recover(); r != nil {
			if err, ok := r.(error); ok {
				panic(fmt.Errorf("template %q: %w", path, err))
			}
			panic(fmt.Sprintf("template %q: %v", path, r))
		}
	}()
	return c.run(e, w)
}
