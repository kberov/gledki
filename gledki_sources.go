package gledki

import (
	"fmt"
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
// was changed, how big it is and its path relative to its root. A compiled file
// keeps its source files in its header, so that it can be made again, when one
// of them is different.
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
//	2026-12-10T08:11:40.5Z 2210 layouts/default.htm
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
