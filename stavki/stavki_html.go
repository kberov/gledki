package stavki

import (
	"io"
	"strings"
	"sync"
)

// Some commonly used attributes' names as constants to not make mistakes while
// typing them.
const (
	Class = `class`
	Src   = `src`
	Alt   = `alt`
	Href  = `href`
	Styl  = `style`
	HxGet = `hx-get`
)

// Attrs represents a map of html [Tag] attributes. The values are written as
// they are, between double quotes. Pass the data of the user through [Escape]
// before it becomes the value of an attribute, as before it becomes the
// content of a tag: otherwise a value with a quote can add its own attributes
// (onmouseover="…") to the tag.
type Attrs map[string]string

var (
	// StartIndentLevel is the indentation level, at which a render starts when
	// the passed [io.Writer] does not carry its own level yet. It is only read
	// while rendering, so set it once (for example at startup) and do not
	// change it while other goroutines render. The current level, while
	// rendering, is kept per render in [indentWriter] and never in a global
	// variable. To render a chunk at a specific level use [Indented].
	StartIndentLevel = 0

	// IndentString is put in front of a tag as many times as the tag should be
	// indented. Indentation is calculated automatically, depending on how deep
	// a content is nested. The multiplied IndentString is prepended with a
	// newline in case the indentation level is more than 0.
	IndentString = "  "
	// Precomputed indentations. Deeper levels are computed on demand.
	indents []string
	once    sync.Once
)

// precomputedIndents is the count of the precomputed indentation levels.
const precomputedIndents = 100

// indentWriter wraps the [io.Writer], to which a chunk of HTML is rendered,
// and keeps the current indentation level of this render operation.
//
// A render operation is one execution of the outermost [TagFunc] together
// with the execution of all [TagFunc]s nested in it. It writes one chunk of
// HTML to one writer. It starts, for example, when [ToHTML] executes the
// [TagFunc] passed to it, or when a template reaches the placeholder of a
// [TagFunc]. Calling a component function like [Div] is not a render
// operation: it only creates and returns the [TagFunc], which will be
// executed later.
//
// The level travels down the chain of nested [TagFunc]s together with the
// writer, because the signature of [TagFunc] cannot be changed. Every render
// operation has its own indentWriter for as long as it lasts, so render
// operations, which run at the same time (for example for different
// requests), cannot influence each other's indentation. An indentWriter is
// meant to be used by one goroutine only, exactly like the writer it wraps.
type indentWriter struct {
	io.Writer
	level int
}

// indentPool keeps [indentWriter]s, which are not used at the moment, so that
// they can be used again. Without it, every render operation (see
// [indentWriter]) would allocate memory for a new indentWriter, and the
// garbage collector would later have to free it. A [sync.Pool] is safe to use
// from many goroutines at the same time. The garbage collector may empty it at
// any time; then New simply creates a new indentWriter.
var indentPool = sync.Pool{New: func() any { return new(indentWriter) }}

// withIndent gives the [indentWriter], which all [TagFunc]s of one render
// operation share, to the [TagFunc] which is being executed now. There are
// two cases:
//
//  1. `w` is already an indentWriter. This happens when the current tag is
//     nested in another tag: the enclosing (outer) tag has passed its
//     indentWriter down. withIndent returns that same indentWriter, so the
//     nested tag continues at the indentation level of the outer tag.
//     `fromPool` is false.
//  2. `w` is some other writer (a buffer, a file, an HTTP response...). This
//     happens when the current tag is the outermost tag of the render
//     operation.
//     withIndent takes an indentWriter from [indentPool], puts `w` in it and
//     sets its level to [StartIndentLevel]. `fromPool` is true.
//
// When `fromPool` is true, the caller must give the indentWriter back to the
// pool when it is done, by calling [indentWriter.releaseBackToPool]. Use
// `defer` for this and write it before any other `defer`, which uses the
// indentWriter: deferred calls run in reverse order, so it will run last,
// when nothing uses the indentWriter any more.
//
//	iw, fromPool := withIndent(w)
//	if fromPool {
//		defer iw.releaseBackToPool()
//	}
//
// Only the outermost tag gives the indentWriter back. If a nested tag did
// it, the outer tag would continue to write into an indentWriter, which
// another render operation (in this or in another goroutine) may already be
// using.
func withIndent(w io.Writer) (iw *indentWriter, fromPool bool) {
	if outer, ok := w.(*indentWriter); ok {
		return outer, false
	}
	iw = indentPool.Get().(*indentWriter)
	iw.Writer, iw.level = w, StartIndentLevel
	return iw, true
}

// The compiler stops here if *indentWriter does not implement [io.StringWriter.WriteString].
var _ io.StringWriter = (*indentWriter)(nil)

// WriteString writes s to the wrapped writer. If the wrapped writer has its
// own WriteString (like [bytes.Buffer] and [bytebufferpool.ByteBuffer]), s is
// not copied to a new []byte. Without this method the embedded [io.Writer]
// would offer only Write.
func (iw *indentWriter) WriteString(s string) (int, error) {
	return io.WriteString(iw.Writer, s)
}

// releaseBackToPool gives iw back to [indentPool], so that the next render
// operation can use it again instead of allocating a new one. First it
// forgets the wrapped writer (sets it to nil): otherwise the pool would keep
// that writer (for example a big buffer) in memory long after the render
// operation has finished. Do not
// use iw after calling releaseBackToPool. See [withIndent] for who must call
// it and when.
func (iw *indentWriter) releaseBackToPool() {
	iw.Writer = nil
	indentPool.Put(iw)
}

// writeStrings writes each of `ss` in turn, without concatenating them to a
// new string and without copying them to a []byte. It stops at the first
// error.
func (iw *indentWriter) writeStrings(ss ...string) (nn int, err error) {
	var n int
	for _, s := range ss {
		n, err = iw.WriteString(s)
		nn += n
		if err != nil {
			return nn, err
		}
	}
	return nn, nil
}

// indent returns the newline and the indentation for a starting tag,
// depending on the current level. It returns an empty string on level 0.
func (iw *indentWriter) indent() string {
	if iw.level <= 0 {
		return ""
	}
	once.Do(func() {
		indents = make([]string, precomputedIndents)
		for i := range precomputedIndents {
			indents[i] = "\n" + strings.Repeat(IndentString, i)
		}
	})
	if iw.level < precomputedIndents {
		return indents[iw.level]
	}
	return "\n" + strings.Repeat(IndentString, iw.level)
}

// Indented renders `contents` as if they start at the given indentation level,
// no matter what the enclosing level is. The previous level is restored
// afterwards.
func Indented(level int, contents ...any) TagFunc {
	return func(w io.Writer, tag string) (nn int, err error) {
		iw, fromPool := withIndent(w)
		if fromPool {
			defer iw.releaseBackToPool()
		}
		prev := iw.level
		iw.level = level
		defer func() { iw.level = prev }()
		var n int
		for _, v := range contents {
			n, err = WriteValue(iw, tag, v)
			nn += n
			if err != nil {
				return nn, err
			}
		}
		return nn, nil
	}
}

// A generates an <a...> tag.
func A(attrs Attrs, contents ...any) TagFunc {
	return Tag(`a`, attrs, contents...)
}

// Br returns [TagFunc] which writes <br /> to the passed byte buffer - the template.
func Br() TagFunc {
	return EmptyTag(`br`)
}

// Button renders a html button.
func Button(attrs Attrs, contents ...any) TagFunc {
	return Tag(`button`, attrs, contents...)
}

// Img renders an image.
func Img(a Attrs) TagFunc {
	return EmptyTag(`img`, a)
}

// Div returns a [TagFunc] which writes a HTML <div> tag to the template.
func Div(attrs Attrs, contents ...any) TagFunc {
	return Tag(`div`, attrs, contents...)
}

// Span returns a [TagFunc] which writes a HTML <span> tag to the template.
func Span(attrs Attrs, contents ...any) TagFunc {
	return Tag(`span`, attrs, contents...)
}

// Nav returns a [TagFunc] which writes a HTML <nav> tag to the template.
func Nav(attrs Attrs, contents ...any) TagFunc {
	return Tag(`nav`, attrs, contents...)
}

// Script renders a <script> tag. The content is the raw script code. Use only
// your own code.
func Script(a Attrs, contents ...any) TagFunc {
	return Tag(`script`, a, contents...)
}

// Style renders a <style> tag. The content is the raw script code. Use only
// your own code.
func Style(a Attrs, contents ...any) TagFunc {
	return Tag(`style`, a, contents...)
}

// P renders a <p> tag.
func P(attrs Attrs, contents ...any) TagFunc {
	return Tag(`p`, attrs, contents...)
}

// Select renders a <select> tag with <option>s. The passed `contents` must be
// a sequence of [Option] tags. One or more of these may have an attribute
// `selected`.
func Select(attrs Attrs, contents ...any) TagFunc {
	return Tag(`select`, attrs, contents...)
}

// Option renders an <option> tag in a [Select].
func Option(attrs Attrs, contents ...any) TagFunc {
	return Tag(`option`, attrs, contents...)
}

// Th renders a <th> tag in a [Tr].
func Th(attrs Attrs, contents ...any) TagFunc { return Tag(`th`, attrs, contents...) }

// Td renders a <td> tag in a [Tr].
func Td(attrs Attrs, contents ...any) TagFunc { return Tag(`td`, attrs, contents...) }

// Tr renders a <tr> tag in a tbody or table.
func Tr(attrs Attrs, contents ...any) TagFunc { return Tag(`tr`, attrs, contents...) }

// Tag returns a [TagFunc] which will be invoked upon rendering the whole
// template and which writes a html tag with the given name, attributes and
// list of content to the template. Content can be nested. Each content is
// nil, a string, a []byte, an integer, a float or a [TagFunc]; it is written
// with [WriteValue].
func Tag(name string, attrs Attrs, contents ...any) TagFunc {
	return func(w io.Writer, _ string) (nn int, err error) {
		iw, fromPool := withIndent(w)
		if fromPool {
			defer iw.releaseBackToPool()
		}
		nn, _ = iw.writeStrings(iw.indent(), "<", name)
		n, _ := writeAttrs(iw, attrs)
		nn += n
		n, _ = iw.WriteString(">")
		nn += n
		iw.level++
		defer func() { iw.level-- }()
		for _, v := range contents {
			n, err = WriteValue(iw, name, v)
			if err != nil {
				return nn, err
			}
			nn += n
		}
		n, err = iw.writeStrings("</", name, ">")
		nn += n
		return nn, err
	}
}

// EmptyTag generates tags like <img />, <br /> ...
func EmptyTag(name string, attrs ...Attrs) TagFunc {
	return func(w io.Writer, _ string) (nn int, err error) {
		iw, fromPool := withIndent(w)
		if fromPool {
			defer iw.releaseBackToPool()
		}
		nn, _ = iw.writeStrings(iw.indent(), "<", name)
		var n int
		if len(attrs) > 0 {
			n, _ = writeAttrs(iw, attrs[0])
			nn += n
		}
		n, err = iw.WriteString(" />")
		nn += n
		return nn, err
	}
}

func writeAttrs(iw *indentWriter, attrs Attrs) (nn int, err error) {
	var n int
	for k, v := range attrs {
		n, _ = iw.writeStrings(" ", k, `="`, v, `"`)
		nn += n
	}
	return nn, err
}

// AnyHTML returns a [TagFunc] which writes a slice of html([Tag],[EmptyTag],
// which returns a TagFunc), []byte, string, number or [TagFunc] to the
// template.
func AnyHTML(contents ...any) TagFunc {
	return func(w io.Writer, tag string) (nn int, err error) {
		var n int
		iw, fromPool := withIndent(w)
		if fromPool {
			defer iw.releaseBackToPool()
		}
		iw.level++
		defer func() { iw.level-- }()
		for _, v := range contents {
			n, err = WriteValue(iw, tag, v)
			if err != nil {
				return nn, err
			}
			nn += n
		}
		return nn, err
	}
}
