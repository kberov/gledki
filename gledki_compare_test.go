package gledki

import (
	"io"
	"maps"
	"strings"
	"testing"
	texttemplate "text/template"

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
}

// compareStash is the data of every page of [compareCases].
var compareStash = Stash{"u": true, "t": "1", "v": "value", "n": 12345, "f": compareTagFunc,
	"user": &compareUser{FirstName: "Ana", LastName: "Petrova", Email: "ana at example", LoginName: "ana", Enabled: true}}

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
		ft:     strings.Repeat("<p>${v}</p>", 20)},
	{name: "TagFuncs",
		gledki: page(strings.Repeat("<p>${f}</p>", 20)),
		std:    strings.Repeat("<p>{{f}}</p>", 20),
		ft:     strings.Repeat("<p>${f}</p>", 20)},
	{name: "Numbers",
		gledki: page(strings.Repeat("<p>${n}</p>", 20)),
		std:    strings.Repeat("<p>{{.n}}</p>", 20)},
	{name: "Fields",
		gledki: page(strings.Repeat("<p>${user.FirstName}</p><p>${user.LastName}</p>"+
			"<p>${user.Email}</p><p>${user.LoginName}</p>", 5)),
		std: strings.Repeat("<p>{{.user.FirstName}}</p><p>{{.user.LastName}}</p>"+
			"<p>{{.user.Email}}</p><p>{{.user.LoginName}}</p>", 5)},
	{name: "IfElse",
		gledki: page(strings.Repeat("<p>${IfElse(u, `a`, `b`)}</p>", 20)),
		std:    strings.Repeat("<p>{{if .u}}a{{else}}b{{end}}</p>", 20)},
	{name: "FieldIfElse",
		gledki: page(strings.Repeat("<p>${IfElse(user.Enabled, `a`, `b`)}</p>", 20)),
		std:    strings.Repeat("<p>{{if .user.Enabled}}a{{else}}b{{end}}</p>", 20)},
	{name: "Func",
		gledki: page(strings.Repeat("<option ${Pick(`t`, `1`)}>", 20)),
		std:    strings.Repeat(`<option {{pick . "t" "1"}}>`, 20)},
	{name: "Exec",
		gledki: map[string]string{
			"page.htm": "<ul>" + strings.Repeat("${Exec(`part`)}", 5) + "</ul>",
			"part.htm": "<li>${v}</li>"},
		std: `{{define "part"}}<li>{{.v}}</li>{{end}}<ul>` +
			strings.Repeat(`{{template "part" .}}`, 5) + "</ul>"},
	{name: "ExecIf",
		gledki: map[string]string{
			"page.htm": "<ul>" + strings.Repeat("${Exec(`part`)}", 5) + "</ul>",
			"part.htm": "<li>${If(u, v)}</li>"},
		std: `{{define "part"}}<li>{{if .u}}{{.v}}{{end}}</li>{{end}}<ul>` +
			strings.Repeat(`{{template "part" .}}`, 5) + "</ul>"},
	{name: "Include",
		gledki: map[string]string{
			"page.htm": "<ul>" + strings.Repeat("${include part}", 5) + "</ul>",
			"part.htm": "<li>${v}</li>"},
		// {{define}} is parsed once, in prepare; {{template}} is how
		// text/template executes a part, at run time, while Gledki inlines
		// `include` when the template is compiled.
		std: `{{define "part"}}<li>{{.v}}</li>{{end}}<ul>` +
			strings.Repeat(`{{template "part" .}}`, 5) + "</ul>"},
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
			_, err := tpls.Exec(w, "page", compareStash)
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
			_, err := t.Execute(w, ftCompareStash)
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

// BenchmarkCompare compares Gledki with text/template on the same pages: 20
// values, 20 TagFuncs, 20 numbers, 20 fields of a struct, 20 choices, 20
// choices by a field of a struct, 20 calls of a function and 5 parts (Gledki
// with Exec, with Exec of parts with a choice, and with include). fasttemplate
// itself, without Gledki, executes only the pages with values and TagFuncs.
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
