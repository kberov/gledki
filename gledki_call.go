package gledki

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"reflect"
	"strings"

	"github.com/kberov/gledki/stavki"
)

// argKind is the kind of an [argument] of a [call].
type argKind int

const (
	argKey      argKind = iota // a stash key: text is the key
	argLiteral                 // a literal: text is as it is written
	argCall                    // a nested call: call is set
	argField                   // a dotted name: text is as in field, which is set
	argNow                     // a nested call, which runs at once: call is set
	argDeferred                // for a Deferred parameter: a call, a key or a field
)

// argument is one argument of a [call], as it is written in the template.
type argument struct {
	kind argKind
	text string
	// value is the value of a literal, already converted to the type of its
	// parameter (see [literal.convert]) and put in an `any` when the template
	// is compiled. So a call does not convert or allocate for it every time.
	value any
	call  *call
	field *field
	// to is the type of the parameter, when the result of a call of kind
	// argNow must be converted to it: the result is assignable to it, but is
	// not of the same type, so [arg] would not accept it (see [nestedKind]).
	to reflect.Type
}

// call is a ready call of a [builtin], parsed from a tag content, for
// example ${IfElse(u, `/a.svg`, `/b.svg`)}.
type call struct {
	text string // the tag content, for messages
	name string
	fn   *builtin
	args []argument
}

// builtin is a function, which can be called from a template. A call of it has
// one argument for each of its params.
//
// Why result and value: a nested call runs at once, as f(g()) in Go, and value
// gives its result, which must fit the parameter of the outer call (result is
// checked when the template is compiled). Only in a part of If, IfElse or
// Unless and in the value of Set the outer call gets a [TagFunc], which runs
// the nested call with run, when it is written (see [nestedKind]).
type builtin struct {
	params []param
	run    func(e *execution, w io.Writer, c *call, args []any) (int, error)
	// result is the type of the result. It is nil for If, IfElse, Unless,
	// Exec and Set: they write and have no value.
	result reflect.Type
	// value returns the result as an any. It is nil, when result is nil.
	value func(e *execution, c *call, args []any) any
}

// execution is what the calls in one executed template need: the [Gledki],
// the stash and the part, which is common for all nested templates (top).
// There is one for every executed template with calls – the one, which the
// program executes, and each one executed with the builtin Exec. A template
// with values only needs none, so it has none (see [Gledki.exec]).
//
// An execution is always in the heap, because the [TagFunc] of a nested call
// keeps a pointer to it (see [call.tagFunc]) and may outlive the template, for
// example in the stash, put there by Set. So every field here is paid for by
// every nested template with calls. That is why only what may differ between
// the templates of one [Gledki.Exec] is here, and what is common for them is
// in [topExecution], where it is paid for once.
type execution struct {
	t     *Gledki
	stash Stash
	top   *topExecution
}

// topExecution is the execution of the template, which the program executes
// with [Gledki.Exec], together with the state, which it shares with the
// templates, executed from it with the builtin Exec. They all point to it with
// [execution.top]; the top execution itself also does, so a call finds the
// shared state in the same way wherever it runs, without asking whether it is
// nested.
//
// Why a type of its own, when all this could be fields of [execution]:
//
//   - depth and args must be shared. The limit of the nested Exec calls must
//     count all of them together, and all calls must use one slice for their
//     arguments. So only one depth and one args are used in one Gledki.Exec.
//   - As fields of execution they were in every nested execution too, but
//     nobody used them there. On a 64-bit machine they made it 56 bytes
//     instead of 24, and Go allocates 64 bytes for 56. A page with five parts
//     paid for that five times.
//   - With two types the compiler keeps the rule, which only a comment kept
//     before ("only the depth of top is used"): an execution has no depth and
//     no args, so a call cannot use the wrong ones by mistake.
//
// Why execution is embedded and first is an array, not a slice made later:
// so the execution, the shared state and the places for the arguments are one
// value, and one allocation is enough for all of them. With args made when
// first needed, it would be a second allocation. On a 64-bit machine the value
// is 184 bytes, and Go allocates 192 for it: as much as the 64 for the old
// execution and the 128 for its args together. Only a page, all calls of which
// have no arguments (${Today()}), pays for places it does not use.
//
// It is made by [newExecution] with the first call, which runs in the template
// executed by the program. A nested template always finds it ready, because
// only a call can execute a nested template.
type topExecution struct {
	execution
	// depth is how many calls of the builtin Exec are running now. It counts
	// the calls, which really run, not where they were written, because a
	// nested call can be kept with Set and run later, from inside another
	// template.
	depth int
	// args is the slice, which the calls take the values of their arguments
	// from. It works as a stack: a call appends its values, runs and cuts them
	// off again, so a nested call, which runs meanwhile, takes the places
	// after them. It starts in first; only when more places are needed at the
	// same time does append move it to a new, larger array.
	args []any
	// first are the first places of args.
	first [argsCap]any
}

// argsCap is the first capacity of [topExecution.args]: enough for a call with
// three arguments and two levels of nested calls, so it rarely grows.
const argsCap = 8

// newExecution returns a new execution of a template with `t` and `stash`.
// `top` is the [topExecution], from which the template is executed with the
// builtin Exec. It is nil for the template, which the program executes with
// [Gledki.Exec]: then a new topExecution is made, and the execution in it is
// returned.
func newExecution(t *Gledki, stash Stash, top *topExecution) *execution {
	if top != nil {
		return &execution{t: t, stash: stash, top: top}
	}
	top = &topExecution{t: t, stash: stash}
	top.top = top
	top.args = top.first[:0]
	return &top.execution
}

// builtins are the functions, which can be called from a template, by name.
var builtins map[string]*builtin

func init() {
	builtins = map[string]*builtin{
		"If":     {params: []param{paramOf[bool](), writtenParam}, run: runIf},
		"IfElse": {params: []param{paramOf[bool](), writtenParam, writtenParam}, run: runIfElse},
		"Unless": {params: []param{paramOf[bool](), writtenParam}, run: runUnless},
		"Exec":   {params: []param{paramOf[string]()}, run: runExec},
		"Set":    setBuiltin(),
		"Each":   StashFunc2(Each).b,
		"Get":    getBuiltin(),
	}
}

// setBuiltin returns the builtin Set. It is made by [StashFunc2], but has no
// value: it writes to the stash, and its TagFunc writes nothing. Its second
// parameter keeps a call, as x := func() T { … } in Go keeps a closure.
func setBuiltin() *builtin {
	b := StashFunc2(Set).b
	b.result, b.value = nil, nil
	b.params[1].kept = true
	return b
}

// runIf is the builtin If: it works like [If], but writes the chosen argument
// at once, so no [TagFunc] is made for it (an allocation less for every call).
// The condition must be a bool. The same is true for [runIfElse] and
// [runUnless].
func runIf(_ *execution, w io.Writer, c *call, args []any) (int, error) {
	if !arg[bool](c, args, 0) {
		return 0, nil
	}
	return stavki.WriteValue(w, c.text, args[1])
}

// runIfElse is the builtin IfElse: it works like [IfElse]. See [runIf].
func runIfElse(_ *execution, w io.Writer, c *call, args []any) (int, error) {
	if arg[bool](c, args, 0) {
		return stavki.WriteValue(w, c.text, args[1])
	}
	return stavki.WriteValue(w, c.text, args[2])
}

// runUnless is the builtin Unless: it works like [Unless]. See [runIf].
func runUnless(_ *execution, w io.Writer, c *call, args []any) (int, error) {
	if arg[bool](c, args, 0) {
		return 0, nil
	}
	return stavki.WriteValue(w, c.text, args[1])
}

// Set writes v under key in the stash s and returns a [TagFunc] that writes
// nothing. It panics when s is nil. In Go, gledki.Set(stash, "key", v) is the
// same as stash["key"] = v. In a template it is the builtin Set:
// ${Set(`key`, value)}; the tags after it and the templates executed with Exec
// after it see the value, and a call as the value is kept (see How a call runs
// in the package documentation). It calls [stavki.Set].
func Set(s Stash, key string, v any) TagFunc {
	return stavki.Set(s, key, v)
}

// SetDeep flattens the tree `v`, for example parsed from JSON or YAML, into
// the stash `s` under `key`: every node and leaf gets a key with its whole
// path, so ${app.spec.namePrefix} and ${app.spec.ports.0} are ordinary
// placeholders, and a list of maps is ready for Each (see Deep data in the
// package documentation). It is only for Go: in a template it is an unknown
// function. It calls [stavki.SetDeep].
func SetDeep(s Stash, key string, v any) {
	stavki.SetDeep(s, key, v)
}

// run runs the call `c` in the execution `e` and writes its output to `w`.
// The arguments get their values first:
//   - a stash key: the value from the stash (nil, when the stash has no such
//     key);
//   - a literal: its value, ready in [argument.value];
//   - a dotted name: the value of its field (see [field.value]);
//   - a nested call of kind argNow: its result (see [argument.nowValue]);
//   - a nested call, a stash key or a dotted name for a [Deferred]
//     parameter: a Deferred, which runs the call every time it is called
//     (see [argument.deferred]);
//   - any other nested call: a [TagFunc], which runs it only when it is
//     written.
//
// The values are put on [topExecution.args] and are cut off, when the call
// returns. When it panics, they stay there, but then the execution does not go
// on: [runIn] panics again.
//
// Why the loop is here and not in a function of its own, shared with
// [call.value]: such a function is too complex to be inlined, and the extra
// calls made the pages with calls slower (IfElse by 9%).
func (c *call) run(e *execution, w io.Writer) (int, error) {
	if len(c.args) == 0 {
		return c.fn.run(e, w, c, nil)
	}
	top := e.top
	start := len(top.args)
	for i := range c.args {
		a := &c.args[i]
		var v any
		switch a.kind {
		case argKey:
			v = keyValue(e.stash, a.text)
		case argLiteral:
			v = a.value
		case argCall:
			v = a.call.tagFunc(e)
		case argField:
			v = a.field.value(e.stash)
		case argNow:
			v = a.nowValue(e)
		case argDeferred:
			v = a.deferred(e, c, i)
		}
		top.args = append(top.args, v)
	}
	end := len(top.args)
	// The capacity is cut, so the function cannot append over the places of
	// the nested calls.
	n, err := c.fn.run(e, w, c, top.args[start:end:end])
	// Nested calls have cut their values off already, so top.args has the
	// length end again (maybe in a new, larger array).
	clear(top.args[start:end])
	top.args = top.args[:start]
	return n, err
}

// keyValue returns the value of `key` in `stash` (see also [withTag]).
func keyValue(stash Stash, key string) any { return withTag(stash[key], key) }

// withTag returns the argument value `v`. A [TagFunc] is wrapped, so that it
// is called with `tag` – its stash key or its dotted name – as when it is
// the value of a placeholder, and not with the text of the call it is passed
// to. Any other value is returned as it is.
func withTag(v any, tag string) any {
	if tf, ok := v.(TagFunc); ok {
		return TagFunc(func(w io.Writer, _ string) (int, error) { return tf(w, tag) })
	}
	return v
}

// tagFunc returns a [TagFunc], which runs the call `c` in the execution `e`.
func (c *call) tagFunc(e *execution) TagFunc {
	return func(w io.Writer, _ string) (int, error) {
		return c.run(e, w)
	}
}

// arg returns the argument `i` of the call `c` from its values `args` as a
// `T`. A nil value is returned as the zero `T`, when `T` is an interface type
// (`any`), so a missing stash key reaches such a parameter as nil. An empty
// []any is no items for a []Stash parameter (see [noItems]). Any other
// value, which is not a `T`, panics with the call and the argument: a missing
// bool silently taken as false would hide a typo in the template.
func arg[T any](c *call, args []any, i int) T {
	v, ok := args[i].(T)
	if !ok && (args[i] != nil || any(v) != nil) {
		if noItems(args[i], v) {
			return v
		}
		panic(fmt.Sprintf("%s: argument %d (%s) is %T, not %T", c.text, i+1, c.args[i].text, args[i], v))
	}
	return v
}

// noItems reports whether the argument `a` is an empty []any and the
// parameter, whose zero value is `zero`, is a []Stash. Such an argument fits:
// it is no items.
//
// Why it exists: [stavki.SetDeep] cannot know, whether an empty list from
// JSON or YAML is a list of maps for Each or a list of leaves for a function,
// so it leaves it a []any. It is checked only when the argument does not fit,
// so a fitting argument costs nothing more.
func noItems(a, zero any) bool {
	list, isList := a.([]any)
	_, isItems := zero.([]Stash)
	return isList && len(list) == 0 && isItems
}

// errUnknownFunc is wrapped by the error of [parseCall] for a call of a
// function, which is not a builtin.
var errUnknownFunc = errors.New("unknown function")

// parseCall parses the tag content `content` with [parser.ParseExpr]. It
// returns:
//   - nil, nil, when `content` is not a call (for example `title` or `a b`);
//   - nil and an error wrapping [errUnknownFunc] for a call of a function,
//     which is not a builtin;
//   - nil and an error for a wrong call of a builtin, also for an
//     expression, which is not a call, but contains one (see [builtinInside]);
//   - the ready call otherwise.
func parseCall(content string) (*call, error) {
	expr, err := parser.ParseExpr(content)
	if err != nil {
		if startsWithBuiltin(content) {
			return nil, fmt.Errorf("cannot parse %q: %v", content, err)
		}
		return nil, nil
	}
	ce, ok := expr.(*ast.CallExpr)
	if !ok {
		return nil, builtinInside(content, expr)
	}
	return parseCallExpr(content, ce)
}

// builtinInside returns an error, when the expression `expr`, which is not a
// call, contains a call of a builtin, for example (If(a, `x`)) or
// If(a, `x`).Y: it would stay a placeholder, which writes nothing. Other
// expressions (also with calls of other functions, as in JavaScript) are not
// for gledki, so they are no error.
func builtinInside(content string, expr ast.Expr) error {
	var err error
	ast.Inspect(expr, func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok || err != nil {
			return err == nil
		}
		if ident, ok := ce.Fun.(*ast.Ident); ok && builtins[ident.Name] != nil {
			err = fmt.Errorf("%s: a call of a builtin must be the whole tag content", source(content, expr))
		}
		return err == nil
	})
	return err
}

// startsWithBuiltin tells whether `content` starts with the name of a builtin
// followed by "(".
func startsWithBuiltin(content string) bool {
	name, _, found := strings.Cut(content, "(")
	_, known := builtins[strings.TrimSpace(name)]
	return found && known
}

// parseCallExpr makes a call from the call expression `ce` in `content`.
func parseCallExpr(content string, ce *ast.CallExpr) (*call, error) {
	ident, ok := ce.Fun.(*ast.Ident)
	if !ok || builtins[ident.Name] == nil {
		return nil, fmt.Errorf("%w %s", errUnknownFunc, source(content, ce.Fun))
	}
	fn := builtins[ident.Name]
	if ce.Ellipsis.IsValid() {
		return nil, notAllowed(content, ce)
	}
	if len(ce.Args) != len(fn.params) {
		return nil, fmt.Errorf("%s takes %d arguments, got %d", ident.Name, len(fn.params), len(ce.Args))
	}
	c := &call{text: source(content, ce), name: ident.Name, fn: fn, args: make([]argument, len(ce.Args))}
	for i, a := range ce.Args {
		arg, err := parseArgument(content, a, c, i)
		if err != nil {
			return nil, err
		}
		// The function must get a Deferred: a call, a key or a field of
		// another kind would reach it as a TagFunc or as a value.
		if fn.params[i].typ == deferredType {
			arg.kind = argDeferred
		}
		c.args[i] = arg
	}
	return c, nil
}

// parseArgument makes the argument `i` (from 0) of the call `c` from the
// expression `expr` in `content`. Literals come first, because true, false and
// nil are names, as the stash keys are.
func parseArgument(content string, expr ast.Expr, c *call, i int) (argument, error) {
	if a, ok, err := literalArgument(content, expr, c, i); ok {
		return a, err
	}
	switch e := expr.(type) {
	case *ast.Ident:
		return argument{kind: argKey, text: e.Name}, nil
	case *ast.CallExpr:
		return callArgument(content, e, c, i)
	case *ast.SelectorExpr:
		return fieldArgument(content, e)
	default:
		return argument{}, notAllowed(content, e)
	}
}

// literalArgument makes the argument `i` of the call `c` from a literal and
// converts it for its parameter. `ok` is false, when `expr` is not a literal
// (see [parseLiteral]). An error names the call and the argument. The error of
// a nested call does not come from here, so it names only the nested call.
func literalArgument(content string, expr ast.Expr, c *call, i int) (a argument, ok bool, err error) {
	lit, ok, err := parseLiteral(content, expr)
	if !ok {
		return argument{}, false, nil
	}
	var value any
	if err == nil && c.fn.params[i].typ == deferredType {
		err = fmt.Errorf("Deferred takes only a call, not the literal %s", lit.text)
	}
	if err == nil {
		value, err = lit.convert(c.fn.params[i])
	}
	if err != nil {
		return argument{}, true, fmt.Errorf("%s: argument %d: %w", c.text, i+1, err)
	}
	return argument{kind: argLiteral, text: lit.text, value: value}, true, nil
}

// callArgument makes the argument `i` of the call `outer` from a nested call
// of a builtin. Its kind is decided by [nestedKind]. Its text is the text of
// the nested call, so a message names it.
func callArgument(content string, ce *ast.CallExpr, outer *call, i int) (argument, error) {
	c, err := parseCallExpr(content, ce)
	if err != nil {
		return argument{}, err
	}
	kind, to, err := nestedKind(outer, i, c)
	if err != nil {
		return argument{}, err
	}
	return argument{kind: kind, text: c.text, call: c, to: to}, nil
}

// fieldArgument makes an argument from a dotted name (see [newField]). A name
// with more dots (a.b.c) is a stash key with the whole path (see
// [dottedName]). true, false or nil before the first dot is an error of its
// own.
func fieldArgument(content string, e *ast.SelectorExpr) (argument, error) {
	first := e.X
	for sel, ok := first.(*ast.SelectorExpr); ok; sel, ok = first.(*ast.SelectorExpr) {
		first = sel.X
	}
	if x, ok := first.(*ast.Ident); ok {
		if _, isLiteral := nameValue(x.Name); isLiteral {
			return argument{}, fmt.Errorf("%s is a literal and has no fields: %s", x.Name, source(content, e))
		}
	}
	if _, ok := e.X.(*ast.SelectorExpr); ok {
		name, ok := dottedName(e)
		if !ok {
			return argument{}, notAllowed(content, e)
		}
		return argument{kind: argKey, text: name}, nil
	}
	f := newField(e)
	if f == nil {
		return argument{}, notAllowed(content, e)
	}
	return argument{kind: argField, text: f.text, field: f}, nil
}

// notAllowed returns the error for an expression, which is not allowed in a
// call: anything else than stash keys, dotted names (see [field]), literals
// (see [parseLiteral]) and calls.
// For a negation (!a) it tells what to write instead.
func notAllowed(content string, n ast.Node) error {
	if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.NOT {
		x := source(content, u.X)
		return fmt.Errorf("%s is not allowed in a call; write Unless(%s, …) instead of If(!%s, …), IfElse(%s, <b>, <a>) instead of IfElse(!%s, <a>, <b>)",
			source(content, n), x, x, x, x)
	}
	return fmt.Errorf("%s is not allowed in a call; only stash keys, fields, strings, numbers, true, false, nil and calls are",
		source(content, n))
}

// source returns the text of the node `n` in `content`, as it is written.
func source(content string, n ast.Node) string {
	return content[n.Pos()-1 : n.End()-1]
}

// runExec runs [Gledki.Exec] called from a template: ${Exec(`path/file`)} or
// ${Exec(key)}. The template file is executed with the same stash, one Exec
// call deeper. The path must be a string; the running nested Exec calls are
// limited by [Gledki.IncludeLimit], so a cycle panics instead of never ending,
// also when it goes through a value kept with Set.
func runExec(e *execution, w io.Writer, c *call, args []any) (int, error) {
	path := arg[string](c, args, 0)
	top := e.top
	if top.depth+1 > e.t.IncludeLimit {
		e.t.Logger.Panicf("Limit of %d nested Exec calls reached while trying to execute %s",
			e.t.IncludeLimit, path)
	}
	top.depth++
	defer func() { top.depth-- }()
	n, err := e.t.exec(w, path, e.stash, top)
	return int(n), err
}
