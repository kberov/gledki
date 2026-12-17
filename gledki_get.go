package gledki

import (
	"io"

	"github.com/kberov/gledki/stavki"
)

// getBuiltin returns the builtin Get: ${Get(`app.spec.type`)} returns the
// value of the stash key "app.spec.type", which the tag ${app.spec.type}
// writes. It is for a key, which Go does not read as a name (see Dot notation
// in the package documentation).
//
// Why it exists: an argument of a call is parsed with [go/parser], so a key
// with a keyword of Go (type), a dash (node-name) or a number (ports.0) after
// a dot is a compile error. In a string literal any key can be written.
//
// A [TagFunc] under the key gets the key as its tag, as without Get. In a tag
// it runs; as an argument it is passed as a value, not run (see [keyValue]).
func getBuiltin() *builtin {
	return &builtin{
		params: []param{paramOf[string]()},
		run: func(e *execution, w io.Writer, c *call, args []any) (int, error) {
			key := arg[string](c, args, 0)
			return stavki.WriteValue(w, key, e.stash[key])
		},
		result: anyType,
		value: func(e *execution, c *call, args []any) any {
			return keyValue(e.stash, arg[string](c, args, 0))
		},
	}
}
