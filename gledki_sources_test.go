package gledki

import (
	"testing"
	"time"
)

// headerCase is a list of sources, written in the header of a compiled file
// with the delimiters `tags` and read back.
type headerCase struct {
	name    string
	tags    [2]string
	sources []sourceFile
}

// at returns the time `s` in RFC 3339 with nanoseconds, for the cases.
func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return t
}

var headerCases = []headerCase{
	{name: "one source", tags: tagsPair,
		sources: []sourceFile{{at("2026-12-17T12:55:03.123456789Z"), 112, "page.htm"}}},
	{name: "three sources", tags: tagsPair, sources: []sourceFile{
		{at("2026-12-17T12:55:03.123456789Z"), 112, "invoices_invoice.htm"},
		{at("2026-12-10T08:11:40.5Z"), 2210, "layouts/default.htm"},
		{at("2026-12-16T19:02:11.25Z"), 9120, "partials/invoices_new.htm"},
	}},
	{name: "path with spaces", tags: tagsPair,
		sources: []sourceFile{{at("2026-12-17T12:55:03Z"), 7, "partials/my menu.htm"}}},
	{name: "other tags", tags: [2]string{"{{", "}}"},
		sources: []sourceFile{{at("2026-12-17T12:55:03Z"), 7, "page.htm"}}},
}

// TestHeader writes the sources of each case into a header, reads them back
// and checks that the compiled text after the header stays as it is.
func TestHeader(t *testing.T) {
	for _, c := range headerCases {
		t.Run(c.name, func(t *testing.T) {
			header, err := formatHeader(c.tags, c.sources)
			if err != nil {
				t.Fatal(err)
			}
			sources, text, ok := parseHeader(c.tags, header+"TEXT")
			if !ok || text != "TEXT" || len(sources) != len(c.sources) {
				t.Fatalf("got %v, %q, %v from %q", sources, text, ok, header)
			}
			for i, s := range sources {
				w := c.sources[i]
				if !s.modTime.Equal(w.modTime) || s.size != w.size || s.path != w.path {
					t.Errorf("source %d: got %v, want %v", i, s, w)
				}
			}
		})
	}
	header, _ := formatHeader(tagsPair, headerCases[0].sources)
	if want := "${# gledki 1\n2026-12-17T12:55:03.123456789Z 112 page.htm\n}\n"; header != want {
		t.Errorf("got %q, want %q", header, want)
	}
}

// brokenCase is the start of a compiled file, whose header cannot be used.
type brokenCase struct {
	name, data string
}

var brokenCases = []brokenCase{
	{name: "no header", data: "<p>x</p>"},
	{name: "other version", data: "${# gledki 2\n}\nx"},
	{name: "bad time", data: "${# gledki 1\nyesterday 1 a.htm\n}\nx"},
	{name: "bad size", data: "${# gledki 1\n2026-12-17T12:55:03Z big a.htm\n}\nx"},
	{name: "no end", data: "${# gledki 1\n2026-12-17T12:55:03Z 1 a.htm"},
	{name: "no path", data: "${# gledki 1\n2026-12-17T12:55:03Z 1\n}\nx"},
}

// TestBrokenHeader checks that a header, which is missing, of another version
// or broken, is not used.
func TestBrokenHeader(t *testing.T) {
	for _, c := range brokenCases {
		t.Run(c.name, func(t *testing.T) {
			if sources, text, ok := parseHeader(tagsPair, c.data); ok {
				t.Errorf("got %v, %q, true", sources, text)
			}
		})
	}
}

// TestHeaderRefusesPath checks that a path, which would break the header, is
// not written.
func TestHeaderRefusesPath(t *testing.T) {
	for _, path := range []string{"a\nb.htm", "a}b.htm"} {
		if _, err := formatHeader(tagsPair, []sourceFile{{at("2026-12-17T12:55:03Z"), 1, path}}); err == nil {
			t.Errorf("%q: no error", path)
		}
	}
}
