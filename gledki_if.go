package gledki

import "github.com/kberov/gledki/stavki"

// IfElse allows chunks of content to be written to the template
// conditionally. If cond is true, then is written, otherwise els is written.
// The choice is made once, when IfElse is called, so the returned [TagFunc]
// only writes the chosen value. The arguments are expected to be nil, []byte,
// string, an integer, a float or [TagFunc]. If there is no else part, use
// [If]. It calls [stavki.IfElse].
func IfElse(cond bool, then, els any) TagFunc {
	return stavki.IfElse(cond, then, els)
}

// If allows chunks of content to be written to the template conditionally. If
// accepts only one statement/value argument which it evaluates only if cond
// happens to be true. The argument stmt is expected to be a []byte, string, an
// integer, a float or [TagFunc]. It calls [stavki.If].
func If(cond bool, stmt any) TagFunc {
	return stavki.If(cond, stmt)
}

// Unless is the opposite of [If]: it writes stmt only if cond is false. A
// template cannot negate a condition (${If(!signedIn, `x`)} is a compile
// error), so it writes ${Unless(signedIn, `x`)} instead. It calls
// [stavki.Unless].
func Unless(cond bool, stmt any) TagFunc {
	return stavki.Unless(cond, stmt)
}
