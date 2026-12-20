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

// inRoots returns the name of the template file `path` in the roots: with the
// extension, given to [New], if it is missing, and without needless parts
// (partials/../form becomes form.htm). An absolute path and a path, which
// climbs out of the root with ../, are errors, which are checked by the
// letters of the path before anything is opened.
func (t *Gledki) inRoots(path string) (string, error) {
	if !strings.HasSuffix(path, t.ext) {
		path += t.ext
	}
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("template %s: %w", path, errAbsolutePath)
	}
	if !filepath.IsLocal(path) {
		return "", fmt.Errorf("template %s: %w", path, errOutsideRoots)
	}
	return filepath.Clean(path), nil
}

// findFile looks for the template file `path` in the roots in their order and
// returns the first root, which has it, its name in the roots (see
// [Gledki.inRoots]) and its [fs.FileInfo].
//
// A file, which is missing in a root, is looked for in the next one. Every
// other error stops the search at once, for example a symbolic link, which
// goes out of the root: going on would take a file with the same name from
// another root and would hide the mistake.
func (t *Gledki) findFile(path string) (root *os.Root, name string, info fs.FileInfo, err error) {
	if name, err = t.inRoots(path); err != nil {
		return nil, "", nil, err
	}
	for _, root = range t.roots {
		f, err := root.Open(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			info, err = f.Stat()
			_ = f.Close()
		}
		if err != nil {
			return nil, "", nil, fmt.Errorf("template %s: %w", name, err)
		}
		return root, name, info, nil
	}
	return nil, "", nil, fmt.Errorf("template %s: %w", name, fs.ErrNotExist)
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
