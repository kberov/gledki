package gledki

import (
	"go/parser"
	"io"
	"math"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Named types, as a program may have, for the parameters in the tests. See
// also [cents].
type (
	ratio float32
	flag  bool
	code  string
	// named is implemented by code, but not by string.
	named interface{ Name() string }
)

// Name makes code implement [named].
func (c code) Name() string { return string(c) }

// literalCase is one case of [TestLiteral]: an argument as it is written in a
// template, its parameter, and the expected value (also its type) or a part of
// the expected error.
type literalCase struct {
	expr string
	p    param
	want any
	err  string
}

// noLiteral is the type of [notLiteral].
type noLiteral struct{}

// notLiteral is the expected value of a [literalCase], whose argument is not
// a literal.
var notLiteral = noLiteral{}

// literalCases are the cases of [TestLiteral].
var literalCases = []literalCase{
	// integers
	{expr: "3", p: paramOf[int](), want: 3},
	{expr: "0xff", p: paramOf[int](), want: 255},
	{expr: "1_000", p: paramOf[int](), want: 1000},
	{expr: "3.0", p: paramOf[int](), want: 3},
	{expr: "1e3", p: paramOf[int](), want: 1000},
	{expr: "3", p: paramOf[int64](), want: int64(3)},
	{expr: "3", p: paramOf[cents](), want: cents(3)},
	{expr: "-3", p: paramOf[int](), want: -3},
	{expr: "- 3", p: paramOf[int](), want: -3},
	{expr: "-128", p: paramOf[int8](), want: int8(-128)},
	{expr: "-129", p: paramOf[int8](), err: "-129 does not fit int8"},
	{expr: "255", p: paramOf[uint8](), want: uint8(255)},
	{expr: "256", p: paramOf[uint8](), err: "256 does not fit uint8"},
	{expr: "-1", p: paramOf[uint8](), err: "-1 does not fit uint8"},
	{expr: "18446744073709551615", p: paramOf[uint64](), want: uint64(math.MaxUint64)},
	{expr: "18446744073709551616", p: paramOf[uint64](), err: "18446744073709551616 does not fit uint64"},
	{expr: "-1", p: paramOf[uint64](), err: "-1 does not fit uint64"},
	{expr: "3.5", p: paramOf[int](), err: "3.5 does not fit int"},
	{expr: "1e-400", p: paramOf[int](), err: "1e-400 does not fit int"},
	// floats
	{expr: "3", p: paramOf[float64](), want: 3.0},
	{expr: "3", p: paramOf[ratio](), want: ratio(3)},
	{expr: "0.1", p: paramOf[float64](), want: 0.1},
	{expr: "0.1", p: paramOf[float32](), want: float32(0.1)},
	// Rounded first to a float64, it would not fit.
	{expr: "3.4028235677973366e38", p: paramOf[float32](), want: float32(math.MaxFloat32)},
	{expr: "1e39", p: paramOf[float32](), err: "1e39 does not fit float32"},
	{expr: "1e400", p: paramOf[float64](), err: "1e400 does not fit float64"},
	{expr: "1e1000000000", p: paramOf[float64](), err: "cannot read 1e1000000000"},
	// any: the default type of the literal
	{expr: "3", p: paramOf[any](), want: 3},
	{expr: "3.0", p: paramOf[any](), want: 3.0},
	{expr: "-1.5", p: paramOf[any](), want: -1.5},
	{expr: "true", p: paramOf[any](), want: true},
	{expr: "nil", p: paramOf[any](), want: nil},
	{expr: "`x`", p: paramOf[any](), want: "x"},
	{expr: "1e400", p: paramOf[any](), err: "1e400 does not fit float64"},
	{expr: "99999999999999999999", p: paramOf[any](), err: "99999999999999999999 does not fit int"},
	// bool
	{expr: "true", p: paramOf[bool](), want: true},
	{expr: "false", p: paramOf[bool](), want: false},
	{expr: "true", p: paramOf[flag](), want: flag(true)},
	{expr: "false", p: paramOf[flag](), want: flag(false)},
	{expr: "true", p: paramOf[int](), err: "true does not fit int"},
	{expr: "1", p: paramOf[bool](), err: "1 does not fit bool"},
	// types, which take no number
	{expr: "1", p: paramOf[string](), err: "1 does not fit string"},
	{expr: "1", p: paramOf[uintptr](), err: "1 does not fit uintptr"},
	{expr: "1", p: paramOf[complex128](), err: "1 does not fit complex128"},
	// strings
	{expr: "`x`", p: paramOf[string](), want: "x"},
	{expr: `"x"`, p: paramOf[string](), want: "x"},
	{expr: "`x`", p: paramOf[code](), want: code("x")},
	{expr: `"x"`, p: paramOf[code](), want: code("x")},
	{expr: "`x`", p: paramOf[bool](), err: "`x` does not fit bool"},
	{expr: "`x`", p: paramOf[[]byte](), err: "`x` does not fit []uint8"},
	{expr: "`x`", p: paramOf[named](), err: "`x` does not fit gledki.named"},
	// nil
	{expr: "nil", p: paramOf[[]byte](), want: []byte(nil)},
	{expr: "nil", p: paramOf[*int](), want: (*int)(nil)},
	{expr: "nil", p: paramOf[map[string]int](), want: map[string]int(nil)},
	{expr: "nil", p: paramOf[chan int](), want: (chan int)(nil)},
	{expr: "nil", p: paramOf[TagFunc](), want: TagFunc(nil)},
	{expr: "nil", p: paramOf[named](), want: nil},
	{expr: "nil", p: paramOf[bool](), err: "nil does not fit bool"},
	{expr: "nil", p: paramOf[string](), err: "nil does not fit string"},
	{expr: "nil", p: paramOf[int](), err: "nil does not fit int"},
	// written parts
	{expr: "3", p: writtenParam, want: "3"},
	{expr: "3.50", p: writtenParam, want: "3.5"},
	{expr: "-0x10", p: writtenParam, want: "-16"},
	{expr: "1e3", p: writtenParam, want: "1000"},
	{expr: "`x`", p: writtenParam, want: "x"},
	{expr: "nil", p: writtenParam, want: nil},
	{expr: "true", p: writtenParam, err: "true cannot be written; write `true`"},
	{expr: "false", p: writtenParam, err: "false cannot be written; write `false`"},
	{expr: "99999999999999999999", p: writtenParam, err: "99999999999999999999 does not fit int"},
	// not literals
	{expr: "name", p: paramOf[any](), want: notLiteral},
	{expr: "True", p: paramOf[any](), want: notLiteral},
	{expr: "+3", p: paramOf[any](), want: notLiteral},
	{expr: "-(3)", p: paramOf[any](), want: notLiteral},
	{expr: "(3)", p: paramOf[any](), want: notLiteral},
	{expr: "'a'", p: paramOf[any](), want: notLiteral},
	{expr: "2i", p: paramOf[any](), want: notLiteral},
	{expr: "-`x`", p: paramOf[any](), want: notLiteral},
	{expr: "-true", p: paramOf[any](), want: notLiteral},
	{expr: "1 + 2", p: paramOf[any](), want: notLiteral},
	{expr: "!true", p: paramOf[any](), want: notLiteral},
	{expr: "f(3)", p: paramOf[any](), want: notLiteral},
}

// convertLiteral parses `expr` and converts it for the parameter `p`. It
// returns [notLiteral], when `expr` is not a literal.
func convertLiteral(t *testing.T, expr string, p param) (any, error) {
	t.Helper()
	e, err := parser.ParseExpr(expr)
	if err != nil {
		t.Fatal(err)
	}
	lit, ok, err := parseLiteral(expr, e)
	if err != nil {
		return nil, err
	}
	if !ok {
		return notLiteral, nil
	}
	return lit.convert(p)
}

// TestLiteral checks which arguments are literals and how they are converted
// for their parameters.
func TestLiteral(t *testing.T) {
	for _, c := range literalCases {
		name := c.expr + " to " + c.p.typ.String()
		if c.p.written {
			name += " written"
		}
		t.Run(name, func(t *testing.T) {
			got, err := convertLiteral(t, c.expr, c.p)
			switch {
			case c.err != "":
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("the error must contain %q, got %#v, %v", c.err, got, err)
				}
			case err != nil:
				t.Fatalf("unexpected error: %v", err)
			case !reflect.DeepEqual(got, c.want):
				t.Fatalf("got %T %#v, want %T %#v", got, got, c.want, c.want)
			}
		})
	}
}

// literalCallCases are the cases of [TestLiteralCalls].
var literalCallCases = []callCase{
	{name: "true and false are not keys", files: page("${If(true, `x`)}${If(false, `y`)}${Unless(false, `z`)}"),
		stash: Stash{"true": false, "false": true}, want: "xz"},
	{name: "nil is not a key", files: page("[${If(u, nil)}]"),
		stash: Stash{"u": true, "nil": "none"}, want: "[]"},
	{name: "the key has another name", files: page("${If(u, none)}"),
		stash: Stash{"u": true, "none": "none"}, want: "none"},
	{name: "only a name is a key", files: page("${true}"), stash: Stash{"true": "yes"}, want: "yes"},
	{name: "numbers to write", files: page("${IfElse(u, 3, -4.50)}"),
		stash: Stash{"u": false}, want: "-4.5"},
	{name: "set a condition", files: page("${Set(`show`, true)}${If(show, `x`)}"),
		stash: Stash{}, want: "x"},
	{name: "set a number", files: page("${Set(`n`, 3)}[${n}]"), stash: Stash{}, want: "[3]"},
	{name: "set nil", files: page("${Set(`n`, nil)}[${n}]"), stash: Stash{"n": "old"}, want: "[]"},
	{name: "default types", files: page("${Type(3)}|${Type(3.0)}|${Type(true)}|${Type(nil)}"),
		stash: Stash{}, want: "int 3|float64 3|bool true|<nil> <nil>"},
	{name: "on several lines", files: page("${Type(\n  - 3,\n)}"), stash: Stash{}, want: "int -3"},
	{name: "nested call", files: page("${If(u, Keep(`a`, 3))}"), stash: Stash{"u": true}, want: "a"},
	{name: "a number from the stash is not converted", files: page("${Keep(`a`, n)}"),
		stash: Stash{"n": 3}, panics: "argument 2 (n) is int, not int64"},
	{name: "named string type", files: page("${Label(`GB`)}|${Label(code)}"),
		stash: Stash{"code": code("GB")}, want: "label:GB|label:GB"},
	{name: "a string from the stash is not converted", files: page("${Label(code)}"),
		stash: Stash{"code": "GB"}, panics: "argument 1 (code) is string, not gledki.code"},
	{name: "nil bytes", files: page("[${Raw(nil)}]"), stash: Stash{}, want: "[]"},
	{name: "bytes from the stash", files: page("${Raw(text)}"),
		stash: Stash{"text": []byte("text")}, want: "text"},
	{name: "a bool from the stash is not written", files: page("${If(u, b)}"),
		stash: Stash{"u": true, "b": true}, panics: "contains unexpected value"},
	{name: "stash wins", files: page("${If(true, `x`)}"),
		stash: Stash{"If(true, `x`)": "S"}, want: "S"},
}

// TestLiteralCalls checks calls with literals, executed by [Gledki.Exec].
func TestLiteralCalls(t *testing.T) { runCallCases(t, literalCallCases) }

// TestLiteralAllocs checks that a number and a bool in a call cost no
// allocation, when the call runs: it allocates as much as the same call with
// strings. The numbers are larger than 255, because Go does not allocate for
// smaller whole numbers in an `any`.
func TestLiteralAllocs(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"number.htm": "${Keep(`a`, 3000)}", "text.htm": "${KeepText(`a`, `3000`)}",
		"iftrue.htm": "${If(true, 3000)}", "ifkey.htm": "${If(u, `3000`)}"})
	tpls := newIn(t, root, tagsPair)
	stash := Stash{"u": true}
	allocs := func(path string) float64 {
		if _, err := tpls.Exec(io.Discard, path, stash); err != nil {
			t.Fatal(err)
		}
		return testing.AllocsPerRun(100, func() { _, _ = tpls.Exec(io.Discard, path, stash) })
	}
	for _, pair := range [][2]string{{"number", "text"}, {"iftrue", "ifkey"}} {
		if got, want := allocs(pair[0]), allocs(pair[1]); got != want {
			t.Errorf("%s allocates %v times, %s %v times", pair[0], got, pair[1], want)
		}
	}
}

// TestLiteralsFromCompiledFile checks that literals work also when the
// compiled template is read from the compiled file, and that a wrong literal
// in a compiled file, made by an older version, is not used, but reported from
// the template file.
func TestLiteralsFromCompiledFile(t *testing.T) {
	const wrong = "${If(`u`, `x`)}"
	root := t.TempDir()
	writeFiles(t, root, page("${If(true, 3)}"))
	compiledFile := fullPathOf(t, newIn(t, root, tagsPair), "page") + CompiledSuffix
	exec := func() (string, error) {
		var out strings.Builder
		_, err := newIn(t, root, tagsPair).Exec(&out, "page", Stash{})
		return out.String(), err
	}
	writeWrong := func() {
		if err := os.WriteFile(compiledFile, []byte(wrong), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []string{"first", "from the compiled file"} {
		if got, err := exec(); got != "3" || err != nil {
			t.Fatalf("%s: got %q, %v", step, got, err)
		}
	}
	writeWrong()
	if got, err := exec(); got != "3" || err != nil {
		t.Fatalf("from a wrong compiled file: got %q, %v", got, err)
	}
	writeWrong()
	writeFiles(t, root, page(wrong))
	const want = "page.htm, line 1: If(`u`, `x`): argument 1: `u` does not fit bool"
	if got, err := exec(); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("both files wrong: the error must contain %q, got %q, %v", want, got, err)
	}
}

// TestLiteralsConcurrent checks that many goroutines can execute the same
// template with literals at the same time: they only read the ready values.
func TestLiteralsConcurrent(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, page("${If(true, 3000)}${Type(-1.5)}"))
	tpls := newIn(t, root, tagsPair)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			var out strings.Builder
			if _, err := tpls.Exec(&out, "page", Stash{}); err != nil {
				t.Error(err)
			}
			if out.String() != "3000float64 -1.5" {
				t.Errorf("goroutine %d: got %q", i, out.String())
			}
		})
	}
	wg.Wait()
}
