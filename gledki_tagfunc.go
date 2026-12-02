package gledki

import (
	"fmt"
	"io"
)

// writeValue writes the value `v` of the placeholder `tag` to `w`. A nil value
// writes nothing; a string, a []byte, an integer, a float (see [formatNumber])
// or a [TagFunc] is written; a value of any other type, also a bool and a
// named number type, panics. [Gledki.Exec] writes every value of the stash and
// every result of a call with it, instead of the stdTagFunc of fasttemplate.
//
// The panic shows only the type of the value. The value may be secret, for
// example a struct with a password, and the message may go in a log.
//
// There are two differences. First, fasttemplate panics with a number, so
// [Gledki.FtExec] and its siblings do too. Second, a string is written with
// [io.WriteString], so when `w` has its own WriteString method (like
// [strings.Builder], [bytes.Buffer], [bufio.Writer],
// [github.com/valyala/bytebufferpool.ByteBuffer] or the http.ResponseWriter of
// net/http), the string is not copied into a new []byte – one allocation less
// for every placeholder.
//
// The numbers are only in the default case, in a function of their own, so the
// types, which are written more often, are checked first.
func writeValue(w io.Writer, tag string, v any) (int, error) {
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
		if text, ok := formatNumber(v); ok {
			return io.WriteString(w, text)
		}
		panic(fmt.Sprintf("tag=%q contains unexpected value type=%T. "+
			"Expected []byte, string, integer, float or TagFunc", tag, value))
	}
}
