package gledki

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/valyala/fasttemplate"
)

// cutCase is a compiled text with its delimiters and the steps, into which
// cut has to cut it: the pieces of text, the tags between them and whether
// the last start delimiter has no end delimiter.
type cutCase struct {
	name, start, end, text string
	texts, tags            []string
	unclosed               bool
}

var cutCases = []cutCase{
	{name: "empty", start: "${", end: "}", text: "", texts: []string{""}},
	{name: "no tags", start: "${", end: "}", text: "abc", texts: []string{"abc"}},
	{name: "tag first", start: "${", end: "}", text: "${a}x", texts: []string{"", "x"}, tags: []string{"a"}},
	{name: "tag last", start: "${", end: "}", text: "x${a}", texts: []string{"x", ""}, tags: []string{"a"}},
	{name: "tags together", start: "${", end: "}", text: "${a}${b}",
		texts: []string{"", "", ""}, tags: []string{"a", "b"}},
	{name: "same tag twice", start: "${", end: "}", text: "${a}-${a}",
		texts: []string{"", "-", ""}, tags: []string{"a", "a"}},
	{name: "empty tag", start: "${", end: "}", text: "x${}y", texts: []string{"x", "y"}, tags: []string{""}},
	{name: "long delimiters", start: "{{{{", end: "}}}}", text: "a{{{{b}}}}c",
		texts: []string{"a", "c"}, tags: []string{"b"}},
	{name: "equal delimiters", start: "|", end: "|", text: "a|b|c", texts: []string{"a", "c"}, tags: []string{"b"}},
	{name: "start inside a tag", start: "${", end: "}", text: "a ${x b ${y}",
		texts: []string{"a ", ""}, tags: []string{"x b ${y"}},
	{name: "unclosed", start: "${", end: "}", text: "a${b}c${d",
		texts: []string{"a", "c${d"}, tags: []string{"b"}, unclosed: true},
}

// TestCut checks the pieces of text and the tags, into which cut cuts a
// compiled text.
func TestCut(t *testing.T) {
	for _, c := range cutCases {
		t.Run(c.name, func(t *testing.T) {
			steps, unclosed, _ := cut(c.text, c.start, c.end)
			texts, tags := stepParts(steps)
			if !slices.Equal(texts, c.texts) || !slices.Equal(tags, c.tags) || unclosed != c.unclosed {
				t.Errorf("got %q, %q, %v; want %q, %q, %v", texts, tags, unclosed, c.texts, c.tags, c.unclosed)
			}
		})
	}
}

// stepParts returns the pieces of text of all the steps and the tags of all
// of them but the last one, which has no tag.
func stepParts(steps []step) (texts, tags []string) {
	for i, s := range steps {
		texts = append(texts, string(s.text))
		if i < len(steps)-1 {
			tags = append(tags, s.tag)
		}
	}
	return texts, tags
}

// TestCutSameTag checks that the same tag content twice gets the same ready
// field or call.
func TestCutSameTag(t *testing.T) {
	steps, _, _ := cut("${a.b}-${a.b}", "${", "}")
	if steps[0].field == nil || steps[0].field != steps[1].field {
		t.Errorf("fields: %p and %p", steps[0].field, steps[1].field)
	}
	steps, _, _ = cut("${If(c, `x`)}-${If(c, `x`)}", "${", "}")
	if steps[0].call == nil || steps[0].call != steps[1].call {
		t.Errorf("calls: %p and %p", steps[0].call, steps[1].call)
	}
}

// TestCutCallErr checks that a wrong call is kept as the error of the
// compiled text, while a call of an unknown function stays a placeholder.
func TestCutCallErr(t *testing.T) {
	if _, _, err := cut("${If(a,}", "${", "}"); err == nil || !strings.Contains(err.Error(), "cannot parse") {
		t.Errorf("a wrong call: got %v", err)
	}
	steps, _, err := cut("${Nope(a)}", "${", "}")
	if err != nil || steps[0].call != nil {
		t.Errorf("an unknown function: got %v, %v", err, steps[0].call)
	}
}

// FuzzCut checks that cut cuts every text as fasttemplate does: the same
// output with the same tags, and unclosed exactly when fasttemplate cannot
// make a Template of the text.
func FuzzCut(f *testing.F) {
	for _, c := range cutCases {
		if c.start == "${" {
			f.Add(c.text)
		}
	}
	f.Fuzz(func(t *testing.T, text string) {
		var want, got strings.Builder
		var wantTags, gotTags []string
		_, _ = fasttemplate.ExecuteFunc(text, "${", "}", &want, markTag(&wantTags))
		steps, unclosed, _ := cut(text, "${", "}")
		_, _ = writeSteps(&got, steps, markTag(&gotTags))
		if got.String() != want.String() || !slices.Equal(gotTags, wantTags) {
			t.Errorf("%q: got %q with %q, want %q with %q", text, got.String(), gotTags, want.String(), wantTags)
		}
		if _, err := fasttemplate.NewTemplate(text, "${", "}"); unclosed != (err != nil) {
			t.Errorf("%q: unclosed is %v, fasttemplate: %v", text, unclosed, err)
		}
	})
}

// markTag returns a function, which writes a tag between two zero bytes and
// adds it to `tags`.
func markTag(tags *[]string) func(io.Writer, string) (int, error) {
	return func(w io.Writer, tag string) (int, error) {
		*tags = append(*tags, tag)
		return io.WriteString(w, "\x00"+tag+"\x00")
	}
}

// writeSteps writes the steps with `f` for each tag, as fasttemplate does.
func writeSteps(w io.Writer, steps []step, f func(io.Writer, string) (int, error)) (int64, error) {
	var nn int64
	for i, s := range steps {
		n, err := w.Write(s.text)
		nn += int64(n)
		if err != nil || i == len(steps)-1 {
			return nn, err
		}
		n, err = f(w, s.tag)
		nn += int64(n)
		if err != nil {
			return nn, err
		}
	}
	return nn, nil
}
