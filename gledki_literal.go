package gledki

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"math"
	"reflect"
	"strconv"

	"github.com/kberov/gledki/stavki"
)

// param is a parameter of a [builtin], as [parseCall] needs it to convert a
// literal argument.
//
// Why the type is kept: in a template 3 has no type, as a constant in Go, but
// a function takes exactly an int, an int64, a float64 and so on. The adapters
// ([StashFunc1] and [StashFunc2]) know this type, so a literal is converted to
// it once, when the template is compiled. The execution gets a ready value and
// [arg] only checks its type, as for a value from the stash.
//
// Why written is not told by the type: If, IfElse and Unless take any value
// for the parts, which they write, but Set and the functions of the user may
// also have a parameter of type any. They do not have to write it: after
// ${Set(`show`, true)} the value is the condition of an If.
type param struct {
	typ reflect.Type
	// written is true, when the builtin writes the argument as it is.
	written bool
	// kept is true, when the builtin keeps the argument: the value of Set. A
	// call passed to it is kept, not run, as a closure in Go (see
	// [nestedKind]).
	kept bool
}

// paramOf returns a parameter of type `T`. It is written only when `T` is
// [Deferred]: then a nested call passed to it waits, as a part of If does.
func paramOf[T any]() param {
	t := reflect.TypeFor[T]()
	return param{typ: t, written: t == deferredType}
}

// writtenParam is a parameter for a part, which the builtin writes.
var writtenParam = param{typ: reflect.TypeFor[any](), written: true}

// literal is a literal argument of a call, before it gets the type of its
// parameter (see [literal.convert]).
type literal struct {
	text string // as it is written in the template, for messages
	// value is the value as in Go: an exact number, a bool or a string
	// without a type. It is nil for the literal nil.
	value constant.Value
}

// parseLiteral makes a literal from the expression `expr` in `content`: a
// string, an integer or a float, also with one minus right before it, or one
// of the names true, false and nil. `ok` is false, when `expr` is anything
// else. For a literal, which cannot be read, for example a number with a huge
// exponent, `ok` is true and it returns an error.
func parseLiteral(content string, expr ast.Expr) (lit literal, ok bool, err error) {
	lit.text = source(content, expr)
	switch e := expr.(type) {
	case *ast.Ident:
		lit.value, ok = nameValue(e.Name)
	case *ast.BasicLit:
		lit.value, ok, err = basicValue(e)
	case *ast.UnaryExpr:
		lit.value, ok, err = negativeValue(e)
	}
	return lit, ok, err
}

// nameValue returns the value of the name true, false or nil. `ok` is false
// for any other name: it is a stash key.
func nameValue(name string) (v constant.Value, ok bool) {
	switch name {
	case "true", "false":
		return constant.MakeBool(name == "true"), true
	case "nil":
		return nil, true
	}
	return nil, false
}

// basicValue returns the value of a string or a number. `ok` is false for a
// character and an imaginary number.
func basicValue(lit *ast.BasicLit) (v constant.Value, ok bool, err error) {
	switch lit.Kind {
	case token.STRING:
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, true, fmt.Errorf("cannot unquote %s: %v", lit.Value, err)
		}
		return constant.MakeString(text), true, nil
	case token.INT, token.FLOAT:
		v = constant.MakeFromLiteral(lit.Value, lit.Kind, 0)
		if v.Kind() == constant.Unknown {
			return nil, true, fmt.Errorf("cannot read %s", lit.Value)
		}
		return v, true, nil
	}
	return nil, false, nil
}

// negativeValue returns the value of a number with a minus right before it.
// `ok` is false for any other unary expression.
func negativeValue(e *ast.UnaryExpr) (v constant.Value, ok bool, err error) {
	lit, isBasic := e.X.(*ast.BasicLit)
	if e.Op != token.SUB || !isBasic || lit.Kind == token.STRING {
		return nil, false, nil
	}
	v, ok, err = basicValue(lit)
	if !ok || err != nil {
		return nil, ok, err
	}
	return constant.UnaryOp(token.SUB, v, 0), true, nil
}

// convert returns the value of the literal for the parameter `p`, as Go
// converts a constant without a type. [arg] expects exactly this type at
// execution. It returns an error, when the literal does not fit. It is called
// only when a template is compiled.
func (l literal) convert(p param) (any, error) {
	switch {
	case p.written:
		return l.toWritten()
	case l.value == nil:
		return l.toNil(p.typ)
	case p.typ.Kind() == reflect.Interface:
		return l.toInterface(p.typ)
	default:
		return l.to(p.typ)
	}
}

// toWritten returns the value for a part, which the builtin writes. A number
// becomes the text, which [stavki.WriteValue] would write, so the execution
// writes a ready string. A bool cannot be written.
func (l literal) toWritten() (any, error) {
	if l.value == nil {
		return nil, nil
	}
	if l.value.Kind() == constant.Bool {
		return nil, fmt.Errorf("%s cannot be written; write `%s`", l.text, l.text)
	}
	v, err := l.to(l.defaultType())
	if err != nil {
		return nil, err
	}
	if text, ok := stavki.FormatNumber(v); ok {
		return text, nil
	}
	return v, nil
}

// toNil returns the value of nil for the type `typ`. For an interface type it
// is nil without a type, as for a missing stash key (see [arg]).
func (l literal) toNil(typ reflect.Type) (any, error) {
	switch typ.Kind() {
	case reflect.Interface:
		return nil, nil
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return reflect.Zero(typ).Interface(), nil
	}
	return nil, l.doesNotFit(typ)
}

// toInterface returns the value with its default type for the interface type
// `typ`, which the default type must implement. Every type implements any.
func (l literal) toInterface(typ reflect.Type) (any, error) {
	def := l.defaultType()
	if !def.Implements(typ) {
		return nil, l.doesNotFit(typ)
	}
	return l.to(def)
}

// defaultType returns the type, which the literal has, when the parameter
// does not tell it, as in Go.
func (l literal) defaultType() reflect.Type {
	switch l.value.Kind() {
	case constant.Bool:
		return reflect.TypeFor[bool]()
	case constant.String:
		return reflect.TypeFor[string]()
	case constant.Int:
		return reflect.TypeFor[int]()
	default:
		return reflect.TypeFor[float64]()
	}
}

// to returns the value as a `typ`, which is not an interface type.
func (l literal) to(typ reflect.Type) (any, error) {
	v := reflect.New(typ).Elem()
	if !setConstant(v, l.value) {
		return nil, l.doesNotFit(typ)
	}
	return v.Interface(), nil
}

// doesNotFit returns the error for a literal, which does not fit `typ`.
func (l literal) doesNotFit(typ reflect.Type) error {
	return fmt.Errorf("%s does not fit %s", l.text, typ)
}

// setConstant sets `v` to the constant `c` and tells whether it fits. It looks
// at the kind of `v`, so it also works for named types. A uintptr and a
// complex number are never set.
func setConstant(v reflect.Value, c constant.Value) bool {
	switch {
	case v.Kind() == reflect.Bool && c.Kind() == constant.Bool:
		v.SetBool(constant.BoolVal(c))
		return true
	case v.Kind() == reflect.String && c.Kind() == constant.String:
		v.SetString(constant.StringVal(c))
		return true
	case c.Kind() != constant.Int && c.Kind() != constant.Float:
		return false
	case v.CanInt():
		return setInt(v, c)
	case v.CanUint() && v.Kind() != reflect.Uintptr:
		return setUint(v, c)
	case v.CanFloat():
		return setFloat(v, c)
	}
	return false
}

// setInt is [setConstant] for a signed integer type and a number. The number
// must be whole (3.0 is) and in the range of the type.
func setInt(v reflect.Value, c constant.Value) bool {
	c = constant.ToInt(c)
	if c.Kind() != constant.Int {
		return false
	}
	n, exact := constant.Int64Val(c)
	if !exact || v.OverflowInt(n) {
		return false
	}
	v.SetInt(n)
	return true
}

// setUint is [setInt] for an unsigned integer type.
func setUint(v reflect.Value, c constant.Value) bool {
	c = constant.ToInt(c)
	if c.Kind() != constant.Int {
		return false
	}
	n, exact := constant.Uint64Val(c)
	if !exact || v.OverflowUint(n) {
		return false
	}
	v.SetUint(n)
	return true
}

// setFloat is [setConstant] for a float type and a number. The number may be
// rounded, but must be in the range of the type. For a float32 it is rounded
// once, directly from the exact number, and not first to a float64.
func setFloat(v reflect.Value, c constant.Value) bool {
	var f float64
	if v.Kind() == reflect.Float32 {
		f32, _ := constant.Float32Val(c)
		f = float64(f32)
	} else {
		f, _ = constant.Float64Val(c)
	}
	if math.IsInf(f, 0) {
		return false
	}
	v.SetFloat(f)
	return true
}
