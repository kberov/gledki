package gledki

import (
	"io"
	"slices"
	"strings"
	"testing"
)

// stringWriterRecorder is a writer, which implements [io.StringWriter] and
// remembers what was written with Write and what with WriteString.
type stringWriterRecorder struct {
	out          strings.Builder
	written      []string
	writtenAsStr []string
}

func (r *stringWriterRecorder) Write(p []byte) (int, error) {
	r.written = append(r.written, string(p))
	return r.out.Write(p)
}

func (r *stringWriterRecorder) WriteString(s string) (int, error) {
	r.writtenAsStr = append(r.writtenAsStr, s)
	return r.out.WriteString(s)
}

// TestExecuteWritesStringsWithoutCopy checks that a string value is written
// with WriteString, when the writer has it, so that it is not copied into a
// new []byte.
func TestExecuteWritesStringsWithoutCopy(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "${a}${b}${c}${missing}"})
	tpls := newIn(t, root, tagsPair)
	tpls.Stash = Stash{
		"a": "1",
		"b": []byte("2"),
		"c": TagFunc(func(w io.Writer, _ string) (int, error) { return w.Write([]byte("3")) }),
	}
	out := &stringWriterRecorder{}
	n, err := tpls.Execute(out, "page")
	if err != nil || n != 3 || out.out.String() != "123" {
		t.Fatalf("got %q, %d, %v", out.out.String(), n, err)
	}
	if !slices.Contains(out.writtenAsStr, "1") {
		t.Errorf("the string value must be written with WriteString: %q", out.writtenAsStr)
	}
	if slices.Contains(out.written, "1") {
		t.Errorf("the string value must not be written with Write: %q", out.written)
	}
}

// TestExecuteUnknownValueType checks that a value of an unexpected type
// panics, as in fasttemplate.
func TestExecuteUnknownValueType(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "${a}"})
	tpls := newIn(t, root, tagsPair)
	tpls.Stash = Stash{"a": true}
	var out strings.Builder
	expectPanic(t, func() { _, _ = tpls.Execute(&out, "page") })
}

// secret is a struct with a value, which must not appear in a message.
type secret struct{ Password string }

// unwritableCase is one case of [TestWriteValuePanicHidesValue]: a value,
// which cannot be written, and how the panic must show its type.
type unwritableCase struct {
	name  string
	value any
	want  string
}

// unwritableCases are the cases of [TestWriteValuePanicHidesValue].
var unwritableCases = []unwritableCase{
	{"pointer to a struct", &secret{"hunter2"}, "type=*gledki.secret."},
	{"struct", secret{"hunter2"}, "type=gledki.secret."},
	{"named string", code("hunter2"), "type=gledki.code."},
	{"bool", true, "type=bool."},
}

// TestWriteValuePanicHidesValue checks that the panic with a value, which
// cannot be written, shows its type, but not the value itself.
func TestWriteValuePanicHidesValue(t *testing.T) {
	for _, c := range unwritableCases {
		t.Run(c.name, func(t *testing.T) {
			msg := panicMessage(func() { _, _ = writeValue(io.Discard, "t", c.value) })
			if want := `tag="t" contains unexpected value ` + c.want; !strings.Contains(msg, want) {
				t.Errorf("the panic must contain %q, got %q", want, msg)
			}
			if strings.Contains(msg, "hunter2") {
				t.Errorf("the panic shows the value: %q", msg)
			}
		})
	}
}

// TestFtExecNumberPanics checks that a number still panics in FtExecString,
// because it is executed by fasttemplate and not with [writeValue].
func TestFtExecNumberPanics(t *testing.T) {
	tpls := newIn(t, t.TempDir(), tagsPair)
	expectPanic(t, func() { _ = tpls.FtExecString("${a}", Stash{"a": 42}) })
}
