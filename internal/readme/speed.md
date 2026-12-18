## Speed

`BenchmarkCompare` in gledki_compare_test.go executes the same pages with
Gledki, stavki and text/template (i5-6300U, Go 1.27.4, Debian GNU/Linux 13
(trixie)). stavki has no template: the page is built in Go with
[stavki](https://pkg.go.dev/github.com/kberov/gledki/stavki), anew for every
execution, as a program would do for every request. fasttemplate itself,
without Gledki, executes only the pages with values, TagFuncs and deep data,
because it has no numbers, fields, calls, Exec, include or loops:

| page                                   | Gledki           | stavki           | fasttemplate     | text/template      |
|----------------------------------------|------------------|------------------|------------------|--------------------|
| 20 values                              | 0.54µs, 0 allocs | 4.1µs, 42 allocs | 1.1µs, 20 allocs | 5.7µs, 42 allocs   |
| 20 TagFuncs                            | 0.50µs, 0 allocs | 4.0µs, 42 allocs | 0.57µs, 0 allocs | 9.7µs, 42 allocs   |
| 20 numbers                             | 1.4µs, 20 allocs | 4.8µs, 62 allocs | –                | 6.1µs, 42 allocs   |
| 20 fields of a struct (`user.Email`)   | 1.2µs, 0 allocs  | 4.6µs, 64 allocs | –                | 10.0µs, 62 allocs  |
| 20 deep values (`app.spec.env.region`) | 0.60µs, 0 allocs | 4.7µs, 45 allocs | 1.3µs, 20 allocs | 14.3µs, 154 allocs |
| the same, with `SetDeep` every time    | 2.8µs, 13 allocs | 7.0µs, 58 allocs | 3.5µs, 33 allocs | 14.7µs, 154 allocs |
| 20 choices (`IfElse`)                  | 1.7µs, 1 alloc   | 4.7µs, 62 allocs | –                | 4.2µs, 42 allocs   |
| 20 choices by a field (`user.Enabled`) | 2.5µs, 1 alloc   | 4.4µs, 62 allocs | –                | 7.0µs, 42 allocs   |
| 20 calls of a function                 | 3.0µs, 1 alloc   | 4.4µs, 24 allocs | –                | 19.7µs, 102 allocs |
| 5 parts with `Exec`                    | 0.70µs, 1 alloc  | 1.3µs, 14 allocs | –                | 2.5µs, 22 allocs   |
| 5 parts with `Exec` and `If`           | 1.2µs, 6 allocs  | 1.6µs, 19 allocs | –                | 3.5µs, 32 allocs   |
| 5 parts from 5 items with `Each`       | 1.5µs, 4 allocs  | 1.3µs, 14 allocs | –                | 2.0µs, 15 allocs   |
| 5 parts with `include`                 | 0.17µs, 0 allocs | 1.3µs, 14 allocs | –                | 2.6µs, 22 allocs   |

```sh
go test -run XXX -bench Compare -count 6 . | tee compare.txt
benchstat -col /engine compare.txt
```

For deep data text/template reads the tree of maps itself, while Gledki,
fasttemplate and stavki read the keys that `SetDeep` makes. In the first row
the keys are made once, as for data that is written many times. In the second
row a new stash is made and the tree is flattened for every execution, as for
new data in every request: Gledki is still five times faster than
text/template. `BenchmarkSetDeep` in stavki measures `SetDeep` alone.

A template is the fastest, because its text is ready and only the values are
written in it. But dynamic HTML can be made even with the help of stavki
alone, without any templates and without Gledki, and it is still faster than
text/template on most pages. The ways can be combined as needed and preferred:
values and TagFuncs in the stash, calls in the templates, and parts made in Go
with stavki.

Neither Gledki, nor stavki, nor text/template escapes the values. Escape them
in Go before they go into the stash (in HTML made with stavki, with
`stavki.Escape`), or register your own function `Escape`. Example:

```go
import (
	"html"
	"github.com/kberov/gledki"
)

func init() {
	gledki.Func(`Escape`, gledki.StashFunc1(escape))
}

// escape is the template function `Escape`:
// `${ Escape(name) }` writes the value of the stash key `name` escaped, so
// the value in the stash stays as it is and cannot be escaped twice. The value
// must be a string.
func escape(_ gledki.Stash, value string) string {
	return html.EscapeString(value)
}
```
