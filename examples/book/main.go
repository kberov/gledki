// Book writes a small book in Markdown, made with Gledki from a cover,
// contents and chapters, each in a file of its own in the folder templates. It
// shows that the output can be any text, not only HTML. The chapters are short
// quotes from Algorithms and Data Structures by Niklaus Wirth. Run it from the
// root of the module:
//
//	go run ./examples/book > book.md
package main

import (
	"fmt"
	"io"
	"os"

	gl "github.com/kberov/gledki"
)

func main() {
	if err := writeBook(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// writeBook writes the whole book to `w`. The list of the chapters is in Go,
// in the order of the book. The templates go through it twice with Each: once
// for the contents and once for the chapters, so the two always agree.
func writeBook(w io.Writer) error {
	// The program makes the book once, so it needs no compiled files.
	gl.CacheTemplates = false
	tpls, err := gl.New([]string{"examples/book/templates"}, ".md", [2]string{"${", "}"}, false)
	if err != nil {
		return err
	}
	_, err = tpls.Exec(w, "book", gl.Stash{
		"title":  "Fundamental Data Structures",
		"author": "Niklaus Wirth",
		"source": "Short quotes from sections 1.1 and 1.2 of Algorithms and Data Structures, Oberon version, 2004, © N. Wirth 1985.",
		"chapters": numbered([]gl.Stash{
			{"name": "Introduction", "file": "chapters/introduction"},
			{"name": "The Concept of Data Type", "file": "chapters/data_type"},
		}),
	})
	if err != nil {
		return err
	}
	// Gledki removes the line end at the end of a template file.
	_, err = fmt.Fprintln(w)
	return err
}

// numbered gives every chapter its number, from 1, and returns `chapters`.
func numbered(chapters []gl.Stash) []gl.Stash {
	for i, chapter := range chapters {
		chapter["number"] = i + 1
	}
	return chapters
}
