package stavki

import (
	"errors"
	"go/parser"
	"go/token"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// cents is a named number type: [WriteValue] does not write it.
type cents int64

// code is a named string type: [WriteValue] does not write it.
type code string

// secret is a struct with a value, which must not appear in a message.
type secret struct{ Password string }

// numberCase is one case of [TestWriteValueNumbers]: a value and what
// [WriteValue] writes for it, or that it panics.
type numberCase struct {
	name   string
	value  any
	want   string
	panics bool
}

// numberCases are the cases of [TestWriteValueNumbers] and [TestFormatNumber].
var numberCases = []numberCase{
	{name: "zero", value: 0, want: "0"},
	{name: "negative int", value: -42, want: "-42"},
	{name: "min int8", value: int8(math.MinInt8), want: "-128"},
	{name: "min int16", value: int16(math.MinInt16), want: "-32768"},
	{name: "min int32", value: int32(math.MinInt32), want: "-2147483648"},
	{name: "min int64", value: int64(math.MinInt64), want: "-9223372036854775808"},
	{name: "max int64", value: int64(math.MaxInt64), want: "9223372036854775807"},
	{name: "uint", value: uint(7), want: "7"},
	{name: "max uint8", value: uint8(math.MaxUint8), want: "255"},
	{name: "max uint16", value: uint16(math.MaxUint16), want: "65535"},
	{name: "max uint32", value: uint32(math.MaxUint32), want: "4294967295"},
	{name: "max uint64", value: uint64(math.MaxUint64), want: "18446744073709551615"},
	{name: "a rune is a number", value: 'a', want: "97"},
	{name: "float64", value: 19.99, want: "19.99"},
	{name: "no zero at the end", value: 2.50, want: "2.5"},
	{name: "whole float", value: 1234567.0, want: "1234567"},
	{name: "no exponent", value: 1e21, want: "1000000000000000000000"},
	{name: "negative float", value: -0.5, want: "-0.5"},
	{name: "float32", value: float32(0.1), want: "0.1"},
	{name: "not a number", value: math.NaN(), want: "NaN"},
	{name: "infinity", value: math.Inf(1), want: "+Inf"},
	{name: "negative infinity", value: math.Inf(-1), want: "-Inf"},
	{name: "bool", value: true, panics: true},
	{name: "uintptr", value: uintptr(1), panics: true},
	{name: "complex", value: complex(1, 2), panics: true},
	{name: "named type", value: cents(5), panics: true},
}

// TestWriteValueNumbers checks how [WriteValue] writes integers and floats,
// and that it panics with values, which are like numbers, but are not written.
func TestWriteValueNumbers(t *testing.T) {
	for _, c := range numberCases {
		t.Run(c.name, func(t *testing.T) {
			var out strings.Builder
			var n int
			var err error
			msg := panicMessage(func() { n, err = WriteValue(&out, "n", c.value) })
			if c.panics {
				for _, want := range []string{`tag="n"`, "Expected []byte, string, integer, float or TagFunc"} {
					if !strings.Contains(msg, want) {
						t.Errorf("the panic must contain %q, got %q", want, msg)
					}
				}
				return
			}
			if msg != "" {
				t.Fatalf("unexpected panic: %s", msg)
			}
			if out.String() != c.want || n != len(c.want) || err != nil {
				t.Fatalf("got %q, %d, %v, want %q", out.String(), n, err, c.want)
			}
		})
	}
}

// TestFormatNumber checks that [FormatNumber] gives the text, which
// [WriteValue] writes, and false for the values, which it does not write.
func TestFormatNumber(t *testing.T) {
	for _, c := range numberCases {
		t.Run(c.name, func(t *testing.T) {
			text, ok := FormatNumber(c.value)
			if c.panics {
				if ok || text != "" {
					t.Errorf("FormatNumber(%v) = (%q, %t), want (\"\", false)", c.value, text, ok)
				}
				return
			}
			if !ok || text != c.want {
				t.Errorf("FormatNumber(%v) = (%q, %t), want (%q, true)", c.value, text, ok, c.want)
			}
		})
	}
}

// writeTag is a [TagFunc], which writes its tag.
var writeTag TagFunc = func(w io.Writer, tag string) (int, error) { return io.WriteString(w, tag) }

// TestWriteValue checks how [WriteValue] writes nil, a string, a []byte and a
// [TagFunc].
func TestWriteValue(t *testing.T) {
	for _, c := range []struct {
		name  string
		value any
		want  string
	}{
		{"nil", nil, ""},
		{"string", "x", "x"},
		{"bytes", []byte("y"), "y"},
		{"TagFunc", writeTag, "t"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out strings.Builder
			n, err := WriteValue(&out, "t", c.value)
			if err != nil {
				t.Fatal(err)
			}
			if out.String() != c.want || n != len(c.want) {
				t.Errorf("got %q (%d bytes), want %q", out.String(), n, c.want)
			}
		})
	}
}

// unwritableCase is one case of [TestWriteValuePanicHidesValue]: a value,
// which cannot be written, and how the panic must show its type.
type unwritableCase struct {
	name  string
	value any
	want  string
}

// unwritableCases are the cases of [TestWriteValuePanicHidesValue].
var unwritableCases = []unwritableCase{
	{"pointer to a struct", &secret{"hunter2"}, "type=*stavki.secret."},
	{"struct", secret{"hunter2"}, "type=stavki.secret."},
	{"named string", code("hunter2"), "type=stavki.code."},
	{"bool", true, "type=bool."},
}

// TestWriteValuePanicHidesValue checks that the panic with a value, which
// cannot be written, shows its type, but not the value itself.
func TestWriteValuePanicHidesValue(t *testing.T) {
	for _, c := range unwritableCases {
		t.Run(c.name, func(t *testing.T) {
			msg := panicMessage(func() { _, _ = WriteValue(io.Discard, "t", c.value) })
			if want := `tag="t" contains unexpected value ` + c.want; !strings.Contains(msg, want) {
				t.Errorf("the panic must contain %q, got %q", want, msg)
			}
			if strings.Contains(msg, "hunter2") {
				t.Errorf("the panic shows the value: %q", msg)
			}
		})
	}
}

// TestToHTML checks that [ToHTML] returns what the [TagFunc] writes, and that
// the TagFunc gets the tag html_chunk.
func TestToHTML(t *testing.T) {
	if got := ToHTML(writeTag); got != "html_chunk" {
		t.Errorf("got %q, want %q", got, "html_chunk")
	}
}

// TestToHTMLPanicsWithTheError checks that [ToHTML] panics with the error,
// which the TagFunc returns, and does not blame the buffer for it.
func TestToHTMLPanicsWithTheError(t *testing.T) {
	failing := TagFunc(func(io.Writer, string) (int, error) { return 0, errors.New("db down") })
	if msg := panicMessage(func() { ToHTML(Div(nil, failing)) }); msg != "ToHTML: db down" {
		t.Errorf("got %q, want %q", msg, "ToHTML: db down")
	}
}

// TestImports checks that the files of the package, also the tests, import
// only the standard library and bytebufferpool (the examples import also the
// package itself). So stavki can be used without Gledki and without
// fasttemplate.
func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no files of the package found")
	}
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(path, "/")
			// The examples (package stavki_test) import the package itself.
			if strings.Contains(first, ".") && path != "github.com/valyala/bytebufferpool" &&
				path != "github.com/kberov/gledki/stavki" {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}

// BenchmarkWriteValue measures [WriteValue] with the values, which are written
// most often.
func BenchmarkWriteValue(b *testing.B) {
	var nothing TagFunc = func(io.Writer, string) (int, error) { return 0, nil }
	for _, v := range []struct {
		name  string
		value any
	}{{"string", "value"}, {"bytes", []byte("value")}, {"TagFunc", nothing}} {
		b.Run("v="+v.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = WriteValue(io.Discard, "t", v.value)
			}
		})
	}
}
