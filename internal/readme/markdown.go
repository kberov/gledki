package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/doc"
	"go/doc/comment"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// docLinkBase is where the links of the documentation go, as on pkg.go.dev.
const docLinkBase = "https://pkg.go.dev"

// docMarkdown returns the documentation of the package in `dir` with the
// import path `importPath` as Markdown for GitHub. Its headings become `##`
// headings without an ID (GitHub would show `{#hdr-…}` as text), its links
// go to pkg.go.dev, and a “ `code` “ stays code (see [codeSpans]).
func docMarkdown(dir, importPath string) (string, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return "", err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			return "", err
		}
		if f.Name.Name != "main" {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return "", fmt.Errorf("%s: no package", dir)
	}
	pkg, err := doc.NewFromFiles(fset, files, importPath)
	if err != nil {
		return "", err
	}
	p := &comment.Printer{
		HeadingLevel: 2,
		HeadingID:    func(*comment.Heading) string { return "" },
		DocLinkURL: func(link *comment.DocLink) string {
			if link.ImportPath == "" {
				link.ImportPath = importPath
			}
			return link.DefaultURL(docLinkBase)
		},
	}
	d := pkg.Parser().Parse(pkg.Doc)
	keepLineEnds(d)
	return refLinks(lineEnds(codeSpans(string(p.Markdown(d))))), nil
}

// link is a link in Markdown, as [comment.Printer] writes it: [text](url).
var link = regexp.MustCompile(`\[([^\[\]]+)\]\((https?://[^()\s]+)\)`)

// refLinks writes the links in `md` as [text] and their addresses at the end,
// as [text]: url, so that the lines are as long as in the source. A text,
// which goes to more than one address (in Markdown a reference does not
// differ by case: [demo] and [Demo]), stays [text](url).
func refLinks(md string) string {
	urls := map[string]map[string]bool{}
	var order []string
	for _, m := range link.FindAllStringSubmatch(md, -1) {
		key := strings.ToLower(m[1])
		if urls[key] == nil {
			urls[key] = map[string]bool{}
			order = append(order, m[1])
		}
		urls[key][m[2]] = true
	}
	var defs strings.Builder
	for _, text := range order {
		if u := urls[strings.ToLower(text)]; len(u) == 1 {
			for url := range u {
				fmt.Fprintf(&defs, "[%s]: %s\n", text, url)
			}
		}
	}
	md = link.ReplaceAllStringFunc(md, func(l string) string {
		m := link.FindStringSubmatch(l)
		if len(urls[strings.ToLower(m[1])]) == 1 {
			return "[" + m[1] + "]"
		}
		return l
	})
	if defs.Len() == 0 {
		return md
	}
	return md + "\n" + defs.String()
}

// lineEnd stands for a line end inside a paragraph, while the Markdown is
// made: [comment.Printer] would turn it into a space and write every paragraph
// in one line. It is a character for private use, which a doc has not.
const lineEnd = "\uE000"

// keepLineEnds puts [lineEnd] in place of the line ends in the text of the
// paragraphs and of the items of the lists in `d`, so that the Markdown keeps
// the lines of the source.
func keepLineEnds(d *comment.Doc) {
	var texts func([]comment.Text)
	texts = func(ts []comment.Text) {
		for i, t := range ts {
			switch t := t.(type) {
			case comment.Plain:
				ts[i] = comment.Plain(strings.ReplaceAll(string(t), "\n", lineEnd))
			case comment.Italic:
				ts[i] = comment.Italic(strings.ReplaceAll(string(t), "\n", lineEnd))
			case *comment.Link:
				texts(t.Text)
			case *comment.DocLink:
				texts(t.Text)
			}
		}
	}
	for _, b := range d.Content {
		switch b := b.(type) {
		case *comment.Paragraph:
			texts(b.Text)
		case *comment.List:
			for _, item := range b.Items {
				for _, c := range item.Content {
					if p, ok := c.(*comment.Paragraph); ok {
						texts(p.Text)
					}
				}
			}
		}
	}
}

// listItem is the start of an item of a list, as [comment.Printer] writes it.
var listItem = regexp.MustCompile(`^(  - | \d+\. )`)

// newBlock is the start of a line, which would begin a new block in Markdown
// (a heading, a list, a quote, a fence or the line under a heading), when
// it is not the first line of a paragraph.
var newBlock = regexp.MustCompile("^(#|>|[-+*] |\\d+[.)] |```|~~~|=+ *$|-+ *$)")

// lineEnds turns the [lineEnd] in `md` back into line ends. The lines of an
// item of a list are indented, as Markdown needs. A line, which would begin a
// new block, is joined to the line before it with a space instead.
func lineEnds(md string) string {
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		if !strings.Contains(line, lineEnd) {
			continue
		}
		indent := "    "
		if !listItem.MatchString(line) {
			indent = ""
			if strings.HasPrefix(line, "    ") { // a later paragraph of an item
				indent = "    "
			}
		}
		parts := strings.Split(line, lineEnd)
		var b strings.Builder
		b.WriteString(parts[0])
		for _, part := range parts[1:] {
			part = strings.TrimLeft(part, " ")
			if newBlock.MatchString(part) {
				b.WriteString(" " + part)
				continue
			}
			b.WriteString("\n" + indent + part)
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// codeSpans turns back the code in a line, which the Markdown of
// [comment.Printer] escapes: the doc comment syntax has no code in a line, so
// the printer writes “ `x` “ as “ \`x\` “, and GitHub would show the
// backquotes. Between the backquotes the printer's other escapes (\_ \* \[
// \< \\) are removed too, because GitHub shows a backslash in code as it
// is. The lines of a code block, which begin with a tab, are not escaped by
// the printer and stay as they are.
func codeSpans(md string) string {
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "\t") || !strings.Contains(line, "\\`") {
			continue
		}
		var b strings.Builder
		inCode := false
		for j := 0; j < len(line); j++ {
			if line[j] != '\\' || j+1 == len(line) {
				b.WriteByte(line[j])
				continue
			}
			next := line[j+1]
			switch {
			case next == '`':
				inCode = !inCode
			case !inCode:
				b.WriteByte('\\')
			}
			b.WriteByte(next)
			j++
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// examplesMarkdown returns the examples in `dir` as Markdown: those of
// examples_test.go first, then those of the other examples_*_test.go in the
// order of their names, and in every file in the order of the source
// ([doc.Examples] sorts them by name). Every example has a `###` heading (see
// [exampleHeading]), its doc comment, its code and its output.
func examplesMarkdown(dir string) (string, error) {
	names, err := filepath.Glob(filepath.Join(dir, "examples_*_test.go"))
	if err != nil {
		return "", err
	}
	slices.Sort(names)
	first := filepath.Join(dir, "examples_test.go")
	names = slices.DeleteFunc(names, func(n string) bool { return n == first })
	if _, err := os.Stat(first); err == nil {
		names = append([]string{first}, names...)
	}
	var out []string
	for _, name := range names {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		examples := doc.Examples(f)
		slices.SortFunc(examples, func(a, b *doc.Example) int { return a.Order - b.Order })
		for _, ex := range examples {
			text, err := exampleMarkdown(fset, ex)
			if err != nil {
				return "", fmt.Errorf("%s: %w", name, err)
			}
			out = append(out, text)
		}
	}
	return strings.Join(out, "\n"), nil
}

// exampleMarkdown returns one example as Markdown. The code is the body of the
// function, without its braces and one tab of indentation (see [unwrapBody]).
// When the example is a whole file (a file with one example and its own types
// and functions, see [doc.Example]), the code is the file as it is. The
// comment with the output is removed from both, because it is shown apart.
func exampleMarkdown(fset *token.FileSet, ex *doc.Example) (string, error) {
	var code bytes.Buffer
	comments := slices.DeleteFunc(slices.Clone(ex.Comments), isOutput)
	node := &printer.CommentedNode{Node: ex.Code, Comments: comments}
	if err := (&printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}).Fprint(&code, fset, node); err != nil {
		return "", err
	}
	body := strings.TrimSpace(code.String())
	if _, whole := ex.Code.(*ast.File); whole {
		// The removed comment with the output leaves an empty line before the
		// end of the function, wherever it is in the file.
		body = strings.TrimSuffix(strings.ReplaceAll(body+"\n", "\n\n}\n", "\n}\n"), "\n")
	} else {
		body = unwrapBody(body)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", exampleHeading(ex.Name))
	if ex.Doc != "" {
		fmt.Fprintf(&b, "%s\n\n", strings.TrimSpace(ex.Doc))
	}
	fmt.Fprintf(&b, "```go\n%s\n```\n", body)
	if ex.Output != "" {
		fmt.Fprintf(&b, "\nOutput:\n\n```text\n%s\n```\n", strings.TrimRight(ex.Output, "\n"))
	}
	return b.String(), nil
}

// unwrapBody returns the body of a function `body` without its braces and one
// tab of indentation.
func unwrapBody(body string) string {
	body = strings.TrimSuffix(strings.TrimPrefix(body, "{"), "}")
	body = strings.Trim(body, "\n")
	inRaw := rawStringLines(body)
	var lines []string
	for i, line := range strings.Split(body, "\n") {
		if !inRaw[i] {
			line = strings.TrimPrefix(line, "\t")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// rawStringLines tells which lines of the Go code `src` begin inside a raw
// string literal: their text is the value of the string, so a tab at their
// start must not be removed with the indentation.
func rawStringLines(src string) map[int]bool {
	inRaw := map[int]bool{}
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, 0)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return inRaw
		}
		if tok != token.STRING || !strings.HasPrefix(lit, "`") {
			continue
		}
		first := fset.Position(pos).Line
		for line := first + 1; line <= first+strings.Count(lit, "\n"); line++ {
			inRaw[line-1] = true // lines of the result are counted from 0
		}
	}
}

// isOutput tells whether `c` is the comment with the output of an example.
func isOutput(c *ast.CommentGroup) bool {
	text := c.Text()
	return strings.HasPrefix(text, "Output:") || strings.HasPrefix(text, "Unordered output:")
}

// exampleHeading returns the heading of the example with the name `name`
// ([doc.Example.Name]), as pkg.go.dev names it: "Gledki_Execute_simple" is
// "Gledki.Execute (Simple)", "_condition" is "Package (Condition)".
func exampleHeading(name string) string {
	parts := strings.Split(name, "_")
	suffix := ""
	if last := parts[len(parts)-1]; len(parts) > 1 && last != "" && unicode.IsLower([]rune(last)[0]) {
		suffix = strings.ToUpper(last[:1]) + last[1:]
		parts = parts[:len(parts)-1]
	}
	heading := strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ".")
	if heading == "" {
		heading = "Package"
	}
	if suffix != "" {
		heading += " (" + suffix + ")"
	}
	return heading
}

// splitAfterSection splits the Markdown `md` after the section with the `##`
// heading `title`: `head` ends with that section, and `tail` begins with the
// next `##` heading (it is empty, when the section is the last one). It is an
// error, when there is no such section.
func splitAfterSection(md, title string) (head, tail string, err error) {
	heading := "## " + title + "\n"
	start := -1
	if strings.HasPrefix(md, heading) {
		start = 0
	} else if i := strings.Index(md, "\n"+heading); i >= 0 {
		start = i + 1
	}
	if start < 0 {
		return "", "", fmt.Errorf("the package documentation has no section %q", title)
	}
	from := start + len(heading)
	next := strings.Index(md[from:], "\n## ")
	if next < 0 {
		return md, "", nil
	}
	cut := from + next + 1
	return md[:cut], md[cut:], nil
}
