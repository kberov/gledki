package gledki

import (
	"io"
	"math"
	"strings"
	"testing"
)

// numberCase is one case of [TestWriteValueNumbers]: a value and what
// [writeValue] writes for it, or that it panics.
type numberCase struct {
	name   string
	value  any
	want   string
	panics bool
}

// numberCases are the cases of [TestWriteValueNumbers].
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

// TestWriteValueNumbers checks how [writeValue] writes integers and floats,
// and that it panics with values, which are like numbers, but are not written.
func TestWriteValueNumbers(t *testing.T) {
	for _, c := range numberCases {
		t.Run(c.name, func(t *testing.T) {
			var out strings.Builder
			var n int
			var err error
			msg := panicMessage(func() { n, err = writeValue(&out, "n", c.value) })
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

// BenchmarkWriteValue measures [writeValue] with the values, which are written
// most often. The pages of [BenchmarkCompare] are too slow to show a
// difference of a part of a nanosecond.
func BenchmarkWriteValue(b *testing.B) {
	for _, v := range []struct {
		name  string
		value any
	}{{"string", "value"}, {"bytes", []byte("value")}, {"TagFunc", noop}} {
		b.Run("v="+v.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = writeValue(io.Discard, "t", v.value)
			}
		})
	}
}
