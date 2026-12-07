package stavki

import (
	"strconv"
	"strings"
	"sync"
	"testing"
)

// htmlCase is one case of the tests of the HTML tags: a [TagFunc] and what
// [ToHTML] returns for it.
type htmlCase struct {
	name string
	tag  TagFunc
	want string
}

// checkHTML runs each case as a subtest and compares the result of [ToHTML]
// with what is wanted.
func checkHTML(t *testing.T, cases []htmlCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ToHTML(c.tag); got != c.want {
				t.Errorf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

func TestHTMLTags(t *testing.T) {
	checkHTML(t, []htmlCase{
		{`A`, A(Attrs{Href: `/x`}, `link`), `<a href="/x">link</a>`},
		{`Br`, Br(), `<br />`},
		{`Button`, Button(Attrs{`type`: `submit`}, `Go`), `<button type="submit">Go</button>`},
		{`Img`, Img(Attrs{Src: `/a.png`}), `<img src="/a.png" />`},
		{`Img with empty alt`, Img(Attrs{Alt: ``}), `<img alt="" />`},
		{`Div`, Div(nil, `x`), `<div>x</div>`},
		{`Span`, Span(Attrs{Class: `c`}, `x`), `<span class="c">x</span>`},
		{`Nav`, Nav(nil), `<nav></nav>`},
		{`Script`, Script(nil, `alert(1)`), `<script>alert(1)</script>`},
		{`Style`, Style(nil, `a{b:c}`), `<style>a{b:c}</style>`},
		{`P`, P(nil, `text`), `<p>text</p>`},
		{`Option`, Option(Attrs{`value`: `1`}, `One`), `<option value="1">One</option>`},
		{`Td`, Td(Attrs{Class: `n`}, `5`), `<td class="n">5</td>`},
		{`Tr`, Tr(nil), `<tr></tr>`},
		{`Tag nil content`, Tag(`b`, nil, nil, `x`), `<b>x</b>`},
		{`EmptyTag without attrs`, EmptyTag(`hr`), `<hr />`},
		{`EmptyTag with attrs`, EmptyTag(`input`, Attrs{`name`: `n`}), `<input name="n" />`},
	})
}

func TestSelect(t *testing.T) {
	checkHTML(t, []htmlCase{{`select`,
		Select(Attrs{`name`: `s`},
			Option(Attrs{`value`: `1`}, `One`),
			Option(Attrs{`selected`: `selected`}, `Two`),
		), `<select name="s">
  <option value="1">One</option>
  <option selected="selected">Two</option></select>`}})
}

func TestNestedIndentation(t *testing.T) {
	checkHTML(t, []htmlCase{{`table`,
		Tag(`table`, nil, Tag(`tbody`, nil, Tr(nil, Td(nil, `1`)))), `<table>
  <tbody>
    <tr>
      <td>1</td></tr></tbody></table>`}})
}

func TestIndented(t *testing.T) {
	checkHTML(t, []htmlCase{{`indented`,
		Div(nil, Indented(3, Span(nil, `x`)), Span(nil, `y`)), `<div>
      <span>x</span>
  <span>y</span></div>`}})
}

func TestMultipleAttrs(t *testing.T) {
	got := ToHTML(Div(Attrs{Class: `a`, `id`: `b`}))
	for _, want := range []string{` class="a"`, ` id="b"`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q does not contain %q", got, want)
		}
	}
	if !strings.HasPrefix(got, `<div `) || !strings.HasSuffix(got, `></div>`) {
		t.Errorf("got %q", got)
	}
}

func TestTag(t *testing.T) {
	checkHTML(t, []htmlCase{
		{`Any Tag`, Tag(`ala`, Attrs{}), "<ala></ala>"},
		{`Any Tag with attributes`, Tag(`ala`, Attrs{`foo`: `bar baz`}),
			`<ala foo="bar baz"></ala>`},
		{`Any Tag with attributes and any content`,
			Tag(`ala`, Attrs{`foo`: `bar baz`},
				`a string`,
				EmptyTag(`br`),
				[]byte(`some bytes`),
			), `<ala foo="bar baz">a string
  <br />some bytes</ala>`},
		{`Any Tag with attributes and any content with EmptyTag with attributes`,
			Tag(`ala`, Attrs{`foo`: `bar baz`},
				`a string`,
				EmptyTag(`img`, Attrs{`src`: `/a.png`}),
				[]byte(`some bytes`),
			), `<ala foo="bar baz">a string
  <img src="/a.png" />some bytes</ala>`},
		{`Any Tag with attributes and any content with EmptyTag with attributes + Another Tag`,
			Tag(`ala`, Attrs{`foo`: `bar baz`},
				`a string`,
				EmptyTag(`img`, Attrs{`src`: `/a.png`}),
				[]byte(`some bytes`),
				Tag(`p`, Attrs{`style`: `background: #fff`}, `a paragraph`),
			), `<ala foo="bar baz">a string
  <img src="/a.png" />some bytes
  <p style="background: #fff">a paragraph</p></ala>`},
		{`Any Tag with attributes and any content with EmptyTag with attributes + Another Tag + Yet a another within another`,
			Tag(`ala`, Attrs{`foo`: `bar baz`},
				`a string`,
				EmptyTag(`img`, Attrs{`src`: `/a.png`}),
				[]byte(`some bytes`),
				Tag(`div`, Attrs{`style`: `background: #fff`}, P(nil, `a paragraph`)),
			), `<ala foo="bar baz">a string
  <img src="/a.png" />some bytes
  <div style="background: #fff">
    <p>a paragraph</p></div></ala>`},
		{`A HTML chunk`,
			AnyHTML(P(Attrs{}, `first error`), `Second error`, Br(), `Third`), `
  <p>first error</p>Second error
  <br />Third`},
		{`A conditional chunk: If true`,
			If((1 > 0), Div(Attrs{}, P(Attrs{}, `text`))), `<div>
  <p>text</p></div>`},
		{`A conditional chunk: If true with nil value`, If((1 > 0), nil), ``},
		{`A conditional chunk: If false with nil value`, IfElse((1 < 0), AnyHTML(), nil), ``},
		{`A conditional chunk: If false with a string`, If((1 < 0), `selected`), ``},
		{`A conditional chunk: IfElse with empty values`,
			AnyHTML(
				IfElse((1 > 0), ``, `no`),
				IfElse((1 < 0), `no`, []byte{}),
			), ``},
		{`A conditional chunk: If false with content`,
			IfElse((1 < 0), AnyHTML(), AnyHTML(`content`, Br())), `content
  <br />`},
	})
}

// TestTagGoRoutine proves that rendering in different goroutines is safe,
// because the indentation level is kept per render (in [indentWriter]) and not
// in a global variable. All renders must produce identical output. Run it with
// -race.
func TestTagGoRoutine(t *testing.T) {
	tags := make([]string, 15) // every goroutine writes only to its own slot
	var wg sync.WaitGroup
	for i := range tags {
		wg.Go(func() {
			tags[i] = ToHTML(Indented(1,
				Div(nil,
					P(nil, `ала`),
					P(nil, `бала`, A(Attrs{`href`: "#1"}, `портокала`)),
					P(nil, `ница`),
				)))
		})
	}
	wg.Wait()
	for i := range len(tags) - 1 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if tags[i] != tags[i+1] {
				t.Errorf("render %d\n%s\ndiffers from render %d\n%s", i, tags[i], i+1, tags[i+1])
			}
		})
	}
}

func TestTagNumbers(t *testing.T) {
	checkHTML(t, []htmlCase{
		{`int`, Div(nil, 5), `<div>5</div>`},
		{`float`, Div(nil, 2.50), `<div>2.5</div>`},
		// AnyHTML raises the level, but a number and a string are not tags,
		// so they write no indentation.
		{`AnyHTML`, AnyHTML(1, "a"), `1a`},
	})
}

func TestTagPanicsOnUnexpectedType(t *testing.T) {
	msg := panicMessage(func() { ToHTML(Div(nil, true)) })
	for _, want := range []string{`tag="div"`, `type=bool`} {
		if !strings.Contains(msg, want) {
			t.Errorf("panic message %q does not contain %q", msg, want)
		}
	}
}

func TestTagPanicHidesValue(t *testing.T) {
	msg := panicMessage(func() { ToHTML(Div(nil, secret{"hunter2"})) })
	if msg == "" {
		t.Fatal("no panic")
	}
	if strings.Contains(msg, "hunter2") {
		t.Errorf("panic message %q shows the value", msg)
	}
}

func BenchmarkTag(b *testing.B) {
	for b.Loop() {
		_ = ToHTML(Div(Attrs{
			`class`: `card error`,
			`style`: `color: green;`,
			`foo`:   `bar`,
			`title`: `anything`,
		}, `some raw string`))
	}
}

func BenchmarkEmptyTag(b *testing.B) {
	for b.Loop() {
		_ = ToHTML(
			EmptyTag(`img`, Attrs{
				`src`:   `/a.png`,
				`title`: `something for hovering`,
				`alt`:   `when /a.png is missing`},
			),
		)
	}
}
