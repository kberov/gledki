package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/doc"
	"go/doc/comment"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// docLinkBase is where the links of the documentation go, as on pkg.go.dev.
const docLinkBase = "https://pkg.go.dev"

// docMarkdown returns the documentation of the package in `dir` with the
// import path `importPath` as Markdown for GitHub. Its headings become `##`
// headings without an ID (GitHub would show `{#hdr-…}` as text), its links
// go to pkg.go.dev, and a “ `code` “ stays code: the doc comment syntax has
// no code in a line, so the printer escapes the backquotes, and they are
// turned back here.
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
	md := p.Markdown(pkg.Parser().Parse(pkg.Doc))
	return strings.ReplaceAll(string(md), "\\`", "`"), nil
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
// function, without its braces, one tab of indentation and the comment with
// the output, which is shown apart.
func exampleMarkdown(fset *token.FileSet, ex *doc.Example) (string, error) {
	var code bytes.Buffer
	comments := slices.DeleteFunc(slices.Clone(ex.Comments), isOutput)
	node := &printer.CommentedNode{Node: ex.Code, Comments: comments}
	if err := (&printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}).Fprint(&code, fset, node); err != nil {
		return "", err
	}
	body := strings.TrimSpace(code.String())
	body = strings.TrimSuffix(strings.TrimPrefix(body, "{"), "}")
	var lines []string
	for line := range strings.SplitSeq(strings.Trim(body, "\n"), "\n") {
		lines = append(lines, strings.TrimPrefix(line, "\t"))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", exampleHeading(ex.Name))
	if ex.Doc != "" {
		fmt.Fprintf(&b, "%s\n\n", strings.TrimSpace(ex.Doc))
	}
	fmt.Fprintf(&b, "```go\n%s\n```\n", strings.Join(lines, "\n"))
	if ex.Output != "" {
		fmt.Fprintf(&b, "\nOutput:\n\n```text\n%s\n```\n", strings.TrimRight(ex.Output, "\n"))
	}
	return b.String(), nil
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
