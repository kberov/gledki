package gledki

import (
	"io"
	"testing"

	"github.com/kberov/gledki/stavki"
	"github.com/valyala/fasttemplate"
)

// TestStavkiWithFasttemplate checks, word by word, the example of using
// stavki with fasttemplate alone, from the overview of the package stavki.
// It is here and not in stavki, because stavki does not import fasttemplate,
// not even in its tests.
func TestStavkiWithFasttemplate(t *testing.T) {
	m := map[string]any{"x": stavki.Div(nil, "a"), "n": 5}
	got := fasttemplate.ExecuteFuncString("<p>${x}${n}</p>", "${", "}",
		func(w io.Writer, tag string) (int, error) {
			return stavki.WriteValue(w, tag, m[tag])
		})
	if want := "<p><div>a</div>5</p>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
