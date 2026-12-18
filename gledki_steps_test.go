package gledki

import (
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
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

// fuzzDelimiters are the pairs of delimiters, with which FuzzCut cuts each
// text: the usual ones, equal ones, longer ones and ones, which overlap each
// other.
var fuzzDelimiters = [][2]string{
	{"${", "}"}, {"|", "|"}, {"{{", "}}"}, {"ab", "ba"},
	{"aa", "a"}, {"a", "aa"}, {"<%", "%>"}, {"x", "y"},
}

// FuzzCut checks that cut cuts every text with every pair of fuzzDelimiters
// as fasttemplate does: the same output with the same tags and the same number
// of bytes, and unclosed exactly when fasttemplate cannot make a Template of
// the text.
func FuzzCut(f *testing.F) {
	for _, c := range cutCases {
		for i, d := range fuzzDelimiters {
			if d == [2]string{c.start, c.end} {
				f.Add(c.text, uint8(i))
			}
		}
	}
	for _, text := range []string{"$${a}", "${{a}}", "abba", "aaaa"} {
		for i := range fuzzDelimiters {
			f.Add(text, uint8(i))
		}
	}
	f.Fuzz(func(t *testing.T, text string, pair uint8) {
		d := fuzzDelimiters[int(pair)%len(fuzzDelimiters)]
		var want, got strings.Builder
		var wantTags, gotTags []string
		wantN, _ := fasttemplate.ExecuteFunc(text, d[0], d[1], &want, markTag(&wantTags))
		steps, unclosed, _ := cut(text, d[0], d[1])
		gotN, _ := writeSteps(&got, steps, markTag(&gotTags))
		if got.String() != want.String() || !slices.Equal(gotTags, wantTags) || gotN != wantN {
			t.Errorf("%q with %q: got %q with %q (%d bytes), want %q with %q (%d bytes)",
				text, d, got.String(), gotTags, gotN, want.String(), wantTags, wantN)
		}
		if _, err := fasttemplate.NewTemplate(text, d[0], d[1]); unclosed != (err != nil) {
			t.Errorf("%q with %q: unclosed is %v, fasttemplate: %v", text, d, unclosed, err)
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

// stepsCase is a page, executed with a stash, and its output.
type stepsCase struct {
	name, page string
	stash      Stash
	want       string
}

// stepsUser is a struct in the stash of the cases with dotted names.
type stepsUser struct{ Name string }

var stepsCases = []stepsCase{
	{name: "values", page: "a${x}b${y}c", stash: Stash{"x": "X", "y": []byte("Y")}, want: "aXbYc"},
	{name: "call before an unclosed tag", page: "${If(true, `A`)}x${b", stash: Stash{}, want: "Ax${b"},
	{name: "same field twice", page: "${u.Name}-${u.Name}", stash: Stash{"u": stepsUser{"N"}}, want: "N-N"},
	{name: "same call twice", page: "${If(c, `x`)}-${If(c, `x`)}", stash: Stash{"c": true}, want: "x-x"},
	{name: "empty page", page: "", stash: Stash{}, want: ""},
}

// TestSteps checks the output of a page, executed through its steps, and the
// number of bytes Exec returns.
func TestSteps(t *testing.T) {
	for _, c := range stepsCases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"page.htm": c.page})
			var out strings.Builder
			n, err := newIn(t, root, tagsPair).Exec(&out, "page", c.stash)
			if err != nil || out.String() != c.want || n != int64(len(c.want)) {
				t.Errorf("got %q, %d, %v; want %q", out.String(), n, err, c.want)
			}
		})
	}
}

// writeOnly is a writer without a WriteString method, such as a gzip.Writer.
type writeOnly struct{}

func (writeOnly) Write(p []byte) (int, error) { return len(p), nil }

// TestStepsWriteOnly checks that the pieces of text are written to a writer
// without a WriteString method without copying them. The values are []byte,
// because a string is copied by such a writer.
func TestStepsWriteOnly(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "${a}x${b}y"})
	tpls := newIn(t, root, tagsPair)
	stash := Stash{"a": []byte("A"), "b": []byte("B")}
	if _, err := tpls.Exec(writeOnly{}, "page", stash); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(100, func() { _, _ = tpls.Exec(writeOnly{}, "page", stash) }); allocs != 0 {
		t.Errorf("got %v allocations, want 0", allocs)
	}
}

// TestStepsConcurrent executes a page with a repeated field and a call in many
// goroutines at once; with -race it checks that the shared steps are only
// read.
func TestStepsConcurrent(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "${u.Name} ${If(c, `x`)} ${u.Name}"})
	tpls := newIn(t, root, tagsPair)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 50 {
				var out strings.Builder
				_, err := tpls.Exec(&out, "page", Stash{"u": stepsUser{"N"}, "c": true})
				if err != nil || out.String() != "N x N" {
					t.Errorf("got %q, %v", out.String(), err)
					return
				}
			}
		})
	}
	wg.Wait()
}

// errStepsWrite is the error of failWriter.
var errStepsWrite = errors.New("write failed")

// failWriter writes at most `left` bytes and then fails.
type failWriter struct{ left int }

func (w *failWriter) Write(p []byte) (int, error) {
	if len(p) > w.left {
		n := w.left
		w.left = 0
		return n, errStepsWrite
	}
	w.left -= len(p)
	return len(p), nil
}

// writeErrCase is a stash of the page `abc${x}def`, a writer, which fails
// after `left` bytes, and the number of bytes Exec has to return.
type writeErrCase struct {
	name  string
	stash Stash
	left  int
	want  int64
}

var writeErrCases = []writeErrCase{
	{name: "while writing a piece", stash: Stash{"x": []byte("X")}, left: 3, want: 3},
	{name: "while writing a value", left: 100, want: 5, stash: Stash{"x": TagFunc(func(w io.Writer, _ string) (int, error) {
		n, _ := io.WriteString(w, "XY")
		return n, errStepsWrite
	})}},
}

// TestStepsWriteError checks that a failed write, of a piece or of the value
// of a tag, stops the execution and Exec returns the bytes written and the
// error.
func TestStepsWriteError(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "abc${x}def"})
	tpls := newIn(t, root, tagsPair)
	for _, c := range writeErrCases {
		t.Run(c.name, func(t *testing.T) {
			n, err := tpls.Exec(&failWriter{left: c.left}, "page", c.stash)
			if n != c.want || !errors.Is(err, errStepsWrite) {
				t.Errorf("got %d, %v; want %d, %v", n, err, c.want, errStepsWrite)
			}
		})
	}
}
