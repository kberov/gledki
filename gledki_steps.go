package gledki

// The cutting of a compiled text into steps is copied from Template.Reset and
// Template.ExecuteFunc of github.com/valyala/fasttemplate,
// Copyright (c) 2015 Aliaksandr Valialkin, MIT License. Changed: the ready
// call or dotted name of each tag is put next to it in the same pass;
// unsafe.Slice and unsafe.StringData are used instead of reflect.StringHeader
// and reflect.SliceHeader; a text with a start delimiter without an end
// delimiter is cut too, and its last piece is written as it is, as
// fasttemplate.ExecuteFunc does; there is no Reset for reuse.

import (
	"errors"
	"strings"
	"unsafe"
)

// step is one piece of a compiled text and the tag after it. A compiled
// template is executed by writing the piece and then the value of the tag:
// the value from the stash, else the ready call or the dotted name, which is
// kept here, so that the tag is looked for only in the stash. The last step of
// a compiled text has only its piece: it is known by its place, and not by an
// empty tag, because `x${}y` has a tag without content.
//
// Why a []byte: the piece is a part of the compiled text itself, not a copy,
// and is written with w.Write. A string would be copied by a writer without a
// WriteString method, such as a gzip.Writer.
type step struct {
	text  []byte
	tag   string
	call  *call
	field *field
}

// cut cuts the compiled text `text` with the delimiters `start` and `end` into
// steps: n tags give n+1 steps, an empty text one step with an empty piece.
// The same tag content gets the same ready call or field. The first wrong
// call is returned as callErr; a call of an unknown function stays a
// placeholder. If the last start delimiter has no end delimiter, unclosed is
// true and the last piece starts with that start delimiter, so it is written
// as it is.
func cut(text, start, end string) (steps []step, unclosed bool, callErr error) {
	b := unsafe.Slice(unsafe.StringData(text), len(text))
	steps = make([]step, 0, strings.Count(text, start)+1)
	var calls map[string]*call
	var fields map[string]*field
	offset := 0
	for {
		i := strings.Index(text[offset:], start)
		if i < 0 {
			return append(steps, step{text: b[offset:]}), false, callErr
		}
		i += offset
		tagStart := i + len(start)
		j := strings.Index(text[tagStart:], end)
		if j < 0 {
			return append(steps, step{text: b[offset:]}), true, callErr
		}
		content := text[tagStart : tagStart+j]
		s := step{text: b[offset:i], tag: content}
		if strings.Contains(content, "(") {
			if s.call = calls[content]; s.call == nil {
				c, err := parseCall(content)
				switch {
				case c != nil:
					if calls == nil {
						calls = make(map[string]*call)
					}
					calls[content], s.call = c, c
				case err != nil && !errors.Is(err, errUnknownFunc) && callErr == nil:
					callErr = err
				}
			}
		} else if s.field = fields[content]; s.field == nil {
			// A dotted name with spaces around the dot (only in a compiled
			// file of an older version) stays a placeholder.
			if f := parseField(content); f != nil && f.text == content {
				if fields == nil {
					fields = make(map[string]*field)
				}
				fields[content], s.field = f, f
			}
		}
		steps = append(steps, s)
		offset = tagStart + j + len(end)
	}
}
