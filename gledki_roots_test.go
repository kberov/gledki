package gledki

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// BenchmarkFirstExec measures what a new process pays for the first page: a
// new Gledki and one Exec of a page with an include, whose compiled file is
// already on disk, as for the second run of a CGI program.
func BenchmarkFirstExec(b *testing.B) {
	root := b.TempDir()
	writeFiles(b, root, map[string]string{"page.htm": "<p>${include part}</p>", "part.htm": "${title}"})
	stash := Stash{"title": "T"}
	if _, err := newIn(b, root, tagsPair).Exec(io.Discard, "page", stash); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		tpls, err := New([]string{root}, filesExt, tagsPair, false)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = tpls.Exec(io.Discard, "page", stash); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkFirstExecCalls is BenchmarkFirstExec for a page with 40 different
// calls: their tag contents are parsed again in every new process.
func BenchmarkFirstExecCalls(b *testing.B) {
	root := b.TempDir()
	var page strings.Builder
	stash := Stash{"title": "T"}
	for i := range 20 {
		fmt.Fprintf(&page, "${IfElse(c%d, `да`, `не`)} ${If(c%d, Exec(`part`))}\n", i, i)
		stash[fmt.Sprint("c", i)] = true
	}
	writeFiles(b, root, map[string]string{"page.htm": page.String(), "part.htm": "${title}"})
	if _, err := newIn(b, root, tagsPair).Exec(io.Discard, "page", stash); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		tpls, err := New([]string{root}, filesExt, tagsPair, false)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = tpls.Exec(io.Discard, "page", stash); err != nil {
			b.Fatal(err)
		}
	}
}

// tempMark in a path of a case is replaced by the temporary directory of the
// case, so that a case can name an absolute path.
const tempMark = "<temp>"

// makeTree makes the files and the symbolic links of a case in a new
// temporary directory and returns it. A path is relative to the directory;
// the folders are made as needed.
func makeTree(tb testing.TB, files, links map[string]string) string {
	tb.Helper()
	dir := tb.TempDir()
	for _, sub := range []string{"tpl", "out"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o750); err != nil {
			tb.Fatal(err)
		}
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	for link, target := range links {
		if err := os.Symlink(strings.ReplaceAll(target, tempMark, dir), filepath.Join(dir, link)); err != nil {
			tb.Fatal(err)
		}
	}
	return dir
}

// outsideCase is one case of [TestNothingOutside]: a tree with the root
// "tpl", the path, which the program executes, and the texts, which the
// error must contain. With loadFiles, New loads all files and must fail.
type outsideCase struct {
	name      string
	files     map[string]string
	links     map[string]string
	page      string
	stash     Stash
	loadFiles bool
	want      []string
}

// outsideCases are the paths out of the roots from the design.
var outsideCases = []outsideCase{
	{name: "relative up", files: map[string]string{"out/x.htm": "X"},
		page: "../out/x", want: []string{"../out/x"}},
	{name: "absolute outside", files: map[string]string{"out/x.htm": "X"},
		page: tempMark + "/out/x", want: []string{"/out/x", "absolute path"}},
	{name: "absolute inside", files: map[string]string{"tpl/x.htm": "X"},
		page: tempMark + "/tpl/x", want: []string{"/tpl/x", "absolute path"}},
	{name: "include with a slash", files: map[string]string{"tpl/page.htm": "${include /x}", "tpl/x.htm": "X"},
		page: "page", want: []string{"include /x", "line 1", "absolute path"}},
	{name: "wrapper with a slash", files: map[string]string{"tpl/page.htm": "${wrapper /x}body", "tpl/x.htm": "X"},
		page: "page", want: []string{"wrapper /x", "line 1", "absolute path"}},
	{name: "Exec with a slash", files: map[string]string{"tpl/page.htm": "${Exec(`/x`)}", "tpl/x.htm": "X"},
		page: "page", want: []string{"/x", "absolute path"}},
	{name: "sibling with the same start", files: map[string]string{"tpl-other/x.htm": "X"},
		page: tempMark + "/tpl-other/x", want: []string{"tpl-other/x"}},
	{name: "link out", files: map[string]string{"out/x.htm": "X"},
		links: map[string]string{"tpl/x.htm": "../out/x.htm"}, page: "x", want: []string{"x.htm"}},
	{name: "absolute link inside", files: map[string]string{"tpl/y.htm": "Y"},
		links: map[string]string{"tpl/x.htm": tempMark + "/tpl/y.htm"}, page: "x", want: []string{"x.htm"}},
	{name: "include up", files: map[string]string{"tpl/page.htm": "${include ../out/x}", "out/x.htm": "X"},
		page: "page", want: []string{"../out/x", "line 1"}},
	{name: "wrapper up", files: map[string]string{"tpl/page.htm": "${wrapper ../out/x}body", "out/x.htm": "X"},
		page: "page", want: []string{"../out/x", "line 1"}},
	{name: "Exec up", files: map[string]string{"tpl/page.htm": "${Exec(`../out/x`)}", "out/x.htm": "X"},
		page: "page", want: []string{"../out/x"}},
	{name: "Exec of a key", files: map[string]string{"tpl/page.htm": "${Exec(p)}", "out/x.htm": "X"},
		page: "page", stash: Stash{"p": "../out/x"}, want: []string{"../out/x"}},
	{name: "deep up", files: map[string]string{"out/x.htm": "X"},
		page: "partials/a/../../../out/x", want: []string{"partials/a/../../../out/x"}},
	{name: "back into the root", files: map[string]string{"tpl/x.htm": "X"},
		page: "../tpl/x", want: []string{"../tpl/x"}},
	{name: "loadFiles with a link out", files: map[string]string{"out/x.htm": "X"},
		links: map[string]string{"tpl/x.htm": "../out/x.htm"}, loadFiles: true, want: []string{"x.htm"}},
}

// TestNothingOutside checks that every path out of the roots is an error,
// which names the path, and that no compiled file appears outside.
func TestNothingOutside(t *testing.T) {
	for _, c := range outsideCases {
		t.Run(c.name, func(t *testing.T) {
			dir := makeTree(t, c.files, c.links)
			err := execOutside(t, dir, c)
			if err == nil {
				t.Fatal("no error")
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error must contain %q, got %q", want, err)
				}
			}
			for _, sub := range []string{"out", "tpl-other"} {
				if found, _ := filepath.Glob(filepath.Join(dir, sub, "*"+filesExt+CompiledSuffix)); len(found) > 0 {
					t.Errorf("compiled files outside the root: %v", found)
				}
			}
		})
	}
}

// execOutside makes a Gledki with the root "tpl" in `dir` and executes the
// page of the case `c`; it returns the error of New or of Exec.
func execOutside(tb testing.TB, dir string, c outsideCase) error {
	tb.Helper()
	tpls, err := New([]string{filepath.Join(dir, "tpl")}, filesExt, tagsPair, c.loadFiles)
	if err != nil || c.loadFiles {
		return err
	}
	tpls.Logger = logger
	var out strings.Builder
	_, err = tpls.Exec(&out, strings.ReplaceAll(c.page, tempMark, dir), c.stash)
	return err
}

// allowedCase is one case of [TestStillAllowed]: a tree, the roots in it
// (by default only "tpl"), the path, which the program executes, and the
// output.
type allowedCase struct {
	name  string
	files map[string]string
	links map[string]string
	roots []string
	page  string
	want  string
}

// allowedCases are the paths, which stay allowed.
var allowedCases = []allowedCase{
	{name: "dot dot inside", files: map[string]string{"tpl/ok.htm": "OK"}, page: "partials/../ok", want: "OK"},
	{name: "deep dot dot inside", files: map[string]string{"tpl/ok.htm": "OK"}, page: "partials/a/../../ok", want: "OK"},
	{name: "relative link", files: map[string]string{"tpl/ok.htm": "OK"},
		links: map[string]string{"tpl/x.htm": "ok.htm"}, page: "x", want: "OK"},
	{name: "with the extension", files: map[string]string{"a/y.htm": "A", "b/x.htm": "B"},
		roots: []string{"a", "b"}, page: "x.htm", want: "B"},
}

// TestStillAllowed checks the paths, which stay allowed.
func TestStillAllowed(t *testing.T) {
	for _, c := range allowedCases {
		t.Run(c.name, func(t *testing.T) {
			dir := makeTree(t, c.files, c.links)
			roots := c.roots
			if roots == nil {
				roots = []string{"tpl"}
			}
			tpls := newWithRoots(t, dir, roots...)
			if got := execute(t, tpls, c.page, Stash{}); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

// newWithRoots returns a new Gledki with the folders `roots` in `dir`.
func newWithRoots(tb testing.TB, dir string, roots ...string) *Gledki {
	tb.Helper()
	full := make([]string, len(roots))
	for i, r := range roots {
		full[i] = filepath.Join(dir, r)
	}
	tpls, err := New(full, filesExt, tagsPair, false)
	if err != nil {
		tb.Fatal(err)
	}
	tpls.Logger = logger
	return tpls
}

// TestRootsOfCallerChanged checks that a Gledki keeps its roots, when the
// program changes the slice, which it gave to New.
func TestRootsOfCallerChanged(t *testing.T) {
	dir := makeTree(t, map[string]string{"a/x.htm": "A", "b/x.htm": "B"}, nil)
	roots := []string{filepath.Join(dir, "a")}
	tpls, err := New(roots, filesExt, tagsPair, false)
	if err != nil {
		t.Fatal(err)
	}
	roots[0] = filepath.Join(dir, "b")
	if got := execute(t, tpls, "x", Stash{}); got != "A" {
		t.Fatalf("got %q, want %q", got, "A")
	}
}

// TestRootWithSlash checks that a root, given with a slash at the end, is used
// as without it.
func TestRootWithSlash(t *testing.T) {
	dir := makeTree(t, map[string]string{"a/x.htm": "A"}, nil)
	tpls, err := New([]string{filepath.Join(dir, "a") + "/"}, filesExt, tagsPair, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := execute(t, tpls, "x", Stash{}); got != "A" {
		t.Errorf("got %q, want %q", got, "A")
	}
}

// TestNoRoots checks that without roots every template is missing.
func TestNoRoots(t *testing.T) {
	tpls, err := New(nil, filesExt, tagsPair, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tpls.Exec(io.Discard, "x", Stash{}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want %v", err, fs.ErrNotExist)
	}
}

// TestRootsConcurrent executes templates from two roots in many goroutines
// at once; with -race it checks that the roots are used without a data race.
func TestRootsConcurrent(t *testing.T) {
	dir := makeTree(t, map[string]string{"a/x.htm": "A", "b/y.htm": "B"}, nil)
	tpls := newWithRoots(t, dir, "a", "b")
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 50 {
				for page, want := range map[string]string{"x": "A", "y": "B"} {
					var out strings.Builder
					if _, err := tpls.Exec(&out, page, Stash{}); err != nil || out.String() != want {
						t.Errorf("%s: got %q, %v", page, out.String(), err)
						return
					}
				}
			}
		})
	}
	wg.Wait()
}

// TestUnreadableIsError checks that a file, which cannot be read, in the
// first root is an error, and not a reason to take the file of the next
// root.
func TestUnreadableIsError(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	dir := makeTree(t, map[string]string{"a/x.htm": "A", "b/x.htm": "B"}, nil)
	if err := os.Chmod(filepath.Join(dir, "a/x.htm"), 0o000); err != nil {
		t.Fatal(err)
	}
	tpls := newWithRoots(t, dir, "a", "b")
	var out strings.Builder
	_, err := tpls.Exec(&out, "x", Stash{})
	if err == nil || !strings.Contains(err.Error(), "x.htm") || out.String() == "B" {
		t.Fatalf("want an error with x.htm, got %v and %q", err, out.String())
	}
}

// TestCompiledOnlyInRoots checks that a compiled file is neither written nor
// read through a folder in the root, which is a symbolic link to a folder
// outside.
func TestCompiledOnlyInRoots(t *testing.T) {
	dir := makeTree(t, map[string]string{"out/x.htm": "X"}, map[string]string{"tpl/sub": "../out"})
	tpls := newWithRoots(t, dir, "tpl")
	fullPath := filepath.Join(dir, "tpl/sub/x.htm")
	outside := filepath.Join(dir, "out/x.htm"+CompiledSuffix)

	if err := tpls.storeCompiled("sub/x.htm", "t", nil); err == nil {
		t.Error("storeCompiled returned no error")
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "out", "*"+CompiledSuffix)); len(matches) > 0 {
		t.Errorf("storeCompiled wrote outside the root: %v", matches)
	}

	if err := os.WriteFile(outside, []byte("stolen"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err := tpls.loadCompiled("sub/x.htm", fullPath, nil); err == nil {
		t.Errorf("loadCompiled read outside the root: %v", c)
	}
}

// TestCreateTemp checks that createTemp makes a new file with a new name
// from the pattern each time, readable only by its owner.
func TestCreateTemp(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	names := map[string]bool{}
	for range 2 {
		f, name, err := createTemp(r, ".", "x.*.htmc")
		if err != nil {
			t.Fatal(err)
		}
		info, err := f.Stat()
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(name, ".htmc") {
			t.Errorf("name %q does not end with .htmc", name)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("%s: permissions %o, want 600", name, perm)
		}
		names[name] = true
	}
	if len(names) != 2 {
		t.Errorf("two calls gave the same name: %v", names)
	}
}

// siteFiles is the tree of TestSitesAndThemes: sites with their own
// templates, a shared theme and the common templates. Each file contains its
// folder, so that a case sees where a template came from.
var siteFiles = map[string]string{
	"sites/слово.бг/index.htm":               "sites/слово.бг",
	"sites/слово.бг/themes/winter/index.htm": "sites/слово.бг/themes/winter",
	"sites/example.com/menu.htm":             "sites/example.com",
	"themes/winter/index.htm":                "themes/winter",
	"common/index.htm":                       "common",
	"common/menu.htm":                        "common",
}

// siteCase is a site with its roots, from the most specific to the most
// common, and the folders, from which its index and menu have to come.
type siteCase struct {
	site        string
	roots       []string
	index, menu string
}

var siteCases = []siteCase{
	{
		site:  "слово.бг",
		roots: []string{"sites/слово.бг/themes/winter", "sites/слово.бг", "themes/winter", "common"},
		index: "sites/слово.бг/themes/winter", menu: "common",
	},
	{
		site:  "example.com",
		roots: []string{"sites/example.com", "themes/winter", "common"},
		index: "themes/winter", menu: "sites/example.com",
	},
	{
		site:  "example.com without a theme",
		roots: []string{"sites/example.com", "common"},
		index: "common", menu: "sites/example.com",
	},
}

// TestSitesAndThemes checks that each name is looked for in all the roots in
// their order, so that a site takes its own template, else the one of its
// theme, else the common one.
func TestSitesAndThemes(t *testing.T) {
	dir := makeTree(t, siteFiles, nil)
	for _, c := range siteCases {
		t.Run(c.site, func(t *testing.T) {
			tpls := newWithRoots(t, dir, c.roots...)
			for page, want := range map[string]string{"index": c.index, "menu": c.menu} {
				if got := execute(t, tpls, page, Stash{}); got != want {
					t.Errorf("%s: got %q, want %q", page, got, want)
				}
			}
		})
	}
	t.Run("include from an earlier root", func(t *testing.T) {
		dir := makeTree(t, map[string]string{
			"templates/page.htm":     "${include menu}",
			"templates/menu.htm":     "templates",
			"themes/winter/menu.htm": "themes/winter",
		}, nil)
		tpls := newWithRoots(t, dir, "themes/winter", "templates")
		if got := execute(t, tpls, "page", Stash{}); got != "themes/winter" {
			t.Errorf("got %q, want %q", got, "themes/winter")
		}
	})
}

// TestRootInsideRoot checks that a file of a root inside another root is read
// through the root, in which it was found, also when that root is a symbolic
// link: through the outer root the link would go out of it.
func TestRootInsideRoot(t *testing.T) {
	dir := makeTree(t, map[string]string{"common/x.htm": "X"}, map[string]string{"tpl/shared": "../common"})
	tpls := newWithRoots(t, dir, "tpl", "tpl/shared")
	if got := execute(t, tpls, "x", Stash{}); got != "X" {
		t.Fatalf("got %q, want %q", got, "X")
	}
}

// TestRootInsideLongRoot checks that a file of an inner root, which is a
// symbolic link out of the outer root, is read through the inner root, also
// when the outer root is written with a longer path.
func TestRootInsideLongRoot(t *testing.T) {
	dir := makeTree(t, map[string]string{"common/x.htm": "X"}, map[string]string{"tpl/shared": "../common"})
	outer := dir + strings.Repeat("/common/..", 3) + "/tpl"
	tpls, err := New([]string{outer, filepath.Join(dir, "tpl/shared")}, filesExt, tagsPair, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := execute(t, tpls, "x", Stash{}); got != "X" {
		t.Fatalf("got %q, want %q", got, "X")
	}
}

// TestLoadFilesInLinkedRoot checks that New loads the template files also when
// the root itself is a symbolic link.
func TestLoadFilesInLinkedRoot(t *testing.T) {
	dir := makeTree(t, map[string]string{"real/sub/x.htm": "X"}, map[string]string{"link": "real"})
	tpls, err := New([]string{filepath.Join(dir, "link")}, filesExt, tagsPair, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tpls.files.load(filepath.Join("sub", "x.htm")); !ok {
		t.Fatal("link/sub/x.htm is not loaded")
	}
}

// TestLoadFilesInAllRoots checks that New loads the template files of every
// root and keeps for a name the file of the first root, which has it.
func TestLoadFilesInAllRoots(t *testing.T) {
	dir := makeTree(t, map[string]string{"a/x.htm": "A", "b/x.htm": "B", "b/y.htm": "Y"}, nil)
	tpls, err := New([]string{filepath.Join(dir, "a"), filepath.Join(dir, "b")}, filesExt, tagsPair, true)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"x.htm": "A", "y.htm": "Y"} {
		if file, ok := tpls.files.load(name); !ok || file.text != want {
			t.Errorf("%s: got %q, want %q", name, file.text, want)
		}
	}
}
