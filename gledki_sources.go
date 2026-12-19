package gledki

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// compiledVersion is the version of the compiled text, written in the header
// of every compiled file. It goes up, when a new version of Gledki makes a
// different compiled text from the same template files: a compiled file with
// another version is made again.
const compiledVersion = 1

// sourceFile is a template file, from which a compiled text was made: when it
// was changed, how big it is and its path relative to the folder of the
// compiled file. A compiled file keeps its source files in its header, so that
// it can be made again, when one of them is different.
type sourceFile struct {
	modTime time.Time
	size    int64
	path    string
}

// headerStart returns how the header of a compiled file starts with the
// delimiters `tags`: it is a comment, as in the templates.
func headerStart(tags [2]string) string {
	return tags[0] + "# gledki "
}

// formatHeader returns the header of a compiled file with the source files
// `sources`, written with the delimiters `tags`:
//
//	${# gledki 1
//	2026-12-17T12:55:03.123456789Z 112 invoices_invoice.htm
//	2026-12-10T08:11:40.5Z 2210 ../common/layouts/default.htm
//	}
//
// Each line has the time of the last change (UTC), the size in bytes and the
// path. The path is the last, so that it can have spaces. A path with a new
// line or with the end delimiter would break the header and is an error.
func formatHeader(tags [2]string, sources []sourceFile) (string, error) {
	var b strings.Builder
	b.WriteString(headerStart(tags))
	b.WriteString(strconv.Itoa(compiledVersion))
	b.WriteByte('\n')
	for _, s := range sources {
		if strings.Contains(s.path, "\n") || strings.Contains(s.path, tags[1]) {
			return "", fmt.Errorf("template %q: a path with a new line or %q cannot be written", s.path, tags[1])
		}
		b.WriteString(s.modTime.UTC().Format(time.RFC3339Nano))
		b.WriteByte(' ')
		b.WriteString(strconv.FormatInt(s.size, 10))
		b.WriteByte(' ')
		b.WriteString(s.path)
		b.WriteByte('\n')
	}
	b.WriteString(tags[1])
	b.WriteByte('\n')
	return b.String(), nil
}

// parseHeader returns the source files in the header of the compiled file
// `data`, written with the delimiters `tags`, and the compiled text after the
// header. ok is false, when there is no header (a compiled file of a version
// before it), when it has another version, or when it is broken.
func parseHeader(tags [2]string, data string) (sources []sourceFile, text string, ok bool) {
	rest, found := strings.CutPrefix(data, headerStart(tags))
	if !found {
		return nil, "", false
	}
	body, after, found := strings.Cut(rest, tags[1])
	if !found {
		return nil, "", false
	}
	if text, found = strings.CutPrefix(after, "\n"); !found {
		return nil, "", false
	}
	version, lines, found := strings.Cut(body, "\n")
	if !found || version != strconv.Itoa(compiledVersion) {
		return nil, "", false
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(lines, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, " ", 3)
		if len(fields) != 3 || fields[2] == "" {
			return nil, "", false
		}
		modTime, err := time.Parse(time.RFC3339Nano, fields[0])
		if err != nil {
			return nil, "", false
		}
		size, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || size < 0 {
			return nil, "", false
		}
		sources = append(sources, sourceFile{modTime: modTime, size: size, path: fields[2]})
	}
	return sources, text, true
}

// sourceList collects the source files of one compilation: the main template
// file, its wrapper and the included files, each once. One sourceList is used
// by one compilation only. `dir` is the folder of the compiled file.
type sourceList struct {
	dir  string
	list []sourceFile
}

// add keeps the template file `fullPath` with its FileInfo `info`, if it is not
// kept yet. Its path is relative to the folder of the compiled file, for example
// ../common/page.htm, so that a person can follow it from there, and it stays
// right, when the folder with all the roots is moved.
func (s *sourceList) add(fullPath string, info fs.FileInfo) {
	path, err := filepath.Rel(s.dir, fullPath)
	if err != nil { // on another drive (Windows)
		path = fullPath
	}
	for _, f := range s.list {
		if f.path == path {
			return
		}
	}
	s.list = append(s.list, sourceFile{modTime: info.ModTime(), size: info.Size(), path: path})
}

// errStale is wrapped by the error of a compiled file, which has to be made
// again.
var errStale = errors.New("made from other template files")

// checkSources returns an error wrapping [errStale], when one of the source
// files `sources` of a compiled file in the folder `dir` is different now:
// another file is found first in the [Gledki.Roots], its time or its size is
// different, or it is missing. The first source must be the main template file
// `fullPath`, whose FileInfo `info` is already known.
//
// A path in the header is only compared: the files are looked for as the
// template files always are, so a header, changed by hand, reads nothing
// outside the roots.
//
// Why different and not only newer: a template file, copied with its old time
// (from a backup, with cp -p or rsync -t), or compiled while the clock was
// ahead, would be taken for an older one and the old compiled text would be
// shown without a word. Different makes it again at most once too often.
func (t *Gledki) checkSources(dir, fullPath string, info fs.FileInfo, sources []sourceFile) error {
	if len(sources) == 0 {
		return errStale
	}
	for i, s := range sources {
		path, found, current := filepath.Join(dir, s.path), fullPath, info
		if i > 0 {
			_, rel, ok := t.deepestRoot(path)
			if !ok {
				return fmt.Errorf("template %s: %w: %w", s.path, errStale, errOutsideRoots)
			}
			var err error
			if found, current, err = t.findInfo(rel); err != nil {
				return fmt.Errorf("%w: %w", errStale, err)
			}
		}
		if found != path || !current.ModTime().Equal(s.modTime) || current.Size() != s.size {
			return fmt.Errorf("template %s: %w", s.path, errStale)
		}
	}
	return nil
}

// compiledFile returns the place of the compiled file of the template file
// `fullPath`: the first of the [Gledki.Roots] and the path in it. It is the path
// of the template file in its own root with [CompiledSuffix], for example
// winter/page.htmc for common/page.htm, when the roots are winter and common.
//
// Why in the first root and not next to the template file: the compiled text
// depends on all the roots, because an included file is looked for in all of
// them. Two sites with a common root and their own menu.htm make different
// compiled texts from the same page.htm, and next to it each would replace the
// file of the other. The first root is the own folder of the site (see Roots in
// the package documentation).
func (t *Gledki) compiledFile(fullPath string) (*os.Root, string, error) {
	_, rel, ok := t.deepestRoot(fullPath)
	if !ok {
		return nil, "", fmt.Errorf("template %s: %w", fullPath, errOutsideRoots)
	}
	r, err := t.openRoot(absRoot(t.Roots[0]))
	return r, rel + CompiledSuffix, err
}
