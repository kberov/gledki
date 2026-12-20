package gledki

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// errOutsideRoots is wrapped by the error for a path of a template, which
// goes out of the roots of its [Gledki].
var errOutsideRoots = errors.New("outside the roots")

// errAbsolutePath is wrapped by the error for a template, given by an
// absolute path.
var errAbsolutePath = errors.New("an absolute path, give the path in a root")

// relPathInRoot returns the path of the absolute path `path` relative to the root
// folder `dir`. ok is false, when `path` is not inside `dir`: a folder next
// to it, whose name starts with the same letters (/app/tpl-other for
// /app/tpl), is not inside.
func relPathInRoot(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

// findFile returns the full path of the file of the template `path`. If
// `path` is without extension, it appends the extension, given to [New]. Then it looks in the
// roots in their order and returns the first file, which exists in
// one of them. A file, which is missing in a root, is looked for in the next
// one. A path, which goes out of the roots, is an error at once, without
// looking further: a template with the same name in another root would hide
// the mistake. An absolute path is an error too, also when it is inside a root.
//
// In the code `path` is what a method is given, for example myhandler/view, and
// `fullPath` is what findFile returns for it, the root with the path and the
// extension: /app/tpls/myhandler/view.htm.
//
// The path is first checked by its letters, and only then opened in the
// [os.Root] of the root. With the os.Root alone partials/a/../../../x would be
// missing, when partials/a is missing, and the next root would be looked in
// without a word.
//
// Looking for the file means touching the disk, which is slow compared to the
// rest of the work. So when [CacheTemplates] is true, the found full path is
// remembered in [Gledki.fullPaths] and the next call with the same `path`
// returns it without touching the disk. A path, for which no file was found,
// is not remembered, so a file created later will still be found. When
// CacheTemplates is false (during development), nothing is remembered, so a
// file added to a root, which comes earlier in the list, is used at once.
func (t *Gledki) findFile(path string) (string, error) {
	if fullPath, ok := t.fullPaths.Load(path); ok {
		return fullPath.(string), nil
	}
	fullPath, _, err := t.findInfo(path)
	return fullPath, err
}

// findInfo does the work of [Gledki.findFile] and returns also the
// [fs.FileInfo] of the found file, taken from the opened file. It does not take
// the full path from [Gledki.fullPaths], because then it would have no
// FileInfo: the time and the size of the template files are written into the
// compiled file and checked, when it is read (see [sourceFile]).
func (t *Gledki) findInfo(path string) (string, fs.FileInfo, error) {
	requested := path
	if !strings.HasSuffix(path, t.ext) {
		path += t.ext
	}
	if filepath.IsAbs(path) {
		return "", nil, fmt.Errorf("template %s: %w", path, errAbsolutePath)
	}
	if !filepath.IsLocal(path) {
		return "", nil, fmt.Errorf("template %s: %w", path, errOutsideRoots)
	}
	rel := filepath.Clean(path)
	for _, root := range t.roots {
		info, err := statIn(root, rel)
		if err != nil {
			return "", nil, fmt.Errorf("template %s: %w", path, err)
		}
		if info != nil {
			fullPath := filepath.Join(root.Name(), rel)
			if CacheTemplates {
				t.fullPaths.Store(requested, fullPath)
			}
			return fullPath, info, nil
		}
	}
	return "", nil, fmt.Errorf("template %s: %w", path, fs.ErrNotExist)
}

// statIn returns the [fs.FileInfo] of the file `rel` in the root `r`, taken
// from the opened file, or nil, when the file is missing. A missing file is no error; a symbolic link, which goes out of the root, or a
// file, which cannot be read, is.
func statIn(r *os.Root, rel string) (fs.FileInfo, error) {
	f, err := r.Open(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return info, err
}

// deepestRoot returns the deepest root, in which the full path
// `fullPath` is, and the path relative to it. ok is false for a path in no
// root.
//
// Why the deepest and not the first: a root may be inside another one (the
// theme of a site in the folder of the site), and a file in the inner root
// belongs to it. The inner root may be a symbolic link, which goes out of the
// outer root, so only through the inner root the file can be read.
func (t *Gledki) deepestRoot(fullPath string) (r *os.Root, rel string, ok bool) {
	for _, root := range t.roots {
		// In the deepest root the rest of the path is the shortest. The paths of
		// the roots themselves may be written longer than needed: /app/x/../tpl.
		pathInRoot, isIn := relPathInRoot(root.Name(), fullPath)
		if isIn && (!ok || len(pathInRoot) < len(rel)) {
			r, rel, ok = root, pathInRoot, true
		}
	}
	return r, rel, ok
}

// createTemp makes a new file in the folder `dir` of the root `r`, opens it
// for reading and writing and returns it with its name relative to `r`. The
// last "*" in `pattern` is replaced by a random number; a name, which is
// taken, is tried again with another number. The file can be read and written
// only by its owner (0o600).
//
// Why not os.CreateTemp: it takes a path of a folder and so would follow a
// symbolic link out of the root. os.Root has no CreateTemp.
func createTemp(r *os.Root, dir, pattern string) (*os.File, string, error) {
	prefix, suffix := pattern, ""
	if i := strings.LastIndex(pattern, "*"); i >= 0 {
		prefix, suffix = pattern[:i], pattern[i+1:]
	}
	for range 10000 {
		name := filepath.Join(dir, prefix+strconv.FormatUint(uint64(rand.Uint32()), 10)+suffix)
		f, err := r.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return f, name, err
	}
	return nil, "", fmt.Errorf("createtemp %s: %w", filepath.Join(dir, pattern), fs.ErrExist)
}
