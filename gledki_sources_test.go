package gledki

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/gommon/log"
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
		sources: []sourceFile{{at("2026-12-17T12:55:03.123456789Z"), 112, "page", "page.htm"}}},
	{name: "three sources", tags: tagsPair, sources: []sourceFile{
		{at("2026-12-17T12:55:03.123456789Z"), 112, "invoices_invoice", "invoices_invoice.htm"},
		{at("2026-12-10T08:11:40.5Z"), 2210, "layouts/default", "../common/layouts/default.htm"},
		{at("2026-12-16T19:02:11.25Z"), 9120, "partials/invoices_new", "partials/invoices_new.htm"},
	}},
	{name: "path with spaces", tags: tagsPair,
		sources: []sourceFile{{at("2026-12-17T12:55:03Z"), 7, "partials/my menu", "partials/my menu.htm"}}},
	{name: "other tags", tags: [2]string{"{{", "}}"},
		sources: []sourceFile{{at("2026-12-17T12:55:03Z"), 7, "page", "page.htm"}}},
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
				if !s.modTime.Equal(w.modTime) || s.size != w.size || s.name != w.name || s.path != w.path {
					t.Errorf("source %d: got %v, want %v", i, s, w)
				}
			}
		})
	}
	header, _ := formatHeader(tagsPair, headerCases[0].sources)
	if want := "${# gledki 1\n2026-12-17T12:55:03.123456789Z 112 page: page.htm\n}\n"; header != want {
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
	{name: "bad time", data: "${# gledki 1\nyesterday 1 a: a.htm\n}\nx"},
	{name: "bad size", data: "${# gledki 1\n2026-12-17T12:55:03Z big a: a.htm\n}\nx"},
	{name: "no end", data: "${# gledki 1\n2026-12-17T12:55:03Z 1 a: a.htm"},
	{name: "no path", data: "${# gledki 1\n2026-12-17T12:55:03Z 1\n}\nx"},
	{name: "no name", data: "${# gledki 1\n2026-12-17T12:55:03Z 1 a.htm\n}\nx"},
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

// TestHeaderRefusesFile checks that a name or a path, which would break the
// header, is not written.
func TestHeaderRefusesFile(t *testing.T) {
	for _, file := range [][2]string{{"a\nb", "x"}, {"a}b", "x"}, {"a: b", "x"}, {"a", "a\nb.htm"}, {"a", "a}b.htm"}} {
		if _, err := formatHeader(tagsPair, []sourceFile{{at("2026-12-17T12:55:03Z"), 1, file[0], file[1]}}); err == nil {
			t.Errorf("%q: no error", file)
		}
	}
}

// staleFiles are the template files of TestStale, in the second root `b`:
// a page with a wrapper and an include, which includes another file.
var staleFiles = map[string]string{
	"b/page.htm":   "${wrapper layout}P${include part}",
	"b/layout.htm": "L${content}",
	"b/part.htm":   "A${include sub}",
	"b/sub.htm":    "S",
}

// staleCase is a change of the template files after the first execution and
// the output, which a new Gledki (a new process) has to give after it.
type staleCase struct {
	name   string
	change func(tb testing.TB, dir string)
	want   string
}

// rewrite writes `content` to the file `name` in `dir` and gives it the
// modification time `mtime`, so that a change is not lost in a coarse clock.
func rewrite(tb testing.TB, dir, name, content string, mtime time.Time) {
	tb.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		tb.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		tb.Fatal(err)
	}
}

// later is a modification time after the first execution.
var later = time.Now().Add(time.Hour)

var staleCases = []staleCase{
	{name: "main changed", want: "LQAS",
		change: func(tb testing.TB, dir string) {
			rewrite(tb, dir, "b/page.htm", "${wrapper layout}Q${include part}", later)
		}},
	{name: "wrapper changed", want: "MPAS",
		change: func(tb testing.TB, dir string) { rewrite(tb, dir, "b/layout.htm", "M${content}", later) }},
	{name: "included changed", want: "LPBS",
		change: func(tb testing.TB, dir string) { rewrite(tb, dir, "b/part.htm", "B${include sub}", later) }},
	{name: "included in included changed", want: "LPAXY",
		change: func(tb testing.TB, dir string) { rewrite(tb, dir, "b/sub.htm", "XY", later) }},
	{name: "same size, other content", want: "LPAT",
		change: func(tb testing.TB, dir string) { rewrite(tb, dir, "b/sub.htm", "T", later) }},
	{name: "new content, older time", want: "LPAT",
		change: func(tb testing.TB, dir string) {
			rewrite(tb, dir, "b/sub.htm", "T", time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC))
		}},
	{name: "same path in an earlier root", want: "LPC",
		change: func(tb testing.TB, dir string) { rewrite(tb, dir, "a/part.htm", "C", later) }},
	{name: "same path, time and size in an earlier root", want: "LPBS",
		change: func(tb testing.TB, dir string) {
			info, err := os.Stat(filepath.Join(dir, "b/part.htm"))
			if err != nil {
				tb.Fatal(err)
			}
			rewrite(tb, dir, "a/part.htm", "B${include sub}", info.ModTime())
		}},
	{name: "nothing changed", want: "LPAS", change: func(testing.TB, string) {}},
}

// TestStale checks that a compiled file is made again in a new process, when
// one of its template files is different, and only then.
func TestStale(t *testing.T) {
	for _, c := range staleCases {
		t.Run(c.name, func(t *testing.T) {
			dir := makeTree(t, staleFiles, nil)
			if err := os.MkdirAll(filepath.Join(dir, "a"), 0o750); err != nil {
				t.Fatal(err)
			}
			if got := execute(t, newWithRoots(t, dir, "a", "b"), "page", Stash{}); got != "LPAS" {
				t.Fatalf("first: got %q", got)
			}
			compiled := filepath.Join(dir, "a/page.htm"+CompiledSuffix)
			before, err := os.Stat(compiled)
			if err != nil {
				t.Fatal(err)
			}
			c.change(t, dir)
			if got := execute(t, newWithRoots(t, dir, "a", "b"), "page", Stash{}); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			after, err := os.Stat(compiled)
			if err != nil {
				t.Fatal(err)
			}
			// A compiled file is replaced through a new file (see storeCompiled).
			if rewritten := !os.SameFile(before, after); rewritten != (c.name != "nothing changed") {
				t.Errorf("the compiled file was rewritten: %v", rewritten)
			}
		})
	}
}

// TestDeletedInclude checks that a deleted included file is an error with the
// file and the line of the include, as when the template is compiled first.
func TestDeletedInclude(t *testing.T) {
	dir := makeTree(t, staleFiles, nil)
	execute(t, newWithRoots(t, dir, "b"), "page", Stash{})
	if err := os.Remove(filepath.Join(dir, "b/sub.htm")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	_, err := newWithRoots(t, dir, "b").Exec(&out, "page", Stash{})
	if err == nil || !strings.Contains(err.Error(), "part.htm, line 1: include sub") {
		t.Errorf("got %v", err)
	}
}

// oldCompiledCase is a compiled file, whose compiled text "OLD" must not be
// used: `data` makes it from the source file of the page.
type oldCompiledCase struct {
	name string
	tags [2]string
	data func(page sourceFile) string
}

var oldCompiledCases = []oldCompiledCase{
	{name: "no header", tags: tagsPair, data: func(sourceFile) string { return "OLD" }},
	{name: "other version", tags: tagsPair, data: func(sourceFile) string { return "${# gledki 2\n}\nOLD" }},
	{name: "broken header", tags: tagsPair, data: func(sourceFile) string { return "${# gledki 1\nbroken\n}\nOLD" }},
	{name: "source out of the roots", tags: tagsPair, data: func(page sourceFile) string {
		h, _ := formatHeader(tagsPair, []sourceFile{page, {page.modTime, page.size, "../x", "../x.htm"}})
		return h + "OLD"
	}},
	{name: "other tags", tags: [2]string{"{{", "}}"}, data: func(page sourceFile) string {
		h, _ := formatHeader(tagsPair, []sourceFile{page})
		return h + "OLD"
	}},
}

// TestOldCompiled checks that a compiled file without a usable header is made
// again from the template files, with a header.
func TestOldCompiled(t *testing.T) {
	for _, c := range oldCompiledCases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"page.htm": c.tags[0] + "title" + c.tags[1]})
			info, err := os.Stat(filepath.Join(root, "page.htm"))
			if err != nil {
				t.Fatal(err)
			}
			compiled := filepath.Join(root, "page.htm"+CompiledSuffix)
			data := c.data(sourceFile{info.ModTime(), info.Size(), "page", "page.htm"})
			if err := os.WriteFile(compiled, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := execute(t, newIn(t, root, c.tags), "page", Stash{"title": "N"}); got != "N" {
				t.Errorf("got %q", got)
			}
			written, _ := os.ReadFile(compiled)
			if _, _, ok := parseHeader(c.tags, string(written)); !ok {
				t.Errorf("the new compiled file has no header: %q", written)
			}
		})
	}
}

// TestCompiledNotWritable checks that a page is shown and a warning is logged,
// when its compiled file cannot be written.
func TestCompiledNotWritable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes in every folder")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "${title}"})
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o750) })
	tpls := newIn(t, root, tagsPair)
	var logged strings.Builder
	tpls.Logger = log.New("test")
	tpls.Logger.SetOutput(&logged)
	tpls.Logger.SetLevel(log.WARN)
	if got := execute(t, tpls, "page", Stash{"title": "N"}); got != "N" {
		t.Errorf("got %q", got)
	}
	if !strings.Contains(logged.String(), "compiled file") || !strings.Contains(logged.String(), "page.htm"+CompiledSuffix) {
		t.Errorf("no warning with the compiled file: %q", logged.String())
	}
}

// TestCompileSameText checks that Compile returns the same compiled text,
// without the header, when the template is compiled and when it is read from
// its compiled file.
func TestCompileSameText(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "A ${include part}", "part.htm": "${x}"})
	first, err := newIn(t, root, tagsPair).Compile("page")
	if err != nil {
		t.Fatal(err)
	}
	second, err := newIn(t, root, tagsPair).Compile("page")
	if err != nil || first != second || strings.Contains(second, "# gledki") {
		t.Errorf("got %q and %q, %v", first, second, err)
	}
}

// TestInMemoryNoDisk checks that a template in memory is executed without
// touching the disk: it works even after its files are deleted.
func TestInMemoryNoDisk(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "A ${include part}", "part.htm": "${x}"})
	tpls := newIn(t, root, tagsPair)
	first := execute(t, tpls, "page", Stash{"x": "1"})
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if err := os.Remove(filepath.Join(root, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if second := execute(t, tpls, "page", Stash{"x": "1"}); second != first {
		t.Errorf("got %q, want %q", second, first)
	}
}

// TestFirstUseConcurrent checks that many goroutines, which use a template for
// the first time at once, all get the right output and leave a whole compiled
// file with both its sources.
func TestFirstUseConcurrent(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"page.htm": "${include part}${title}", "part.htm": "P"})
	tpls := newIn(t, root, tagsPair)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			var out strings.Builder
			if _, err := tpls.Exec(&out, "page", Stash{"title": "N"}); err != nil || out.String() != "PN" {
				t.Errorf("got %q, %v", out.String(), err)
			}
		})
	}
	wg.Wait()
	data, _ := os.ReadFile(filepath.Join(root, "page.htm"+CompiledSuffix))
	if sources, _, ok := parseHeader(tagsPair, string(data)); !ok || len(sources) != 2 {
		t.Errorf("got %v, %v from %q", sources, ok, data)
	}
}

// loadedCase is a Gledki, which has read the template file part.htm in memory
// before it was changed on disk, and compiles `page` after the change.
type loadedCase struct {
	name      string
	loadFiles bool   // New reads all the files
	first     string // the page executed before the change, or ""
	page      string
}

var loadedCases = []loadedCase{
	{name: "main read by New", loadFiles: true, page: "part"},
	{name: "included read by New", loadFiles: true, page: "b"},
	{name: "included read for another page", first: "a", page: "b"},
	{name: "wrapper read for another page", first: "wrapped", page: "wrapped2"},
}

// TestChangedAfterLoad checks that a compiled file, made from a text, which was
// read in memory before its template file was changed, is made again in a new
// process: its header must have the time of the text in it, not of the file now.
func TestChangedAfterLoad(t *testing.T) {
	for _, c := range loadedCases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				"a.htm": "${include part}", "b.htm": "${include part}", "part.htm": "OLD${content}",
				"wrapped.htm": "${wrapper part}", "wrapped2.htm": "${wrapper part}",
			})
			tpls, err := New([]string{root}, filesExt, tagsPair, c.loadFiles)
			if err != nil {
				t.Fatal(err)
			}
			if c.first != "" {
				execute(t, tpls, c.first, Stash{})
			}
			rewrite(t, root, "part.htm", "NEW${content}", later)
			if got := execute(t, tpls, c.page, Stash{}); got != "OLD" {
				t.Fatalf("same process: got %q, want the text in memory", got)
			}
			if got := execute(t, newIn(t, root, tagsPair), c.page, Stash{}); got != "NEW" {
				t.Errorf("new process: got %q, want %q", got, "NEW")
			}
		})
	}
}

// sitesFiles are the template files of two sites with common templates: each
// site has only its own menu. Both menus have the same size.
var sitesFiles = map[string]string{
	"common/page.htm":            "${include menu}${include partials/form}",
	"common/partials/form.htm":   "|F",
	"sites/слово.бг/menu.htm":    "SLOVO",
	"sites/example.com/menu.htm": "EXMPL",
}

// makeSites makes the [sitesFiles] in a new folder, all with the same time, as
// after unpacking an archive, and returns the folder.
func makeSites(tb testing.TB) string {
	tb.Helper()
	dir := makeTree(tb, nil, nil)
	for name, content := range sitesFiles {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			tb.Fatal(err)
		}
		rewrite(tb, dir, name, content, at("2026-12-17T12:55:03Z"))
	}
	return dir
}

// compiledIn returns the compiled files in `dir` and its folders: their paths
// relative to it, with their FileInfo.
func compiledIn(tb testing.TB, dir string) map[string]os.FileInfo {
	tb.Helper()
	found := map[string]os.FileInfo{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, filesExt+CompiledSuffix) {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		found[rel], err = d.Info()
		return err
	})
	if err != nil {
		tb.Fatal(err)
	}
	return found
}

// TestCompiledInFirstRoot checks that every site writes its compiled files only
// in its first root, also in a folder, which is missing there, and that the
// next processes use them.
func TestCompiledInFirstRoot(t *testing.T) {
	dir := makeSites(t)
	var before map[string]os.FileInfo
	for process := range 3 {
		for site, want := range map[string]string{"слово.бг": "SLOVO|F", "example.com": "EXMPL|F"} {
			tpls := newWithRoots(t, dir, "sites/"+site, "common")
			if got := execute(t, tpls, "page", Stash{}); got != want {
				t.Errorf("process %d: got %q, want %q", process, got, want)
			}
			if got := execute(t, tpls, "partials/form", Stash{}); got != "|F" {
				t.Errorf("process %d: got %q", process, got)
			}
		}
		after := compiledIn(t, dir)
		for _, name := range []string{
			"sites/слово.бг/page.htmc", "sites/слово.бг/partials/form.htmc",
			"sites/example.com/page.htmc", "sites/example.com/partials/form.htmc",
		} {
			if after[name] == nil {
				t.Fatalf("process %d: no %s in %v", process, name, after)
			}
			if before != nil && !os.SameFile(before[name], after[name]) {
				t.Errorf("process %d: %s was written again", process, name)
			}
		}
		if len(after) != 4 {
			t.Errorf("process %d: got %v, want 4 compiled files", process, after)
		}
		before = after
	}
}

// TestSameFirstRoot checks that two sites, whose first root is the same, never
// show the menu of the other, although they write the same compiled file and
// both menus have the same time and size.
func TestSameFirstRoot(t *testing.T) {
	dir := makeSites(t)
	for process := range 2 {
		for site, want := range map[string]string{"слово.бг": "SLOVO|F", "example.com": "EXMPL|F"} {
			tpls := newWithRoots(t, dir, "common", "sites/"+site)
			if got := execute(t, tpls, "page", Stash{}); got != want {
				t.Errorf("process %d: got %q, want %q", process, got, want)
			}
		}
	}
}

// TestHeaderPaths checks that the paths in the header are relative to the
// folder of the compiled file, so that a person can follow them from it.
func TestHeaderPaths(t *testing.T) {
	dir := makeSites(t)
	tpls := newWithRoots(t, dir, "sites/слово.бг", "common")
	for path, want := range map[string][]string{
		"page":          {"../../common/page.htm", "menu.htm", "../../common/partials/form.htm"},
		"partials/form": {"../../../common/partials/form.htm"},
	} {
		execute(t, tpls, path, Stash{})
		data, err := os.ReadFile(filepath.Join(dir, "sites/слово.бг", path+filesExt+CompiledSuffix))
		if err != nil {
			t.Fatal(err)
		}
		sources, _, _ := parseHeader(tpls.Tags, string(data))
		got := make([]string, len(sources))
		for i, s := range sources {
			got[i] = s.path
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
}

// TestMovedRoots checks that the compiled files are still used, when the folder
// with all the roots is moved.
func TestMovedRoots(t *testing.T) {
	dir := makeSites(t)
	execute(t, newWithRoots(t, dir, "sites/слово.бг", "common"), "page", Stash{})
	before := compiledIn(t, dir)
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if got := execute(t, newWithRoots(t, moved, "sites/слово.бг", "common"), "page", Stash{}); got != "SLOVO|F" {
		t.Errorf("got %q", got)
	}
	const name = "sites/слово.бг/page.htmc"
	if after := compiledIn(t, moved); before[name] == nil || !os.SameFile(before[name], after[name]) {
		t.Errorf("%s was not used: %v, %v", name, before, after)
	}
}

// nestedRootsCase is a compiled file, made with the roots `before`, and a new
// process with the roots `after`, in which the included name is another file.
// A root is inside another one, so the old file is still in the roots, with
// another name.
type nestedRootsCase struct {
	name          string
	files         map[string]string
	before, after []string
	added         string // a file made between the two processes, or ""
}

var nestedRootsCases = []nestedRootsCase{
	{name: "another theme inside the first root",
		files: map[string]string{
			"common/page.htm": "${include menu}", "own/winter/menu.htm": "OLD", "own/summer/menu.htm": "NEW"},
		before: []string{"own", "own/winter", "common"}, after: []string{"own", "own/summer", "common"}},
	{name: "two sites with the same first root",
		files: map[string]string{
			"theme/page.htm": "${include menu}", "site/shared/menu.htm": "OLD", "site/menu.htm": "NEW"},
		before: []string{"theme", "site/shared", "site"}, after: []string{"theme", "site"}},
	{name: "new file in an earlier root", added: "theme/site/menu.htm",
		files:  map[string]string{"theme/page.htm": "${include site/menu}", "root/site/menu.htm": "OLD"},
		before: []string{"theme", "root/site", "root"}, after: []string{"theme", "root/site", "root"}},
	{name: "another wrapper",
		files: map[string]string{
			"common/page.htm": "${wrapper menu}", "own/winter/menu.htm": "OLD${content}", "own/summer/menu.htm": "NEW${content}"},
		before: []string{"own", "own/winter", "common"}, after: []string{"own", "own/summer", "common"}},
}

// TestNestedRoots checks that a compiled file is made again, when an included
// name is now another file, also when the old file is still in the roots.
func TestNestedRoots(t *testing.T) {
	for _, c := range nestedRootsCases {
		t.Run(c.name, func(t *testing.T) {
			dir := makeTree(t, c.files, nil)
			if got := execute(t, newWithRoots(t, dir, c.before...), "page", Stash{}); got != "OLD" {
				t.Fatalf("before: got %q", got)
			}
			if c.added != "" {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, c.added)), 0o750); err != nil {
					t.Fatal(err)
				}
				rewrite(t, dir, c.added, "NEW", later)
			}
			if got := execute(t, newWithRoots(t, dir, c.after...), "page", Stash{}); got != "NEW" {
				t.Errorf("after: got %q, want %q", got, "NEW")
			}
		})
	}
}

// TestMadeFolder checks that a folder, made in the first root, is open for the
// other users of the system, as far as the umask allows it: when it is closed
// for them, a template file, which is only in the next root, is an error.
func TestMadeFolder(t *testing.T) {
	dir := makeSites(t)
	execute(t, newWithRoots(t, dir, "sites/слово.бг", "common"), "partials/form", Stash{})
	made, err := os.Stat(filepath.Join(dir, "sites/слово.бг/partials"))
	if err != nil {
		t.Fatal(err)
	}
	open := filepath.Join(dir, "open")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(open)
	if err != nil {
		t.Fatal(err)
	}
	if made.Mode() != want.Mode() {
		t.Errorf("got %v, want %v", made.Mode(), want.Mode())
	}
}
