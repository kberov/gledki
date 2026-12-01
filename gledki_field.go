package gledki

import (
	"go/ast"
	"go/parser"
	"io"
	"reflect"
	"strings"
	"sync/atomic"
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

// place is where a [field] is in a struct type.
//
// Why a type of its own: the struct type and the place in it must be read and
// changed together, because many goroutines execute one template. A place is
// never changed after it is stored in [field.place]; another one replaces it.
type place struct {
	typ reflect.Type
	// index is as in [reflect.StructField]. It is nil, when the type has no
	// such exported field, so that this is remembered too.
	index []int
}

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

// find returns the field from `stash`. `ok` is false, when there is no value:
// the stash has no struct or pointer to a struct under the key (also when the
// pointer is nil), the struct has no such exported field, or the field comes
// from an embedded struct through a nil pointer. It does not look for the
// whole name in the stash.
func (f *field) find(stash Stash) (v reflect.Value, ok bool) {
	v = reflect.ValueOf(stash[f.key])
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	index := f.indexIn(v.Type())
	if index == nil {
		return reflect.Value{}, false
	}
	v, err := v.FieldByIndexErr(index)
	return v, err == nil
}

// indexIn returns where the field is in the struct type `typ` (see
// [place.index]), or nil, when the type has no such exported field. It looks
// for the field by name, which is slow, only when the type is not the last
// one. So when two types take turns under one key, each execution pays for it.
//
// Two goroutines may look for the same place at the same time and both store
// it. This is harmless: the places are equal, and each goroutine uses the index
// it found itself.
//
// The methods of the type are not looked for, so a method does not hide a
// field, as it does in Go. With Method and MethodByName of [reflect.Type] the
// linker would keep more methods in every program, which uses Gledki.
func (f *field) indexIn(typ reflect.Type) []int {
	if p := f.place.Load(); p != nil && p.typ == typ {
		return p.index
	}
	p := &place{typ: typ}
	if sf, ok := typ.FieldByName(f.name); ok && sf.IsExported() {
		p.index = sf.Index
	}
	f.place.Store(p)
	return p.index
}

// The types of the fields, which do not need [reflect.Value.Interface]:
// [field.write] writes a string and a []byte directly, and [field.value]
// returns a bool directly.
var (
	stringType = reflect.TypeFor[string]()
	bytesType  = reflect.TypeFor[[]byte]()
	boolType   = reflect.TypeFor[bool]()
)

// write writes the field from `stash` to `w` like [writeValue], but without
// putting a string or a []byte in an `any` first: from a pointer to a struct
// that would be an allocation every time (see also [writeResult]). When there
// is no value, it writes nothing.
func (f *field) write(w io.Writer, stash Stash) (int, error) {
	v, ok := f.find(stash)
	if !ok {
		return 0, nil
	}
	switch v.Type() {
	case stringType:
		return io.WriteString(w, v.String())
	case bytesType:
		return w.Write(v.Bytes())
	}
	return writeValue(w, f.text, v.Interface())
}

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
	v, ok := f.find(stash)
	if !ok {
		return nil
	}
	if v.Type() == boolType {
		return v.Bool()
	}
	return withTag(v.Interface(), f.text)
}
