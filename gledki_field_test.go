package gledki

import (
	"io"
	"math"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/valyala/bytebufferpool"
)

// The struct types below are as a program may have them.
type (
	contact struct{ Email string }
	address struct{ City string }
	person  struct {
		contact
		*address
		FirstName string
		Note      []byte
		ID        int64
		Enabled   bool
		Code      code
		Nick      *string
		Extra     any
		Body      TagFunc
		secret    string
	}

	// left and right make the name X in twins ambiguous.
	left  struct{ X string }
	right struct{ X string }
	twins struct {
		left
		right
	}

	// titled has a method with the name of a promoted field.
	titled struct{ contact }

	cyrillic struct{ Име string }

	// other has FirstName in another place than person, and its ID is a string.
	other struct{ ID, FirstName string }

	// numbers has a field of every type of number, which is written, and
	// after them fields of types, which are not.
	numbers struct {
		Int     int
		Int8    int8
		Int16   int16
		Int32   int32
		Int64   int64
		Uint    uint
		Uint8   uint8
		Uint16  uint16
		Uint32  uint32
		Uint64  uint64
		Float32 float32
		Float64 float64
		Small   int

		Cents   cents
		Size    size
		Ratio   ratio
		Uintptr uintptr
		Complex complex128
	}

	size uint
)

// FullName is a method: a template must not call it.
func (p *person) FullName() string { return p.FirstName + " method" }

// Email hides the field Email of contact in Go, but not in a template:
// methods are not supported, so only fields are looked for.
func (titled) Email() string { return "method" }

// newPerson returns a person with all fields, except the embedded address.
func newPerson() *person {
	nick := "nick"
	return &person{contact: contact{"ana@example.com"}, FirstName: "Ana", Note: []byte("note"),
		ID: 12345, Enabled: true, Code: "GB", Nick: &nick, Extra: "extra", Body: writeTag, secret: "s"}
}

// swapUser puts another person in the stash.
func swapUser(s Stash) string {
	s["user"] = &person{FirstName: "Boris"}
	return ""
}

// newNumbers returns numbers with the smallest signed integers, the largest
// unsigned ones, and floats, which show a wrong size or format. Small has a
// text, which Go does not allocate.
func newNumbers() *numbers {
	return &numbers{Int: math.MinInt, Int8: math.MinInt8, Int16: math.MinInt16, Int32: math.MinInt32,
		Int64: math.MinInt64, Uint: math.MaxUint, Uint8: math.MaxUint8, Uint16: math.MaxUint16,
		Uint32: math.MaxUint32, Uint64: math.MaxUint64, Float32: 0.1, Float64: 1234567890.125, Small: 42}
}

// badge gets the whole struct under a key.
func badge(_ Stash, p *person) string { return "badge:" + p.FirstName }

// parseFieldCase is one case of [TestParseField]: the content of a tag and the
// text of the dotted name in it, or "", when it is not a dotted name.
type parseFieldCase struct{ content, want string }

// parseFieldCases are the cases of [TestParseField].
var parseFieldCases = []parseFieldCase{
	{"user.FirstName", "user.FirstName"},
	{"user .  FirstName", "user.FirstName"},
	{"user.\n  FirstName", "user.FirstName"},
	{"user.\r\n  FirstName", "user.FirstName"},
	{"user./*c*/FirstName", "user.FirstName"},
	{"потребител . Име", "потребител.Име"},
	{"user.name", "user.name"},
	{"nil.X", "nil.X"},
	{"user", ""},
	{"us er.FirstName", ""},
	{"a b.c d", ""},
	{"user\n.FirstName", ""},
	{"a.b.c", ""},
	{"(user).FirstName", ""},
	{"type.Name", ""},
	{"user.", ""},
	{".Name", ""},
	{"user.Name()", ""},
	{"1.5", ""},
}

// TestParseField checks which tag contents are dotted names. They are read as
// Go reads them.
func TestParseField(t *testing.T) {
	for _, c := range parseFieldCases {
		t.Run(c.content, func(t *testing.T) {
			f := parseField(c.content)
			switch {
			case f == nil && c.want != "":
				t.Fatalf("got no dotted name, want %q", c.want)
			case f != nil && (f.text != c.want || f.key+"."+f.name != c.want):
				t.Fatalf("got %q (%q and %q), want %q", f.text, f.key, f.name, c.want)
			}
		})
	}
}

// compileFieldCase is one case of [TestCompileFieldSpaces]: the text of a
// template and its compiled text.
type compileFieldCase struct{ page, want string }

// compileFieldCases are the cases of [TestCompileFieldSpaces].
var compileFieldCases = []compileFieldCase{
	{"[${ user .  FirstName }]", "[${user.FirstName}]"},
	{"[${us er.FirstName}]", "[${us er.FirstName}]"},
	{"[${a . b . c}]", "[${a.b.c}]"},
	{"[${ a . b .\n c }]", "[${a.b.c}]"},
	{"[${a.list.0}]", "[${a.list.0}]"},
	{"[${ a . list . 0 }]", "[${a . list . 0}]"},
	{"[${a . b + c . d}]", "[${a . b + c . d}]"},
	{"[${a . b . c d}]", "[${a . b . c d}]"},
	{"[${(a) . b . c}]", "[${(a) . b . c}]"},
	{"[${(a . b) . c}]", "[${(a . b) . c}]"},
	{"[${If(u, `a . b`)}]", "[${If(u, `a . b`)}]"},
}

// TestCompileFieldSpaces checks that the spaces around the dot are removed
// when a template is compiled, but only in a dotted name.
func TestCompileFieldSpaces(t *testing.T) {
	for _, c := range compileFieldCases {
		t.Run(c.page, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, page(c.page))
			if got, err := newIn(t, root, tagsPair).Compile("page"); err != nil || got != c.want {
				t.Fatalf("got %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// withPerson returns a stash with a new person under the key `user`.
func withPerson() Stash { return Stash{"user": newPerson()} }

// fieldTagCases are the cases of [TestFieldTags]. The numbers are the rules in
// the section "Dot notation" of the package documentation.
var fieldTagCases = []callCase{
	{name: "string", files: page("[${user.FirstName}]"), stash: withPerson(), want: "[Ana]"},
	{name: "spaces", files: page("[${ user .  FirstName }]"), stash: withPerson(), want: "[Ana]"},
	{name: "the joined key with spaces", files: page("[${ user .  FirstName }]"),
		stash: Stash{"user.FirstName": "joined"}, want: "[joined]"},
	{name: "the old key with spaces", files: page("[${ user .  FirstName }]"),
		stash: Stash{"user .  FirstName": "spaces"}, want: "[]"},
	{name: "spaces in a name", files: page("[${us er.FirstName}]"), stash: withPerson(), want: "[]"},
	{name: "Cyrillic", files: page("[${потребител.Име}]"),
		stash: Stash{"потребител": cyrillic{"Ана"}}, want: "[Ана]"},
	{name: "two levels", files: page("[${a.b.c}]"), stash: Stash{"a": newPerson()}, want: "[]"},
	{name: "two levels as a key", files: page("[${a.b.c}]"), stash: Stash{"a.b.c": "key"}, want: "[key]"},
	{name: "two levels with spaces", files: page("[${ a . b . c }]"), stash: Stash{"a.b.c": "key"}, want: "[key]"},
	{name: "a number of a list", files: page("[${a.list.0}]"), stash: Stash{"a.list.0": 80}, want: "[80]"},
	{name: "a key named nil", files: page("[${nil.FirstName}]"),
		stash: Stash{"nil": newPerson()}, want: "[Ana]"},
	// where the value comes from
	{name: "the whole key wins", files: page("[${user.FirstName}]"),
		stash: Stash{"user": newPerson(), "user.FirstName": "key"}, want: "[key]"},
	{name: "the whole key is nil", files: page("[${user.FirstName}]"),
		stash: Stash{"user": newPerson(), "user.FirstName": nil}, want: "[]"},
	{name: "a struct, not a pointer", files: page("[${user.FirstName}]"),
		stash: Stash{"user": *newPerson()}, want: "[Ana]"},
	{name: "a pointer to a pointer", files: page("[${user.FirstName}]"),
		stash: Stash{"user": new(newPerson())}, want: "[]"},
	{name: "changed by a function", files: page("${user.FirstName}${SwapUser()} ${user.FirstName}"),
		stash: withPerson(), want: "Ana Boris"},
	{name: "changed before Exec", files: map[string]string{
		"page.htm": "${user.FirstName}${SwapUser()} ${Exec(`p`)}", "p.htm": "${user.FirstName}"},
		stash: withPerson(), want: "Ana Boris"},
	// no value
	{name: "nil stash", files: page("[${user.FirstName}]"), stash: nil, want: "[]"},
	{name: "missing key", files: page("[${user.FirstName}]"), stash: Stash{}, want: "[]"},
	{name: "nil", files: page("[${user.FirstName}]"), stash: Stash{"user": nil}, want: "[]"},
	{name: "nil pointer", files: page("[${user.FirstName}]"),
		stash: Stash{"user": (*person)(nil)}, want: "[]"},
	{name: "a string under the key", files: page("[${user.FirstName}]"),
		stash: Stash{"user": "Ana"}, want: "[]"},
	{name: "a map under the key", files: page("[${user.FirstName}]"),
		stash: Stash{"user": Stash{"FirstName": "Ana"}}, want: "[]"},
	{name: "no such field", files: page("[${user.FristName}]"), stash: withPerson(), want: "[]"},
	{name: "not exported", files: page("[${user.secret}]"), stash: withPerson(), want: "[]"},
	{name: "a method", files: page("[${user.FullName}]"), stash: withPerson(), want: "[]"},
	{name: "nil embedded pointer", files: page("[${user.City}]"), stash: withPerson(), want: "[]"},
	{name: "ambiguous", files: page("[${t.X}]"),
		stash: Stash{"t": twins{left{"l"}, right{"r"}}}, want: "[]"},
	// embedded structs
	{name: "embedded", files: page("[${user.Email}]"), stash: withPerson(), want: "[ana@example.com]"},
	{name: "through an embedded pointer", files: page("[${user.City}]"),
		stash: Stash{"user": &person{address: &address{"Sofia"}}}, want: "[Sofia]"},
	{name: "a method does not hide a field", files: page("[${t.Email}]"),
		stash: Stash{"t": titled{contact{"field"}}}, want: "[field]"},
	// how a field is written
	{name: "bytes", files: page("[${user.Note}]"), stash: withPerson(), want: "[note]"},
	{name: "integer", files: page("[${user.ID}]"), stash: withPerson(), want: "[12345]"},
	{name: "any", files: page("[${user.Extra}]"), stash: withPerson(), want: "[extra]"},
	{name: "nil any", files: page("[${user.Extra}]"), stash: Stash{"user": &person{}}, want: "[]"},
	{name: "TagFunc gets the whole name", files: page("[${user.Body}]"),
		stash: withPerson(), want: "[user.Body]"},
	{name: "a nil TagFunc panics", files: page("[${user.Body}]"),
		stash: Stash{"user": &person{}}, panics: "nil pointer dereference"},
	{name: "bool panics", files: page("[${user.Enabled}]"), stash: withPerson(),
		panics: `tag="user.Enabled" contains unexpected value type=bool`},
	{name: "named type panics", files: page("[${user.Code}]"), stash: withPerson(),
		panics: "type=gledki.code"},
	{name: "pointer panics", files: page("[${user.Nick}]"), stash: withPerson(),
		panics: "type=*string"},
	// where the tag is
	{name: "included", files: map[string]string{
		"page.htm": "[${include p}]", "p.htm": "${user.FirstName}"},
		stash: withPerson(), want: "[Ana]"},
	{name: "a directive comes first", files: map[string]string{
		"page.htm": "[${include .X}]", ".X.htm": "included"},
		stash: Stash{"include": struct{ X string }{"field"}}, want: "[included]"},
	{name: "in a wrapper", files: map[string]string{
		"page.htm": "${wrapper w}\nX", "w.htm": "${ user . FirstName }:${content}"},
		stash: withPerson(), want: "Ana:X"},
	{name: "before an unclosed tag", files: page("${user.FirstName} ${"),
		stash: withPerson(), want: "Ana ${"},
}

// TestFieldTags checks dotted names in tags, executed by [Gledki.Exec].
func TestFieldTags(t *testing.T) { runCallCases(t, fieldTagCases) }

// TestFieldOtherTags checks a dotted name with other start and end tags.
func TestFieldOtherTags(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("<% user . FirstName %>"))
	tpls := newIn(t, root, [2]string{"<%", "%>"})
	if got := execTo(t, tpls, withPerson()); got != "Ana" {
		t.Fatalf("got %q", got)
	}
}

// execTo executes the template `page` with `stash` and returns the output.
func execTo(tb testing.TB, tpls *Gledki, stash Stash) string {
	tb.Helper()
	var out strings.Builder
	if _, err := tpls.Exec(&out, "page", stash); err != nil {
		tb.Fatal(err)
	}
	return out.String()
}

// TestFieldsFromCompiledFile checks that a dotted name works also when the
// compiled template is read from the compiled file. A compiled text, as older
// versions made it, may have spaces around the dot: such a tag stays a
// placeholder, until the compiled file is deleted. A call with such an
// argument works, because the calls are parsed again. (A compiled file of an
// older version has no header and is made again anyway.)
func TestFieldsFromCompiledFile(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("${ user . FirstName }|${If(true, user . FirstName)}"))
	exec := func() string { return execTo(t, newIn(t, root, tagsPair), withPerson()) }
	for _, when := range []string{"first", "from the compiled file"} {
		if got := exec(); got != "Ana|Ana" {
			t.Fatalf("%s: got %q", when, got)
		}
	}
	compiledFile := fullPathOf(t, newIn(t, root, tagsPair), "page") + CompiledSuffix
	writeCompiled(t, newIn(t, root, tagsPair), "page", "[${user . FirstName}|${If(true, user . FirstName)}]")
	if got := exec(); got != "[|Ana]" {
		t.Fatalf("from an older compiled file: got %q", got)
	}
	if err := os.Remove(compiledFile); err != nil {
		t.Fatal(err)
	}
	if got := exec(); got != "Ana|Ana" {
		t.Fatalf("compiled again: got %q", got)
	}
}

// TestFieldWithoutCache checks a dotted name, when the template is compiled
// for every execution.
func TestFieldWithoutCache(t *testing.T) {
	old := CacheTemplates
	t.Cleanup(func() { CacheTemplates = old })
	CacheTemplates = false
	root := t.TempDir()
	writeFiles(t, root, page("${user.FirstName}|${If(true, user . FirstName)}"))
	tpls := newIn(t, root, tagsPair)
	for range 2 {
		if got := execTo(t, tpls, withPerson()); got != "Ana|Ana" {
			t.Fatalf("got %q", got)
		}
	}
}

// TestFieldTypesChange checks that a tag and a call use the right field, when
// the type under its key changes, also to a type without the field and back.
func TestFieldTypesChange(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("[${user.FirstName}|${If(true, user.FirstName)}]"))
	tpls := newIn(t, root, tagsPair)
	for i, c := range []struct {
		user any
		want string
	}{
		{newPerson(), "[Ana|Ana]"},
		{&other{FirstName: "O"}, "[O|O]"},
		{&contact{}, "[|]"},
		{newPerson(), "[Ana|Ana]"},
		{&contact{}, "[|]"},
	} {
		if got := execTo(t, tpls, Stash{"user": c.user}); got != c.want {
			t.Errorf("execution %d with %T: got %q, want %q", i+1, c.user, got, c.want)
		}
	}
}

// TestFieldRemembersPlace checks that the place of a field is found only once
// for a type, also when the type has no such field.
func TestFieldRemembersPlace(t *testing.T) {
	f := &field{text: "user.FirstName", key: "user", name: "FirstName"}
	for _, c := range []struct {
		user  any
		found bool
	}{{newPerson(), true}, {&contact{}, false}} {
		_, found := f.find(Stash{"user": c.user})
		first := f.place.Load()
		if first == nil || first.typ != reflect.TypeOf(c.user).Elem() {
			t.Fatalf("%T: the place is not remembered: %v", c.user, first)
		}
		if (found != nil) != c.found || (first.index != nil) != c.found || (first.write != nil) != c.found {
			t.Errorf("%T: got %v and remembered %v, want found %v", c.user, found, first, c.found)
		}
		f.find(Stash{"user": c.user})
		if f.place.Load() != first {
			t.Errorf("%T: the place is looked for again", c.user)
		}
	}
}

// TestFieldKeepsData checks that the execution does not change the stash and
// the struct in it.
func TestFieldKeepsData(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("[${user.FirstName}${user.ID}${user.Note}]"))
	got, want := newPerson(), newPerson()
	stash := Stash{"user": got}
	if out := execTo(t, newIn(t, root, tagsPair), stash); out != "[Ana12345note]" {
		t.Fatalf("got %q", out)
	}
	if len(stash) != 1 || stash["user"] != any(got) {
		t.Errorf("the stash is changed: %v", stash)
	}
	if got.FirstName != want.FirstName || got.ID != want.ID || string(got.Note) != string(want.Note) ||
		got.Email != want.Email || got.address != nil || got.secret != want.secret {
		t.Errorf("the struct is changed: %+v", got)
	}
}

// TestFieldAllocs checks that string and []byte fields are written without
// an allocation, no matter how many they are.
func TestFieldAllocs(t *testing.T) {
	for _, count := range []int{1, 20} {
		root := t.TempDir()
		writeFiles(t, root, page(strings.Repeat("${user.FirstName}${user.Note}${user.Email}", count)))
		tpls, stash := newIn(t, root, tagsPair), withPerson()
		if got, want := execTo(t, tpls, stash), strings.Repeat("Ananoteana@example.com", count); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		if got := testing.AllocsPerRun(100, func() { _, _ = tpls.Exec(io.Discard, "page", stash) }); got != 0 {
			t.Errorf("%d times 3 fields: %v allocations, want 0", count, got)
		}
	}
}

// TestFieldNumbers checks that a tag writes a field of every type of number
// as the same value from the stash, from a pointer and from a struct.
func TestFieldNumbers(t *testing.T) {
	n := newNumbers()
	for _, name := range []string{"Int", "Int8", "Int16", "Int32", "Int64", "Uint", "Uint8", "Uint16",
		"Uint32", "Uint64", "Float32", "Float64", "Small"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, page("${n."+name+"}|${value}"))
			tpls := newIn(t, root, tagsPair)
			value := reflect.ValueOf(n).Elem().FieldByName(name).Interface()
			for _, under := range []any{n, *n} {
				got := execTo(t, tpls, Stash{"n": under, "value": value})
				field, want, _ := strings.Cut(got, "|")
				if field == "" || field != want {
					t.Errorf("%T: got %q, want %q", under, field, want)
				}
			}
		})
	}
}

// TestFieldOtherNumbers checks that a tag panics with a field of a named
// number type, a uintptr and a complex number, as with such a value from the
// stash.
func TestFieldOtherNumbers(t *testing.T) {
	for name, typ := range map[string]string{"Cents": "gledki.cents", "Size": "gledki.size",
		"Ratio": "gledki.ratio", "Uintptr": "uintptr", "Complex": "complex128"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, page("${n."+name+"}"))
			tpls := newIn(t, root, tagsPair)
			msg := panicMessage(func() { _, _ = tpls.Exec(io.Discard, "page", Stash{"n": newNumbers()}) })
			want := `tag="n.` + name + `" contains unexpected value type=` + typ + ". "
			if !strings.Contains(msg, want) {
				t.Fatalf("the panic must contain %q, got %q", want, msg)
			}
		})
	}
}

// TestFieldOwnTypeChanges checks that a tag writes a field in the right way,
// when the type of the field itself changes with the type of the struct.
func TestFieldOwnTypeChanges(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("[${user.ID}]"))
	tpls := newIn(t, root, tagsPair)
	for i, c := range []struct {
		user any
		want string
	}{
		{newPerson(), "[12345]"},
		{&other{ID: "text"}, "[text]"},
		{&struct{ ID float32 }{0.1}, "[0.1]"},
		{&struct{ ID any }{uint8(7)}, "[7]"},
		{&contact{}, "[]"},
		{newPerson(), "[12345]"},
	} {
		if got := execTo(t, tpls, Stash{"user": c.user}); got != c.want {
			t.Errorf("execution %d with %T: got %q, want %q", i+1, c.user, got, c.want)
		}
	}
}

// TestFieldNumberAllocs checks that a tag allocates at most the text of a
// number from a pointer to a struct: the number is not put in an `any`. Go has
// the texts of small integers ready.
func TestFieldNumberAllocs(t *testing.T) {
	for name, want := range map[string]float64{"Small": 0, "Int64": 1, "Uint64": 1, "Float64": 1, "Float32": 1} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, page("${n."+name+"}"))
			tpls, stash := newIn(t, root, tagsPair), Stash{"n": newNumbers()}
			execTo(t, tpls, stash)
			if got := testing.AllocsPerRun(100, func() { _, _ = tpls.Exec(io.Discard, "page", stash) }); got != want {
				t.Errorf("%v allocations, want %v", got, want)
			}
		})
	}
}

// TestFieldsConcurrent checks that many goroutines can execute one template
// with different struct types at the same time. They read the same structs,
// but each execution has its own stash.
func TestFieldsConcurrent(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("[${user.FirstName}|${If(true, user.FirstName)}]"))
	tpls := newIn(t, root, tagsPair)
	users := []any{newPerson(), &other{FirstName: "O"}}
	wants := []string{"[Ana|Ana]", "[O|O]"}
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			for range 100 {
				var out strings.Builder
				_, err := tpls.Exec(&out, "page", Stash{"user": users[i%2]})
				if err != nil || out.String() != wants[i%2] {
					t.Errorf("goroutine %d: got %q, %v, want %q", i, out.String(), err, wants[i%2])
					return
				}
			}
		})
	}
	wg.Wait()
}

// fieldArgumentCases are the cases of [TestFieldArguments].
var fieldArgumentCases = []callCase{
	{name: "two levels are a key", files: page("[${If(a.b.c, `x`)}]"), stash: Stash{"a.b.c": true}, want: "[x]"},
	{name: "two levels with spaces", files: page("[${If(u, a . b .c)}]"),
		stash: Stash{"u": true, "a.b.c": "key"}, want: "[key]"},
	{name: "two levels missing", files: page("[${If(u, a.b.c)}]"), stash: Stash{"u": true}, want: "[]"},
	{name: "written", files: page("[${If(u, user.FirstName)}]"), stash: userStash(), want: "[Ana]"},
	{name: "condition", files: page("[${If(user.Enabled, `x`)}]"), stash: userStash(), want: "[x]"},
	{name: "own type", files: page("${Type(user.ID)}|${Type(user.Code)}"),
		stash: userStash(), want: "int64 12345|gledki.code GB"},
	{name: "a named type fits its parameter", files: page("${Label(user.Code)}"),
		stash: userStash(), want: "label:GB"},
	{name: "an interface gives its value", files: page("${Type(user.Extra)}"),
		stash: userStash(), want: "string extra"},
	{name: "a nil interface gives nil", files: page("${Type(user.Extra)}"),
		stash: Stash{"user": &person{}}, want: "<nil> <nil>"},
	{name: "a wrong type panics", files: page("${Keep(`a`, user.FirstName)}"),
		stash: userStash(), panics: "argument 2 (user.FirstName) is string, not int64"},
	{name: "TagFunc gets the whole name", files: page("[${If(u, user.Body)}]"),
		stash: userStash(), want: "[user.Body]"},
	// where the value comes from
	{name: "the whole key wins", files: page("[${If(u, user.FirstName)}]"),
		stash: Stash{"u": true, "user": newPerson(), "user.FirstName": "key"}, want: "[key]"},
	{name: "the whole key is nil", files: page("[${If(u, user.FirstName)}]"),
		stash: Stash{"u": true, "user": newPerson(), "user.FirstName": nil}, want: "[]"},
	{name: "a TagFunc under the whole key", files: page("[${If(u, user.FirstName)}]"),
		stash: Stash{"u": true, "user.FirstName": writeTag}, want: "[user.FirstName]"},
	{name: "the whole key with spaces in the call", files: page("[${If(u, user . FirstName)}]"),
		stash: Stash{"u": true, "user.FirstName": "key"}, want: "[key]"},
	{name: "Cyrillic", files: page("[${If(u, потребител.Име)}]"),
		stash: Stash{"u": true, "потребител": cyrillic{"Ана"}}, want: "[Ана]"},
	{name: "a struct, not a pointer", files: page("[${If(u, user.FirstName)}]"),
		stash: Stash{"u": true, "user": *newPerson()}, want: "[Ana]"},
	{name: "the struct still reaches a function", files: page("${Badge(user)} ${user.FirstName}"),
		stash: userStash(), want: "badge:Ana Ana"},
	{name: "nested", files: page("[${If(u, If(user.Enabled, user.FirstName))}]"),
		stash: userStash(), want: "[Ana]"},
	{name: "kept with Set", files: page("${Set(`x`, If(u, user.FirstName))}${x}${SwapUser()} ${x}"),
		stash: userStash(), want: "Ana Boris"},
	{name: "in Exec", files: map[string]string{
		"page.htm": "${Exec(`p`)}", "p.htm": "${If(user.Enabled, user.FirstName)}"},
		stash: userStash(), want: "Ana"},
	// embedded structs
	{name: "embedded", files: page("[${If(u, user.Email)}]"), stash: userStash(), want: "[ana@example.com]"},
	{name: "through an embedded pointer", files: page("[${If(u, user.City)}]"),
		stash: Stash{"u": true, "user": &person{address: &address{"Sofia"}}}, want: "[Sofia]"},
	{name: "a method does not hide a field", files: page("[${If(u, t.Email)}]"),
		stash: Stash{"u": true, "t": titled{contact{"field"}}}, want: "[field]"},
	// no value
	{name: "a missing condition panics", files: page("${If(user.Enabled, `x`)}"), stash: Stash{},
		panics: "template \"page\": If(user.Enabled, `x`): argument 1 (user.Enabled) is <nil>, not bool"},
}

// userStash returns a stash with a true condition `u` and a new person under
// the key `user`.
func userStash() Stash { return Stash{"u": true, "user": newPerson()} }

// TestFieldArguments checks dotted names as arguments of calls.
func TestFieldArguments(t *testing.T) { runCallCases(t, fieldArgumentCases) }

// missingFieldCase is one case of [TestFieldArgumentMissing]: an argument,
// which has no value in the stash.
type missingFieldCase struct {
	name, arg string
	stash     Stash
}

// missingFieldCases are the cases of [TestFieldArgumentMissing].
var missingFieldCases = []missingFieldCase{
	{"nil stash", "user.FirstName", nil},
	{"missing key", "user.FirstName", Stash{}},
	{"nil", "user.FirstName", Stash{"user": nil}},
	{"nil pointer", "user.FirstName", Stash{"user": (*person)(nil)}},
	{"a pointer to a pointer", "user.FirstName", Stash{"user": new(newPerson())}},
	{"a string under the key", "user.FirstName", Stash{"user": "Ana"}},
	{"a map under the key", "user.FirstName", Stash{"user": Stash{"FirstName": "Ana"}}},
	{"no such field", "user.FristName", withPerson()},
	{"not exported", "user.secret", withPerson()},
	{"a method", "user.FullName", withPerson()},
	{"nil embedded pointer", "user.City", withPerson()},
	{"ambiguous", "t.X", Stash{"t": twins{left{"l"}, right{"r"}}}},
}

// TestFieldArgumentMissing checks that an argument without a value is nil.
func TestFieldArgumentMissing(t *testing.T) {
	for _, c := range missingFieldCases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, page("${Type("+c.arg+")}"))
			if got := execTo(t, newIn(t, root, tagsPair), c.stash); got != "<nil> <nil>" {
				t.Fatalf("got %q", got)
			}
		})
	}
}

// TestFieldArgumentAllocs checks what a field costs as an argument: one
// allocation for a string from a pointer to a struct, because the arguments
// are put in an `any`, and none for a bool.
func TestFieldArgumentAllocs(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"string.htm":      "${If(u, name)}",
		"stringfield.htm": "${If(u, user.FirstName)}",
		"bool.htm":        "${If(u, `x`)}",
		"boolfield.htm":   "${If(user.Enabled, `x`)}",
	})
	tpls, stash := newIn(t, root, tagsPair), userStash()
	stash["name"] = "Ana"
	allocs := func(path string) float64 {
		if _, err := tpls.Exec(io.Discard, path, stash); err != nil {
			t.Fatal(err)
		}
		return testing.AllocsPerRun(100, func() { _, _ = tpls.Exec(io.Discard, path, stash) })
	}
	if got := allocs("stringfield") - allocs("string"); got != 1 {
		t.Errorf("a string field allocates %v times more than a key, want 1", got)
	}
	if got := allocs("boolfield") - allocs("bool"); got != 0 {
		t.Errorf("a bool field allocates %v times more than a key, want 0", got)
	}
}

// fieldBenchmark is one case of [BenchmarkField]: the template text and the
// stashes, which the executions take in turns.
type fieldBenchmark struct {
	name, page string
	stashes    []Stash
}

// fieldBenchmarks are the cases of [BenchmarkField].
var fieldBenchmarks = []fieldBenchmark{
	{"Once", "${user.FirstName}", []Stash{userStash()}},
	{"Repeated", strings.Repeat("${user.FirstName}", 20), []Stash{userStash()}},
	{"If", "${If(u, user.FirstName)}", []Stash{userStash()}},
	{"Integer", "${user.ID}", []Stash{userStash()}},
	{"Integers", strings.Repeat("${n.Int64}", 20), []Stash{{"n": newNumbers()}}},
	{"SmallIntegers", strings.Repeat("${n.Small}", 20), []Stash{{"n": newNumbers()}}},
	{"Floats", strings.Repeat("${n.Float64}", 20), []Stash{{"n": newNumbers()}}},
	{"TypesTakeTurns", "${user.FirstName}", []Stash{userStash(), {"user": &other{FirstName: "O"}}}},
}

// BenchmarkField measures dotted names in different uses.
func BenchmarkField(b *testing.B) {
	for _, c := range fieldBenchmarks {
		b.Run(c.name, func(b *testing.B) {
			root := b.TempDir()
			writeFiles(b, root, page(c.page))
			tpls := newIn(b, root, tagsPair)
			var out bytebufferpool.ByteBuffer
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				out.Reset()
				if _, err := tpls.Exec(&out, "page", c.stashes[i%len(c.stashes)]); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
