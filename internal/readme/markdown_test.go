package main

import (
	"strings"
	"testing"
)

func TestDocMarkdown(t *testing.T) {
	got, err := docMarkdown("testdata/demo", "example.com/demo")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Usage\n",
		"Call [Run], [fmt.Println] or see [demo](https://pkg.go.dev/example.com/demo); write `x` with ${x}.\n" +
			"The type [Demo](https://pkg.go.dev/example.com/demo#Demo) is not the package [demo](https://pkg.go.dev/example.com/demo).\n",
		"\n[Run]: https://pkg.go.dev/example.com/demo#Run\n",
		"\n[fmt.Println]: https://pkg.go.dev/fmt#Println\n",
		"\t${If(a, `b`)}",
		"Delete the `*.htmc` and `a_b` files, a\\_b and 2\\*3.",
		"\nWrapped lines stay\nas they are in the source, `also\ncode` across lines. # 1 is not a heading in Markdown.\n",
		"\n  - two, which goes on\n    in the next line\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	for _, bad := range []string{"{#", "\\`"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q in:\n%s", bad, got)
		}
	}
	t.Log("Dokumentation:\n" + got)
}

func TestExampleHeading(t *testing.T) {
	for name, want := range map[string]string{
		"If":                    "If",
		"Gledki_Exec":           "Gledki.Exec",
		"Gledki_Execute_simple": "Gledki.Execute (Simple)",
		"New_err":               "New (Err)",
		"_condition":            "Package (Condition)",
		"":                      "Package",
	} {
		if got := exampleHeading(name); got != want {
			t.Errorf("exampleHeading(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestExamplesMarkdown(t *testing.T) {
	got, err := examplesMarkdown("testdata/demo")
	if err != nil {
		t.Fatal(err)
	}
	want := "### Run\n\n```go\ndemo.Run()\nfmt.Println(\"ran\")\n```\n\nOutput:\n\n```text\nran\n```\n\n" +
		"### Package (More)\n\nMore shows more.\n\n```go\nfmt.Println(\"more\")\n```\n\nOutput:\n\n```text\nmore\n```\n\n" +
		"### Run (Quick)\n\n```go\nfmt.Println(\"quick\")\n```\n\nOutput:\n\n```text\nquick\n```\n\n" +
		"### Run (Raw)\n\n```go\nfmt.Print(`a\n\tb\n`)\n```\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
