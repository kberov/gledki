package gledki

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"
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
	{name: "zero", content: "0", quick: true},
	{name: "true", content: "true", quick: true},
	{name: "new line", content: "a\nb"},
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
	{name: "trailing comma", content: "f(a,)"},
	{name: "unclosed raw string", content: "`a"},
	{name: "empty", content: ""},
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
