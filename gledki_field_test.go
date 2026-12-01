package gledki

import (
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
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

	// other has FirstName in another place than person.
	other struct{ ID, FirstName string }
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
	{"[${a . b . c}]", "[${a . b . c}]"},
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

// pointer returns a pointer to `v`.
func pointer[T any](v T) *T { return &v }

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
		stash: Stash{"user": pointer(newPerson())}, want: "[]"},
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
// compiled template is read from the compiled file. A compiled file of an
// older version may have spaces around the dot: such a tag stays a
// placeholder, until the compiled file is deleted.
func TestFieldsFromCompiledFile(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("${ user . FirstName }"))
	exec := func() string { return execTo(t, newIn(t, root, tagsPair), withPerson()) }
	for _, when := range []string{"first", "from the compiled file"} {
		if got := exec(); got != "Ana" {
			t.Fatalf("%s: got %q", when, got)
		}
	}
	compiledFile := newIn(t, root, tagsPair).toFullPath("page") + CompiledSuffix
	if err := os.WriteFile(compiledFile, []byte("[${user . FirstName}]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := exec(); got != "[]" {
		t.Fatalf("from an older compiled file: got %q", got)
	}
	if err := os.Remove(compiledFile); err != nil {
		t.Fatal(err)
	}
	if got := exec(); got != "Ana" {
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
	writeFiles(t, root, page("${user.FirstName}"))
	tpls := newIn(t, root, tagsPair)
	for range 2 {
		if got := execTo(t, tpls, withPerson()); got != "Ana" {
			t.Fatalf("got %q", got)
		}
	}
}

// TestFieldTypesChange checks that a tag writes the right field, when the
// type under its key changes, also to a type without the field and back.
func TestFieldTypesChange(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("[${user.FirstName}]"))
	tpls := newIn(t, root, tagsPair)
	for i, c := range []struct {
		user any
		want string
	}{
		{newPerson(), "[Ana]"},
		{&other{FirstName: "O"}, "[O]"},
		{&contact{}, "[]"},
		{newPerson(), "[Ana]"},
		{&contact{}, "[]"},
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
		_, ok := f.find(Stash{"user": c.user})
		first := f.place.Load()
		if first == nil || first.typ != reflect.TypeOf(c.user).Elem() {
			t.Fatalf("%T: the place is not remembered: %v", c.user, first)
		}
		if ok != c.found || (first.index != nil) != c.found {
			t.Errorf("%T: got %v and index %v, want found %v", c.user, ok, first.index, c.found)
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

// TestFieldsConcurrent checks that many goroutines can execute one template
// with different struct types at the same time. They read the same structs,
// but each execution has its own stash.
func TestFieldsConcurrent(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("[${user.FirstName}]"))
	tpls := newIn(t, root, tagsPair)
	users := []any{newPerson(), &other{FirstName: "O"}}
	wants := []string{"[Ana]", "[O]"}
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
