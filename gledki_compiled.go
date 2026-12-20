package gledki

import (
	"fmt"
	"strings"
	"sync"
)

// compiledTemplate is a compiled template (see Terms in the package
// documentation): the compiled text and its steps (see [step]). The compiled
// text is cut into steps only once per template file, so that executing it
// ([Gledki.Exec]) only writes the pieces and the values of the tags. The steps
// do not copy the compiled text: their pieces are parts of it.
//
// If a start delimiter has no end delimiter, `unclosed` is true and the last
// piece starts with that delimiter: it is written as it is, as in v0.7.8.
type compiledTemplate struct {
	text string
	// steps are only read after parse, so many goroutines can use them at
	// the same time. A field in them remembers where it was found in a way,
	// which is safe for many goroutines.
	steps    []step
	unclosed bool
	// callErr is the first wrong call of a builtin in the compiled text. It
	// can only be found in a compiled file, which was changed by hand or
	// written by an older version: preprocess does not let a wrong call into
	// a compiled text.
	callErr error
	// tagErr is the first problem, found in the template texts while compiling
	// – a start delimiter without an end delimiter or a call of an unknown
	// function – with the template file and the line. It is nil, when the
	// compiled template is taken from a compiled file, which can be parsed.
	tagErr error
}

// compiledMap keeps the compiled templates by the names of their template
// files in the roots (see [Gledki.inRoots]). Like [filesMap] it keeps the
// entries in a [sync.Map], because one [Gledki] instance is often used by many
// goroutines at the same time, and every entry is written once and then only
// read. The zero value is ready for use. Do not copy a compiledMap after first
// use.
type compiledMap struct {
	m sync.Map
}

// load returns the compiled template stored for `name` and true, or nil and
// false if nothing is stored for it.
func (c *compiledMap) load(name string) (*compiledTemplate, bool) {
	compiledT, ok := c.m.Load(name)
	if !ok {
		return nil, false
	}
	return compiledT.(*compiledTemplate), true
}

// store keeps `compiledT` as the compiled template for `name`.
func (c *compiledMap) store(name string, compiledT *compiledTemplate) {
	c.m.Store(name, compiledT)
}

// delete forgets the compiled template for `name`.
func (c *compiledMap) delete(name string) {
	c.m.Delete(name)
}

// parse cuts the compiled text `text` into steps with the delimiters of
// this instance (see [cut]) and returns both as a compiled template.
func (t *Gledki) parse(text string) *compiledTemplate {
	compiledT := &compiledTemplate{text: text}
	compiledT.steps, compiledT.unclosed, compiledT.callErr = cut(text, t.tags[0], t.tags[1])
	return compiledT
}

// tagCheck keeps the first problem, found in the template texts of one
// compilation (the main template file, its wrapper and the included files): a
// start delimiter without an end delimiter or a call of an unknown function. It
// is not an error: [Gledki.Compile] logs it as a warning and
// [Gledki.MustCompile] panics with it. One tagCheck is used by one compilation
// only.
type tagCheck struct {
	err error
}

// note keeps `err` as the problem of the compilation, if no problem is kept
// yet.
func (tCheck *tagCheck) note(err error) {
	if tCheck.err == nil {
		tCheck.err = err
	}
}

// check looks in the template text `text` of the template file `fullPath` for a
// start delimiter without an end delimiter. A start delimiter is without an end
// delimiter also when another start delimiter comes before its end delimiter
// (`a ${x b ${y}`): then fasttemplate would take `x b ${y` as the name of one
// placeholder. Only the first such start delimiter of a compilation is kept.
func (tCheck *tagCheck) check(t *Gledki, fullPath, text string) {
	if tCheck.err != nil {
		return
	}
	start, end := t.tags[0], t.tags[1]
	for offset := 0; ; {
		i := strings.Index(text[offset:], start)
		if i < 0 {
			return
		}
		i += offset
		rest := text[i+len(start):]
		j := strings.Index(rest, end)
		if j < 0 || strings.Contains(rest[:j], start) {
			tCheck.err = fmt.Errorf("template file %s, line %d: start delimiter %q without end delimiter",
				fullPath, 1+strings.Count(text[:i], "\n"), start)
			return
		}
		offset = i + len(start) + j + len(end)
	}
}
