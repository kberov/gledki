package gledki

import (
	"go/ast"
	"go/parser"
	"io"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/kberov/gledki/stavki"
)

// field is a dotted name, for example user.FirstName: the field FirstName of
// the struct under the stash key `user`.
//
// Why a type of its own: the name is split once, when the template is
// compiled, and the place of the field is found once for a type. So the
// execution has only to read the field. A field is shared by all executions
// of its template, so it is always used through a pointer and never copied.
// A tag writes it with [field.write]; an argument of a call takes its value
// with [field.value].
type field struct {
	text string // the whole name without spaces: key + "." + name
	key  string // the stash key
	name string // the name of the field of the struct
	// place is where the field is in the last type, which was under the key.
	place atomic.Pointer[place]
}

// place is where a [field] is in a struct type, and how a tag writes it.
//
// Why a type of its own: the struct type and what is found for it must be read
// and changed together, because many goroutines execute one template. A place
// is never changed after it is stored in [field.place]; another one replaces
// it.
type place struct {
	typ reflect.Type
	// index is as in [reflect.StructField]. It is nil, when the type has no
	// such exported field, so that this is remembered too.
	index []int
	// write writes the field. It is nil, when index is nil.
	write fieldWriter
}

// fieldWriter writes the value `v` of the field `tag` to `w`.
//
// Why it exists: the type of a field is known as soon as its place is found.
// So the way to write it is chosen only then (see [writerOf]), and not each
// time it is written.
type fieldWriter func(w io.Writer, tag string, v reflect.Value) (int, error)

// parseField makes a field from the tag content `content`. It returns nil,
// when Go does not read it as a name, a dot and a name. Only a content with a
// dot is parsed.
func parseField(content string) *field {
	if !strings.Contains(content, ".") {
		return nil
	}
	expr, err := parser.ParseExpr(content)
	if err != nil {
		return nil
	}
	return newField(expr)
}

// newField makes a field from the expression `expr`. It returns nil, when the
// expression is not a name, a dot and a name. The text of the field is made
// from the two names, so it has no spaces, new lines and comments around the
// dot.
func newField(expr ast.Expr) *field {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	key, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil
	}
	return &field{text: key.Name + "." + sel.Sel.Name, key: key.Name, name: sel.Sel.Name}
}

// dottedName returns the name `a.b.c` of the expression `expr`, when it is
// only names joined with dots, without the spaces, new lines and comments
// around the dots. ok is false for anything else.
//
// Why it exists: a name with more than one dot is not a field, but a stash key
// with the whole path, as [stavki.SetDeep] makes it. It must be written the
// same way in a tag and in an argument, so the spaces are removed as for a
// field.
func dottedName(expr ast.Expr) (name string, ok bool) {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name, true
	case *ast.SelectorExpr:
		x, ok := dottedName(e.X)
		if !ok {
			return "", false
		}
		return x + "." + e.Sel.Name, true
	}
	return "", false
}

// deepName returns the tag content `content` as a name with more than one
// dot, without spaces (see [dottedName]). ok is false for any other content.
func deepName(content string) (string, bool) {
	if strings.Count(content, ".") < 2 {
		return "", false
	}
	expr, err := parser.ParseExpr(content)
	if err != nil {
		return "", false
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if _, ok := sel.X.(*ast.SelectorExpr); !ok {
		return "", false
	}
	return dottedName(expr)
}

// find returns the field from `stash` and its place. The place is nil, when
// there is no value: the stash has no struct or pointer to a struct under the
// key (also when the pointer is nil), the struct has no such exported field,
// or the field comes from an embedded struct through a nil pointer. It does
// not look for the whole name in the stash.
func (f *field) find(stash Stash) (reflect.Value, *place) {
	v := reflect.ValueOf(stash[f.key])
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return reflect.Value{}, nil
	}
	p := f.placeIn(v.Type())
	if p.index == nil {
		return reflect.Value{}, nil
	}
	v, err := v.FieldByIndexErr(p.index)
	if err != nil {
		return reflect.Value{}, nil
	}
	return v, p
}

// placeIn returns the place of the field in the struct type `typ`, also when
// the type has no such exported field (see [place.index]). It looks for the
// field by name, which is slow, only when the type is not the last one. So
// when two types take turns under one key, each execution pays for it.
//
// Two goroutines may look for the same place at the same time and both store
// it. This is harmless: the places say the same, and each goroutine uses the
// one it found itself.
//
// The methods of the type are not looked for, so a method does not hide a
// field, as it does in Go. With Method and MethodByName of [reflect.Type] the
// linker would keep more methods in every program, which uses Gledki.
func (f *field) placeIn(typ reflect.Type) *place {
	if p := f.place.Load(); p != nil && p.typ == typ {
		return p
	}
	p := &place{typ: typ}
	if sf, ok := typ.FieldByName(f.name); ok && sf.IsExported() {
		p.index, p.write = sf.Index, writerOf(sf.Type)
	}
	f.place.Store(p)
	return p
}

// write writes the field from `stash` to `w` in the way, which is remembered
// in its place. When there is no value, it writes nothing.
func (f *field) write(w io.Writer, stash Stash) (int, error) {
	v, p := f.find(stash)
	if p == nil {
		return 0, nil
	}
	return p.write(w, f.text, v)
}

// writerOf returns how to write a field of the type `typ`. The output is the
// same as of [stavki.WriteValue], but a string, a []byte and a number are not
// put in an `any` first: from a pointer to a struct that would be an
// allocation every time (see also [writeResult]).
//
// The types are compared, not their kinds, so a named type, such as
// `type Cents int64`, is left to stavki.WriteValue, which panics. So are all
// other types. The value of a field of type any is known only when it is written.
func writerOf(typ reflect.Type) fieldWriter {
	switch typ {
	case reflect.TypeFor[string]():
		return writeStringField
	case reflect.TypeFor[[]byte]():
		return writeBytesField
	case reflect.TypeFor[int](), reflect.TypeFor[int8](), reflect.TypeFor[int16](),
		reflect.TypeFor[int32](), reflect.TypeFor[int64]():
		return writeIntField
	case reflect.TypeFor[uint](), reflect.TypeFor[uint8](), reflect.TypeFor[uint16](),
		reflect.TypeFor[uint32](), reflect.TypeFor[uint64]():
		return writeUintField
	case reflect.TypeFor[float32](), reflect.TypeFor[float64]():
		return writeFloatField
	}
	return writeOtherField
}

// writeStringField is the [fieldWriter] for a string.
func writeStringField(w io.Writer, _ string, v reflect.Value) (int, error) {
	return io.WriteString(w, v.String())
}

// writeBytesField is the [fieldWriter] for a []byte.
func writeBytesField(w io.Writer, _ string, v reflect.Value) (int, error) {
	return w.Write(v.Bytes())
}

// writeIntField is the [fieldWriter] for the signed integers. It, and those
// for the other numbers, must write the same text as [stavki.FormatNumber].
func writeIntField(w io.Writer, _ string, v reflect.Value) (int, error) {
	return io.WriteString(w, strconv.FormatInt(v.Int(), 10))
}

// writeUintField is the [fieldWriter] for the unsigned integers.
func writeUintField(w io.Writer, _ string, v reflect.Value) (int, error) {
	return io.WriteString(w, strconv.FormatUint(v.Uint(), 10))
}

// writeFloatField is the [fieldWriter] for float32 and float64. The size
// matters: 0.1 as a float32 would be 0.10000000149011612 as a float64.
func writeFloatField(w io.Writer, _ string, v reflect.Value) (int, error) {
	return io.WriteString(w, strconv.FormatFloat(v.Float(), 'f', -1, v.Type().Bits()))
}

// writeOtherField is the [fieldWriter] for all other types. [stavki.WriteValue]
// writes the value or panics.
func writeOtherField(w io.Writer, tag string, v reflect.Value) (int, error) {
	return stavki.WriteValue(w, tag, v.Interface())
}

// boolType is the type of the fields, which [field.value] returns directly.
var boolType = reflect.TypeFor[bool]()

// value returns the value of the dotted name in `stash` for an argument of a
// call. As for a tag, a stash key with the whole name comes first, also with a
// nil value. Otherwise it is the field with its own type, and for a field of
// an interface type the value in it. When there is no value, it is nil, as for
// a missing key. A [TagFunc] gets the whole name as its tag (see [withTag]).
//
// The arguments of all calls are in one []any. From a pointer to a struct
// [reflect.Value.Interface] always copies the value in the heap, so a string
// is an allocation here, unlike in [field.write]. A bool is usually a
// condition, so it does not go through Interface: Go puts a bool in an `any`
// without an allocation.
func (f *field) value(stash Stash) any {
	if v, ok := stash[f.text]; ok {
		return withTag(v, f.text)
	}
	v, p := f.find(stash)
	if p == nil {
		return nil
	}
	if v.Type() == boolType {
		return v.Bool()
	}
	return withTag(v.Interface(), f.text)
}
