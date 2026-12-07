package stavki

import (
	"strings"
	"testing"
)

// TestEscape checks what [Escape] returns for strings, byte slices and more
// parts.
func TestEscape(t *testing.T) {
	for _, c := range []struct {
		name  string
		parts []any
		want  string
	}{
		{"string", []any{`Smith "Bros" <b>&</b>`}, `Smith &#34;Bros&#34; &lt;b&gt;&amp;&lt;/b&gt;`},
		{"bytes", []any{[]byte(`<i>`)}, `&lt;i&gt;`},
		{"parts", []any{`<b>`, []byte(`1`), `'`}, `&lt;b&gt;1&#39;`},
		{"nothing", nil, ``},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Escape(c.parts...); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestEscapePanics checks that [Escape] panics with a part, which is not a
// string or a []byte, and names its type.
func TestEscapePanics(t *testing.T) {
	want := `Escape: unexpected part type stavki.TagFunc, expected string or []byte`
	if msg := panicMessage(func() { Escape("a", Div(nil)) }); msg != want {
		t.Errorf("got %q, want %q", msg, want)
	}
	if msg := panicMessage(func() { Escape(5) }); !strings.Contains(msg, "type int") {
		t.Errorf("got %q", msg)
	}
}
