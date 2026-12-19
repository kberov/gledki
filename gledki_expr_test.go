package gledki

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"

	"github.com/labstack/gommon/log"
)

// exprCase is a tag content and whether quickExpr has to parse it itself.
type exprCase struct {
	name, content string
	quick         bool
}

var exprCases = []exprCase{
	{name: "name", content: "a", quick: true},
	{name: "dotted name in Cyrillic", content: "потребител.Име", quick: true},
	{name: "three names", content: "a.b.c", quick: true},
	{name: "call with a raw string", content: "If(a, `x`)", quick: true},
	{name: "call with a string", content: `If(a, "x")`, quick: true},
	{name: "numbers", content: "f(1, -2.5, - 3)", quick: true},
	{name: "tab and spaces", content: "f(\ta ,b)", quick: true},
	{name: "path", content: "Exec(`partials/form`)", quick: true},
	{name: "nested call", content: "If(a, Unless(b, `x`))", quick: true},
	{name: "no arguments", content: "f()", quick: true},
	{name: "most nested calls", content: nestedCalls(maxNesting, " "), quick: true},
	{name: "too many nested calls", content: nestedCalls(maxNesting+1, " ")},
	{name: "most nested calls on many lines", content: nestedCalls(maxNesting, "\n\t"), quick: true},
	{name: "too many nested calls on many lines", content: nestedCalls(maxNesting+1, "\n\t")},
	{name: "too many calls one after another", content: "f" + strings.Repeat("()", maxNesting+1)},
	{name: "many calls next to each other", content: "f(" + strings.Repeat("g(a), ", 200) + "a)", quick: true},
	{name: "zero", content: "0", quick: true},
	{name: "true", content: "true", quick: true},
	{name: "new line at the start", content: "\n\tf(a)", quick: true},
	{name: "new line after (", content: "f(\n\ta)", quick: true},
	{name: "new line after a comma", content: "f(a,\n\n  b)", quick: true},
	{name: "new line after a dot", content: "a.\n\tb", quick: true},
	{name: "new line of Windows", content: "f(\r\n\ta,\r\n\tb)", quick: true},
	{name: "new line in empty parentheses", content: "f(\n)", quick: true},
	{name: "trailing comma and new line", content: "f(\n\ta,\n\tg(\n\t\tb,\n\t),\n)", quick: true},
	{name: "new line between names", content: "a\nb"},
	{name: "new line before a comma", content: "f(a\n, b)"},
	{name: "new line before )", content: "f(a\n)"},
	{name: "new line before (", content: "f\n(a)"},
	{name: "new line before a dot", content: "a\n.b"},
	{name: "escape", content: `"a\n"`},
	{name: "hexadecimal", content: "0x1"},
	{name: "exponent", content: "1e3"},
	{name: "leading zero", content: "01"},
	{name: "underscore", content: "1_000"},
	{name: "no integer part", content: ".5"},
	{name: "no fraction", content: "1."},
	{name: "two minuses", content: "--1"},
	{name: "keyword", content: "func"},
	{name: "parentheses", content: "(a)"},
	{name: "index", content: "a[0]"},
	{name: "comment", content: "a /* c */"},
	{name: "operator", content: "a + b"},
	{name: "trailing comma", content: "f(a,)", quick: true},
	{name: "only a comma", content: "f(,)"},
	{name: "two commas", content: "f(a,,)"},
	{name: "unclosed raw string", content: "`a"},
	{name: "empty", content: ""},
}

// nestedCalls returns `n` calls of If, each in the part of the one before it,
// with `space` before each part.
func nestedCalls(n int, space string) string {
	return strings.Repeat("If(a,"+space, n) + "`x`" + strings.Repeat(")", n)
}

// TestTooComplexWarning checks that a tag, which is too complex for the small
// parser, still works and is logged with its template file and line.
func TestTooComplexWarning(t *testing.T) {
	for _, c := range []struct {
		name   string
		n      int
		space  string
		warned bool
	}{
		{"most", maxNesting, " ", false},
		{"too many", maxNesting + 1, " ", true},
		{"most on many lines", maxNesting, "\n\t", false},
		{"too many on many lines", maxNesting + 1, "\n\t", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"page.htm": "a\n${" + nestedCalls(c.n, c.space) + "}"})
			tpls := newIn(t, root, tagsPair)
			var logged strings.Builder
			tpls.Logger = log.New("test")
			tpls.Logger.SetOutput(&logged)
			tpls.Logger.SetLevel(log.WARN)
			if got := execute(t, tpls, "page", Stash{"a": true}); got != "a\nx" {
				t.Errorf("got %q", got)
			}
			if got := strings.Contains(logged.String(), "page.htm, line 2: the tag is too complex"); got != c.warned {
				t.Errorf("warning is %v, want %v: %q", got, c.warned, logged.String())
			}
		})
	}
}

// TestQuickExpr checks which contents quickExpr parses itself, and that it
// makes the same tree as go/parser for them.
func TestQuickExpr(t *testing.T) {
	for _, c := range exprCases {
		t.Run(c.name, func(t *testing.T) {
			e, ok := quickExpr(c.content)
			if ok != c.quick {
				t.Fatalf("%q: quick is %v, want %v", c.content, ok, c.quick)
			}
			if ok {
				want, err := parser.ParseExpr(c.content)
				if err != nil || astDump(e) != astDump(want) {
					t.Errorf("%q: got\n%s\nwant (%v)\n%s", c.content, astDump(e), err, astDump(want))
				}
			}
		})
	}
}

// FuzzQuickExpr checks that quickExpr parses nothing that go/parser refuses
// and nothing differently.
func FuzzQuickExpr(f *testing.F) {
	for _, c := range exprCases {
		f.Add(c.content)
	}
	f.Fuzz(func(t *testing.T, content string) {
		e, ok := quickExpr(content)
		if !ok {
			return
		}
		want, err := parser.ParseExpr(content)
		if err != nil || astDump(e) != astDump(want) {
			t.Errorf("%q: got\n%s\nwant (%v)\n%s", content, astDump(e), err, astDump(want))
		}
	})
}

// astDump returns the tree `e` with its places as text.
func astDump(e ast.Expr) string {
	var b strings.Builder
	_ = ast.Fprint(&b, nil, e, nil)
	return b.String()
}

// BenchmarkParseExpr compares quickExpr with go/parser for a call.
func BenchmarkParseExpr(b *testing.B) {
	const content = "If(user.Enabled, `да`, Exec(`partials/form`))"
	b.Run("quick", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, ok := quickExpr(content); !ok {
				b.Fatal("not parsed")
			}
		}
	})
	b.Run("go/parser", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := parser.ParseExpr(content); err != nil {
				b.Fatal(err)
			}
		}
	})
}
