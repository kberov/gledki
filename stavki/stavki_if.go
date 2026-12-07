package stavki

import (
	"fmt"
	"io"
)

// IfElse allows chunks of content to be written to the template
// conditionally. If cond is true, then is written, otherwise els is written.
// The choice is made once, when IfElse is called, so the returned [TagFunc]
// only writes the chosen value. The arguments are expected to be nil, []byte,
// string, an integer, a float or [TagFunc]. If there is no else part, use
// [If].
func IfElse(cond bool, then, els any) TagFunc {
	if cond {
		return value(then)
	}
	return value(els)
}

// If allows chunks of content to be written to the template conditionally. If
// accepts only one statement/value argument which it evaluates only if cond
// happens to be true. The argument stmt is expected to be a []byte, string, an
// integer, a float or [TagFunc].
func If(cond bool, stmt any) TagFunc {
	if cond {
		return value(stmt)
	}
	return noop
}

// Unless is the opposite of [If]: it writes stmt only if cond is false. In Go
// you would write If(!cond, stmt). Unless is here so that templates, which
// cannot negate a condition, and Go use the same names.
func Unless(cond bool, stmt any) TagFunc {
	if !cond {
		return value(stmt)
	}
	return noop
}

// Set writes v under key in the map s and returns a [TagFunc] that writes
// nothing. It panics when s is nil. Set(s, "key", v) is the same as
// s["key"] = v, but can be used where a [TagFunc] is expected.
func Set(s map[string]any, key string, v any) TagFunc {
	if s == nil {
		panic(fmt.Sprintf("Set(%q): the stash is nil", key))
	}
	s[key] = v
	return noop
}

// noop is a [TagFunc] which writes nothing. It is shared, so returning it
// costs no allocation.
var noop TagFunc = func(io.Writer, string) (int, error) { return 0, nil }

// value returns a [TagFunc] which writes v with [WriteValue]. For an empty v
// (nil, "" or an empty []byte) it returns [noop], so nothing is allocated and
// nothing is written. If v already is a [TagFunc], it is returned as it is.
func value(v any) TagFunc {
	switch t := v.(type) {
	case nil:
		return noop
	case TagFunc:
		return t
	case string:
		if t == `` {
			return noop
		}
	case []byte:
		if len(t) == 0 {
			return noop
		}
	}
	return func(w io.Writer, tag string) (int, error) {
		return WriteValue(w, tag, v)
	}
}
