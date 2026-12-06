/*
Package stavki (ставки, ставички, small joints, or components) makes ready
parts of a page: functions of type [TagFunc], which write text or HTML. The
functions of the package return such parts: HTML tags with their contents, and
conditional parts like [If] and [IfElse]. The program decides everything in Go.

A part can be used in two ways. Put it in the data of a template in place of
a tag: the template has only tags, and the part writes its value, when the
template is executed. Or use it alone: execute it with any [io.Writer] (a
buffer, a file, an http.ResponseWriter), or get its text as a string with
[ToHTML].

The parts can be used with [github.com/kberov/gledki], which recognizes a
[TagFunc] in its stash, and with [github.com/valyala/fasttemplate] alone. The
package itself depends only on [github.com/valyala/bytebufferpool] (for
[ToHTML]); it imports neither Gledki nor fasttemplate.

# Escaping

stavki does not escape: the strings in the contents of a tag and the values of
its attributes are written as they are, so they can be ready HTML. Pass the
data of the user through [Escape] first, both for the contents and for the
values of attributes.

# With fasttemplate alone

[TagFunc] has the same signature as fasttemplate.TagFunc, but it is a type of
its own. So fasttemplate.Execute with a map does not recognize it and panics.
Execute the template with fasttemplate.ExecuteFunc and write each value with
[WriteValue] instead; it writes also numbers:

	m := map[string]any{"x": stavki.Div(nil, "a"), "n": 5}
	s := fasttemplate.ExecuteFuncString("<p>${x}${n}</p>", "${", "}",
		func(w io.Writer, tag string) (int, error) {
			return stavki.WriteValue(w, tag, m[tag])
		})
	// s is "<p><div>a</div>5</p>"
*/
package stavki

import (
	"fmt"
	"io"
	"strconv"

	"github.com/valyala/bytebufferpool"
)

// TagFunc writes the value of the tag `tag` to `w` and returns the number of
// bytes written. It has the same signature as fasttemplate.TagFunc, but it is a
// type of its own, so this package does not depend on fasttemplate. A function
// literal with this signature is a TagFunc without a conversion; a value of
// another named type with the same signature, such as fasttemplate.TagFunc, is
// converted with TagFunc(f).
type TagFunc func(w io.Writer, tag string) (int, error)

// WriteValue writes the value `v` of the tag `tag` to `w`. A nil value writes
// nothing; a string, a []byte, an integer, a float (see [FormatNumber]) or a
// [TagFunc] is written; a value of any other type, also a bool and a named
// number type, panics. It does what the stdTagFunc of fasttemplate does, with
// two differences. First, it writes also integers and floats; fasttemplate
// panics with them. Second, a string is written with [io.WriteString], so when
// `w` has its own WriteString method (like [strings.Builder], [bytes.Buffer],
// [bufio.Writer], [bytebufferpool.ByteBuffer] or the http.ResponseWriter of
// net/http), the string is not copied into a new []byte – one allocation less
// for every tag.
//
// The panic shows only the type of the value. The value may be secret, for
// example a struct with a password, and the message may go in a log.
//
// The numbers are only in the default case, in a function of their own, so the
// types, which are written more often, are checked first.
func WriteValue(w io.Writer, tag string, v any) (int, error) {
	switch value := v.(type) {
	case nil:
		return 0, nil
	case string:
		return io.WriteString(w, value)
	case []byte:
		return w.Write(value)
	case TagFunc:
		return value(w, tag)
	default:
		if text, ok := FormatNumber(v); ok {
			return io.WriteString(w, text)
		}
		panic(fmt.Sprintf("tag=%q contains unexpected value type=%T. "+
			"Expected []byte, string, integer, float or TagFunc", tag, value))
	}
}

// FormatNumber returns the text of the number `v` as [WriteValue] writes it.
// `ok` is false, when `v` is not a number, which WriteValue writes.
//
// An integer is written in decimal. Note that a byte is a uint8 and a rune is
// an int32, so 'a' is written as 97. A float is written in the shortest form,
// which gives the same float when it is read again, without an exponent: 2.50
// as 2.5 and 1e6 as 1000000. There is only one format and no options for it:
// how many digits to show, or which currency, is logic and stays in Go, which
// puts a string in the data then.
//
// A named type, such as `type Cents int64`, is not written. Its number alone
// may mislead: 250 cents would be shown as 250.
func FormatNumber(v any) (text string, ok bool) {
	switch n := v.(type) {
	case int:
		return strconv.FormatInt(int64(n), 10), true
	case int8:
		return strconv.FormatInt(int64(n), 10), true
	case int16:
		return strconv.FormatInt(int64(n), 10), true
	case int32:
		return strconv.FormatInt(int64(n), 10), true
	case int64:
		return strconv.FormatInt(n, 10), true
	case uint:
		return strconv.FormatUint(uint64(n), 10), true
	case uint8:
		return strconv.FormatUint(uint64(n), 10), true
	case uint16:
		return strconv.FormatUint(uint64(n), 10), true
	case uint32:
		return strconv.FormatUint(uint64(n), 10), true
	case uint64:
		return strconv.FormatUint(n, 10), true
	case float32:
		return strconv.FormatFloat(float64(n), 'f', -1, 32), true
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64), true
	}
	return "", false
}

// ToHTML executes the [TagFunc] `tf`, collects what it writes in a
// [bytebufferpool.ByteBuffer] and returns it as a string. It panics, when tf
// (or a TagFunc nested in it) returns an error. ToHTML is useful for building
// a chunk of HTML as a string right now. As a value of a tag, better put the
// TagFunc itself in the data: it is executed only when the template is, and
// writes directly to its writer. tf gets the tag html_chunk; it shows in a
// panic of [WriteValue] and matters only to a TagFunc, which uses its tag.
func ToHTML(tf TagFunc) string {
	out := bytebufferpool.Get()
	defer bytebufferpool.Put(out)
	if _, err := tf(out, `html_chunk`); err != nil {
		panic(`ToHTML: ` + err.Error())
	}
	return out.String()
}
