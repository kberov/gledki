// Readme writes README.md of gledki from the template internal/readme/README.md,
// the documentation of the package and its examples, so that the README says
// the same as pkg.go.dev. Run it from the root of the module:
//
//	go run ./internal/readme         # writes README.md
//	go run ./internal/readme -check  # fails, when README.md is not up to date
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/kberov/gledki"
)

// modulePath is the import path of the package, whose README is written.
const modulePath = "github.com/kberov/gledki"

// speedAfter is the section of the documentation, after which the section
// Speed (internal/readme/speed.md) comes.
const speedAfter = "Features"

func main() {
	root := flag.String("root", ".", "the root of the module")
	check := flag.Bool("check", false, "only check that README.md is up to date")
	flag.Parse()
	if err := run(*root, *check, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run writes `root`/README.md, or with `check` only compares it with what
// [render] returns. Warnings of gledki go to `stderr`.
func run(root string, check bool, stderr io.Writer) error {
	out, err := renderTo(root, stderr)
	if err != nil {
		return err
	}
	readme := filepath.Join(root, "README.md")
	if !check {
		return os.WriteFile(readme, out, 0o644)
	}
	old, err := os.ReadFile(readme)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(old, out) {
		return errors.New("README.md is not up to date: run make readme")
	}
	return nil
}

// render executes the template `root`/internal/readme/README.md with the
// documentation of the package in `root`, split after the section
// [speedAfter] (`overview` and `doc`), the text of
// `root`/internal/readme/speed.md (`speed`) and the examples (`examples`).
// speed.md is a value, not a template, so a tag in it is written as it is.
func render(root string) ([]byte, error) {
	return renderTo(root, os.Stderr)
}

func renderTo(root string, stderr io.Writer) ([]byte, error) {
	docText, err := docMarkdown(root, modulePath)
	if err != nil {
		return nil, err
	}
	overview, docText, err := splitAfterSection(docText, speedAfter)
	if err != nil {
		return nil, err
	}
	speed, err := os.ReadFile(filepath.Join(root, "internal", "readme", "speed.md"))
	if err != nil {
		return nil, err
	}
	examples, err := examplesMarkdown(root)
	if err != nil {
		return nil, err
	}
	// The template is read every time and no compiled file is left next to it.
	gledki.CacheTemplates = false
	g, err := gledki.New([]string{filepath.Join(root, "internal", "readme")}, ".md", [2]string{"${", "}"}, false)
	if err != nil {
		return nil, err
	}
	g.Logger.SetOutput(stderr)
	var buf bytes.Buffer
	if _, err := g.Exec(&buf, "README", gledki.Stash{
		"overview": overview, "speed": speed, "doc": docText, "examples": examples,
	}); err != nil {
		return nil, err
	}
	// Gledki removes the line end at the end of a template file; a text file
	// ends with one.
	if !bytes.HasSuffix(buf.Bytes(), []byte("\n")) {
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}
