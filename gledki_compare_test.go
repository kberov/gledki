package gledki

import (
	"io"
	"maps"
	"strings"
	"testing"
	texttemplate "text/template"

	"github.com/kberov/gledki/stavki"
	"github.com/valyala/fasttemplate"
)

// compareCase is one page of [BenchmarkCompare], written for each engine.
// The pages give the same output, which [TestCompareSameOutput] checks.
type compareCase struct {
	name string
	// gledki are the template files for Gledki; the main one is page.htm.
	gledki map[string]string
	// std is the template for text/template.
	std string
	// ft is the template for fasttemplate itself, without Gledki. It is empty
	// for the pages, which fasttemplate cannot execute: it has no fields,
	// calls, Exec or include, and it panics on a number.
	ft string
	// stavki builds the same page in Go with stavki, without a template, from
	// the stash. The engine stavki calls it for every execution, as a program
	// would for every request.
	stavki func(Stash) stavki.TagFunc
	// stash makes the stash of the page for every execution of Gledki,
	// fasttemplate and stavki, as a program would for every request. When it
	// is nil, they use [compareStash]. text/template always uses compareStash.
	stash func() Stash
}

// stashOf returns the stash for one execution of the page `c` (see
// [compareCase.stash]), or `shared`, when the page has no stash of its own.
func stashOf(c compareCase, shared Stash) Stash {
	if c.stash == nil {
		return shared
	}
	return c.stash()
}

// stavkiTimes calls part n times and returns the parts, which it adds, in one
// page without indentation (see [stavki.Indented]). Each part is made anew, so
// every choice is made again, as in the templates. part appends its parts to
// the one slice of the page.
func stavkiTimes(n int, part func(parts []any) []any) stavki.TagFunc {
	parts := make([]any, 0, n)
	for range n {
		parts = part(parts)
	}
	return stavki.Indented(0, parts...)
}

// stavkiList is the page of five parts in a list: <ul> with five parts made
// by the Go function part, which takes the place of a template, executed with
// Exec or included.
func stavkiList(part func() any) stavki.TagFunc {
	return stavki.Tag("ul", nil, stavkiTimes(5, func(parts []any) []any { return append(parts, part()) }))
}

// compareStash is the data of every page of [compareCases]. The tree of the
// page Deep is under the key app, for text/template, and flattened with
// [SetDeep], for the other engines.
var compareStash = func() Stash {
	s := Stash{"u": true, "t": "1", "v": "value", "n": 12345, "f": compareTagFunc,
		"user":  &compareUser{FirstName: "Ana", LastName: "Petrova", Email: "ana at example", LoginName: "ana", Enabled: true},
		"items": compareItems}
	SetDeep(s, "app", compareDeep())
	return s
}()

// compareDeep returns the tree of the page Deep, as encoding/json makes it from
// settings: maps in maps. Its leaves are strings, because fasttemplate panics
// on a number.
func compareDeep() map[string]any {
	return map[string]any{"spec": map[string]any{
		"name":  "shop",
		"env":   map[string]any{"region": "eu-west-1", "account": "123456789"},
		"image": map[string]any{"repo": "nginx", "tag": "1.27"},
	}}
}

// compareDeepData is the tree of the page DeepFresh. It is made once, as data
// parsed before; the page flattens it for every execution.
var compareDeepData = compareDeep()

// freshDeepStash is the stash of the page DeepFresh: a new one with the tree
// flattened, as for every request with new data.
func freshDeepStash() Stash {
	s := Stash{}
	SetDeep(s, "app", compareDeepData)
	return s
}

// deepCompareCase returns a page of deep data with the name `name` and the
// stash `stash` (see [compareCase.stash]).
func deepCompareCase(name string, stash func() Stash) compareCase {
	return compareCase{name: name,
		gledki: page(deepPage("<p>${", "}</p>")),
		ft:     deepPage("<p>${", "}</p>"),
		std:    deepPage("<p>{{.", "}}</p>"),
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiTimes(4, func(parts []any) []any {
				for _, name := range compareDeepNames {
					parts = append(parts, stavki.P(nil, s[name]))
				}
				return parts
			})
		},
		stash: stash}
}

// compareDeepNames are the five leaves of [compareDeep], which the page Deep
// writes four times.
var compareDeepNames = []string{"app.spec.name", "app.spec.env.region", "app.spec.env.account",
	"app.spec.image.repo", "app.spec.image.tag"}

// deepPage returns the page Deep: the five leaves four times, each in
// before + name + after.
func deepPage(before, after string) string {
	var b strings.Builder
	for range 4 {
		for _, name := range compareDeepNames {
			b.WriteString(before + name + after)
		}
	}
	return b.String()
}

// compareItems are the five items of the page Each. Every item shadows the key
// v of the page, so the page measures also how the item is laid over the
// stash and taken back.
var compareItems = []Stash{{"v": "value"}, {"v": "value"}, {"v": "value"}, {"v": "value"}, {"v": "value"}}

// compareTagFunc is the TagFunc of the page TagFuncs: it writes the same text
// as the value under v. The text is made once, so the TagFunc itself does not
// allocate.
var compareTagFunc TagFunc = func(w io.Writer, _ string) (int, error) {
	return w.Write(compareTagText)
}

var compareTagText = []byte("value")

// ftCompareStash is [compareStash] for fasttemplate: [compareTagFunc] is
// converted to [fasttemplate.TagFunc], because fasttemplate does not know the
// TagFunc of stavki and panics with it.
var ftCompareStash = func() map[string]any {
	s := maps.Clone(compareStash)
	s["f"] = fasttemplate.TagFunc(compareTagFunc)
	return s
}()

// compareUser is the struct, whose fields the page Fields writes and the page
// FieldIfElse passes to IfElse.
type compareUser struct {
	FirstName, LastName, Email, LoginName string
	Enabled                               bool
}

// compareFuncs are the functions of text/template; pick is the same
// function, which the tests register for Gledki as Pick, and f writes what
// compareTagFunc writes.
var compareFuncs = map[string]any{"pick": pick, "f": func() string { return "value" }}

var compareCases = []compareCase{
	{name: "Values",
		gledki: page(strings.Repeat("<p>${v}</p>", 20)),
		std:    strings.Repeat("<p>{{.v}}</p>", 20),
		ft:     strings.Repeat("<p>${v}</p>", 20),
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiTimes(20, func(parts []any) []any {
				return append(parts, stavki.P(nil, s["v"]))
			})
		}},
	{name: "TagFuncs",
		gledki: page(strings.Repeat("<p>${f}</p>", 20)),
		std:    strings.Repeat("<p>{{f}}</p>", 20),
		ft:     strings.Repeat("<p>${f}</p>", 20),
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiTimes(20, func(parts []any) []any {
				return append(parts, stavki.P(nil, s["f"]))
			})
		}},
	{name: "Numbers",
		gledki: page(strings.Repeat("<p>${n}</p>", 20)),
		std:    strings.Repeat("<p>{{.n}}</p>", 20),
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiTimes(20, func(parts []any) []any { return append(parts, stavki.P(nil, s["n"])) })
		}},
	{name: "Fields",
		gledki: page(strings.Repeat("<p>${user.FirstName}</p><p>${user.LastName}</p>"+
			"<p>${user.Email}</p><p>${user.LoginName}</p>", 5)),
		std: strings.Repeat("<p>{{.user.FirstName}}</p><p>{{.user.LastName}}</p>"+
			"<p>{{.user.Email}}</p><p>{{.user.LoginName}}</p>", 5),
		stavki: func(s Stash) stavki.TagFunc {
			u := s["user"].(*compareUser)
			return stavkiTimes(5, func(parts []any) []any {
				return append(parts, stavki.P(nil, u.FirstName), stavki.P(nil, u.LastName),
					stavki.P(nil, u.Email), stavki.P(nil, u.LoginName))
			})
		}},
	deepCompareCase("Deep", nil),
	deepCompareCase("DeepFresh", freshDeepStash),
	{name: "IfElse",
		gledki: page(strings.Repeat("<p>${IfElse(u, `a`, `b`)}</p>", 20)),
		std:    strings.Repeat("<p>{{if .u}}a{{else}}b{{end}}</p>", 20),
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiTimes(20, func(parts []any) []any {
				return append(parts, stavki.P(nil, stavki.IfElse(s["u"].(bool), "a", "b")))
			})
		}},
	{name: "FieldIfElse",
		gledki: page(strings.Repeat("<p>${IfElse(user.Enabled, `a`, `b`)}</p>", 20)),
		std:    strings.Repeat("<p>{{if .user.Enabled}}a{{else}}b{{end}}</p>", 20),
		stavki: func(s Stash) stavki.TagFunc {
			u := s["user"].(*compareUser)
			return stavkiTimes(20, func(parts []any) []any {
				return append(parts, stavki.P(nil, stavki.IfElse(u.Enabled, "a", "b")))
			})
		}},
	{name: "Func",
		gledki: page(strings.Repeat("<option ${Pick(`t`, `1`)}>", 20)),
		std:    strings.Repeat(`<option {{pick . "t" "1"}}>`, 20),
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiTimes(20, func(parts []any) []any { return append(parts, "<option ", pick(s, "t", "1"), ">") })
		}},
	{name: "Exec",
		gledki: map[string]string{
			"page.htm": "<ul>" + strings.Repeat("${Exec(`part`)}", 5) + "</ul>",
			"part.htm": "<li>${v}</li>"},
		std: `{{define "part"}}<li>{{.v}}</li>{{end}}<ul>` +
			strings.Repeat(`{{template "part" .}}`, 5) + "</ul>",
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiList(func() any { return stavki.Tag("li", nil, s["v"]) })
		}},
	{name: "Each",
		gledki: map[string]string{
			"page.htm": "<ul>${Each(items, Exec(`part`))}</ul>",
			"part.htm": "<li>${v}</li>"},
		std: `<ul>{{range .items}}<li>{{.v}}</li>{{end}}</ul>`,
		stavki: func(s Stash) stavki.TagFunc {
			items := s["items"].([]Stash)
			parts := make([]any, 0, len(items))
			for _, item := range items {
				parts = append(parts, stavki.Tag("li", nil, item["v"]))
			}
			return stavki.Tag("ul", nil, stavki.Indented(0, parts...))
		}},
	{name: "ExecIf",
		gledki: map[string]string{
			"page.htm": "<ul>" + strings.Repeat("${Exec(`part`)}", 5) + "</ul>",
			"part.htm": "<li>${If(u, v)}</li>"},
		std: `{{define "part"}}<li>{{if .u}}{{.v}}{{end}}</li>{{end}}<ul>` +
			strings.Repeat(`{{template "part" .}}`, 5) + "</ul>",
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiList(func() any { return stavki.Tag("li", nil, stavki.If(s["u"].(bool), s["v"])) })
		}},
	{name: "Include",
		gledki: map[string]string{
			"page.htm": "<ul>" + strings.Repeat("${include part}", 5) + "</ul>",
			"part.htm": "<li>${v}</li>"},
		// {{define}} is parsed once, in prepare; {{template}} is how
		// text/template executes a part, at run time, while Gledki inlines
		// `include` when the template is compiled.
		std: `{{define "part"}}<li>{{.v}}</li>{{end}}<ul>` +
			strings.Repeat(`{{template "part" .}}`, 5) + "</ul>",
		stavki: func(s Stash) stavki.TagFunc {
			return stavkiList(func() any { return stavki.Tag("li", nil, s["v"]) })
		}},
}

// compareEngine executes one page of [compareCases] with one engine.
type compareEngine struct {
	name string
	// prepare compiles the page `c` in `tb` and returns a function, which
	// executes it to `w`, or nil, when the engine does not have the page.
	prepare func(tb testing.TB, c compareCase) func(w io.Writer) error
}

var compareEngines = []compareEngine{
	{"Gledki", func(tb testing.TB, c compareCase) func(io.Writer) error {
		root := tb.TempDir()
		writeFiles(tb, root, c.gledki)
		tpls := newIn(tb, root, tagsPair)
		return func(w io.Writer) error {
			_, err := tpls.Exec(w, "page", stashOf(c, compareStash))
			return err
		}
	}},
	{"stavki", func(_ testing.TB, c compareCase) func(io.Writer) error {
		if c.stavki == nil {
			return nil
		}
		return func(w io.Writer) error {
			_, err := c.stavki(stashOf(c, compareStash))(w, "page")
			return err
		}
	}},
	{"fasttemplate", func(tb testing.TB, c compareCase) func(io.Writer) error {
		if c.ft == "" {
			return nil
		}
		t, err := fasttemplate.NewTemplate(c.ft, tagsPair[0], tagsPair[1])
		if err != nil {
			tb.Fatal(err)
		}
		return func(w io.Writer) error {
			_, err := t.Execute(w, stashOf(c, ftCompareStash))
			return err
		}
	}},
	{"text", func(tb testing.TB, c compareCase) func(io.Writer) error {
		t, err := texttemplate.New("page").Funcs(compareFuncs).Parse(c.std)
		if err != nil {
			tb.Fatal(err)
		}
		return func(w io.Writer) error { return t.Execute(w, compareStash) }
	}},
}

// TestCompareSameOutput checks that all engines, which have a page of
// [BenchmarkCompare], write the same output for it, so they do the same work.
func TestCompareSameOutput(t *testing.T) {
	for _, c := range compareCases {
		t.Run(c.name, func(t *testing.T) {
			var want string
			for i, e := range compareEngines {
				exec := e.prepare(t, c)
				if exec == nil {
					continue
				}
				var out strings.Builder
				if err := exec(&out); err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					want = out.String()
					continue
				}
				if out.String() != want {
					t.Fatalf("%s writes %q, %s writes %q", e.name, out.String(), compareEngines[0].name, want)
				}
			}
		})
	}
}

// BenchmarkCompare compares Gledki with stavki and text/template on the same
// pages: 20 values, 20 TagFuncs, 20 numbers, 20 fields of a struct, 20
// values of deep data (flattened with SetDeep once, and flattened anew for
// every execution, except for text/template, which reads the tree), 20
// choices, 20 choices by a field of a struct, 20 calls of a function and 5
// parts (Gledki with Exec, with Exec of parts with a choice, and with
// include). stavki
// builds each page in Go, without a template, anew for every execution.
// fasttemplate itself, without Gledki, executes only the pages with values,
// TagFuncs and deep data.
//
//	go test -run XXX -bench Compare -count 6 . | tee compare.txt
//	benchstat -col /engine compare.txt
func BenchmarkCompare(b *testing.B) {
	for _, c := range compareCases {
		for _, e := range compareEngines {
			b.Run("page="+c.name+"/engine="+e.name, func(b *testing.B) {
				exec := e.prepare(b, c)
				if exec == nil {
					b.Skip("the engine does not have the page")
				}
				if err := exec(io.Discard); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := exec(io.Discard); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
