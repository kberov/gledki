${# This template is made into README.md by make readme (go run ./internal/readme).
Do not change README.md: change the documentation of the package in gledki.go,
the examples in examples_*_test.go or this file, and run make readme.}
# Gledki (Гледки)

${doc}
## Examples

${examples}
## Speed

`BenchmarkCompare` in gledki_compare_test.go executes the same pages with
Gledki and text/template (i5-6300U, Go 1.27.4, Debian GNU/Linux 13 (trixie)).
fasttemplate itself, without Gledki, executes only the pages with values and
TagFuncs, because it has no numbers, fields, calls, Exec or include:

| page                                   | Gledki           | fasttemplate     | text/template      |
|----------------------------------------|------------------|------------------|--------------------|
| 20 values                              | 0.66µs, 0 allocs | 1.1µs, 20 allocs | 6.1µs, 42 allocs   |
| 20 TagFuncs                            | 0.63µs, 0 allocs | 0.64µs, 0 allocs | 10.1µs, 42 allocs  |
| 20 numbers                             | 1.5µs, 20 allocs | –                | 6.3µs, 42 allocs   |
| 20 fields of a struct (`user.Email`)   | 2.3µs, 0 allocs  | –                | 10.8µs, 62 allocs  |
| 20 choices (`IfElse`)                  | 2.3µs, 1 alloc   | –                | 4.4µs, 42 allocs   |
| 20 choices by a field (`user.Enabled`) | 3.4µs, 1 alloc   | –                | 7.3µs, 42 allocs   |
| 20 calls of a function                 | 3.6µs, 1 alloc   | –                | 19.8µs, 102 allocs |
| 5 parts with `Exec`                    | 0.88µs, 1 alloc  | –                | 2.6µs, 22 allocs   |
| 5 parts with `Exec` and `If`           | 1.6µs, 6 allocs  | –                | 3.8µs, 32 allocs   |
| 5 parts with `include`                 | 0.19µs, 0 allocs | –                | 2.7µs, 22 allocs   |

```sh
go test -run XXX -bench Compare -count 6 . | tee compare.txt
benchstat -col /engine compare.txt
```

Neither Gledki nor text/template escapes the values. Escape them in Go, before
they go into the stash or create your own function `escape`. Example:

```go
import (
	"html"
	"github.com/kberov/gledki"
)

func init() {
	gledki.Func(`Escape`, gledki.StashFunc1(escape))
}

// escape is the template function `Escape`:
// `<% Escape(name) %>` writes the value of the stash key `name` escaped, so
// the value in the stash stays as it is and cannot be escaped twice. The value
// must be a string.
func escape(_ gledki.Stash, value string) string {
	return html.EscapeString(value)
}
```
${ If(true, "\x7d") } is U+007D RIGHT CURLY BRACKET.
See [Unicode charts](https://www.unicode.org/Public/18.0.0/charts/) and
[Strings, bytes, runes and characters in Go](https://go.dev/blog/strings).
