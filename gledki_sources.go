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
// was changed, how big it is, the name, with which it was looked for (the
// argument of `include` or `wrapper`), and the path of the found file, relative
// to the folder of the compiled file. A compiled file keeps its source files in
// its header, so that it can be made again, when one of them is different.
type sourceFile struct {
	modTime time.Time
	size    int64
	name    string
	path    string
}

// nameEnd is between the name and the path of a [sourceFile] in the header.
const nameEnd = ": "

// headerStart returns how the header of a compiled file starts with the
// delimiters `tags`: it is a comment, as in the templates.
func headerStart(tags [2]string) string {
	return tags[0] + "# gledki "
}

// formatHeader returns the header of a compiled file with the source files
// `sources`, written with the delimiters `tags`:
//
//	${# gledki 1
//	2026-12-17T12:55:03.123456789Z 112 invoice: invoice.htm
//	2026-12-10T08:11:40.5Z 2210 layouts/default: ../common/layouts/default.htm
//	}
//
// It lists the template files, from which the compiled file was made: the
// template file itself, its wrapper and the included files. Each line has the
// time of the last change (UTC), the size in bytes, the name in the template
// and the path from the folder of the compiled file. When one of them is
// different now, or the file is missing, the compiled file is made again (see
// [Gledki.checkSources]). So is a compiled file without a header, made by an
// older version.
//
// The name and the path are the last, so that they can have spaces. A name with
// ": " and a name or a path with a new line or with the end delimiter would
// break the header and are an error.
func formatHeader(tags [2]string, sources []sourceFile) (string, error) {
	var b strings.Builder
	b.WriteString(headerStart(tags))
	b.WriteString(strconv.Itoa(compiledVersion))
	b.WriteByte('\n')
	for _, s := range sources {
		file := s.name + nameEnd + s.path
		if strings.Contains(s.name, nameEnd) || strings.Contains(file, "\n") || strings.Contains(file, tags[1]) {
			return "", fmt.Errorf("template %q: a name with %q, a new line or %q cannot be written", file, nameEnd, tags[1])
		}
		b.WriteString(s.modTime.UTC().Format(time.RFC3339Nano))
		b.WriteByte(' ')
		b.WriteString(strconv.FormatInt(s.size, 10))
		b.WriteByte(' ')
		b.WriteString(file)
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
		if len(fields) != 3 {
			return nil, "", false
		}
		name, path, found := strings.Cut(fields[2], nameEnd)
		if !found || path == "" {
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
		sources = append(sources, sourceFile{modTime: modTime, size: size, name: name, path: path})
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

// add keeps the template file `fullPath`, found with the name `name`, with its
// FileInfo `info`, if this name is not kept yet. Its path is relative to the
// folder of the compiled file, for example ../common/page.htm, so that a person
// can follow it from there, and it stays right, when the folder with all the
// roots is moved. It is written with / on every system, as in the templates;
// [filepath.Join] in checkSources turns it back into \ on Windows.
func (s *sourceList) add(name, fullPath string, info fs.FileInfo) {
	path, err := filepath.Rel(s.dir, fullPath)
	if err != nil {
		// On another drive (Windows). TODO: checkSources joins this absolute
		// path to the folder of the compiled file, so the compiled file is made
		// again in every process. The output is right. Not tried on Windows.
		path = fullPath
	}
	for _, f := range s.list {
		if f.name == name {
			return
		}
	}
	s.list = append(s.list,
		sourceFile{
			modTime: info.ModTime(),
			size:    info.Size(),
			name:    name,
			path:    filepath.ToSlash(path),
		},
	)
}

// errStale is wrapped by the error of a compiled file, which has to be made
// again.
var errStale = errors.New("made from other template files")

// checkSources returns an error wrapping [errStale], when one of the source
// files `sources` of a compiled file in the folder `dir` is different now:
// another file is found with its name in the [Gledki.Roots], its time or its
// size is different, or it is missing. The first source must be the main
// template file `fullPath`, whose FileInfo `info` is already known.
//
// The files are looked for by their names, as when the template is compiled,
// and a path in the header is only compared. So a header, changed by hand,
// reads nothing outside the roots. The path alone is not enough: when a root is
// inside another one, the old file of a name may still be in the roots, while
// the name is already another file.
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
			var err error
			if found, current, err = t.findInfo(s.name); err != nil {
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
