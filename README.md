# Gledki (Гледки)
Package gledki provides a templates and data manager, and a preprocessor for
[fasttemplate](https://github.com/valyala/fasttemplate). Gledki writes with
 its own fasttemplate.TagFunc-s into a bytebufferpool.ByteBuffer.

Because fasttemplate is minimalisitic, the need for this wrapper arose. Two
template directives were implemented – `wrapper` and `include`. They make
`gledki` powerful enough for use in big and complex web applications.

The main template (the one which partial path you pass as argument to
`Gledki.Execute(...)`) can be compiled from several files – as many as you need –
with the simple approach of wrapping and including partial files recursively.
`TagFunc(...)` allows us to keep logic into our Go code and prepare pieces of the
output as needed. Leveraging cleverly TagFunc gives us complete separation of
concerns. This simple but powerful technic made me write this wrapper.
Ah, and „gledki(гледки)“ means "views" in Bulgarian.

See the tests and sample templates for usage examples.

## Note!
This is my first module in Go, so I would be glad to get advices for
improvements, exspecially for idiomatic Go.

## Example usage

```go

import (
	"fmt"
	"io"
	"os"

	gl "github.com/kberov/gledki"
	"github.com/labstack/gommon/log"
)

// Multiple templates paths. The first found template with a certain name is
// loaded. Convenient for themes, multidomain sites etc.
var templatesRoots = []string{"./testdata/tpls/theme","./testdata/tpls" }
var filesExt = ".htm"

//...

// Once on startup. One Gledki for the whole application.
tpls, err := gl.New(templatesRoots, filesExt, [2]string{"<%", "%>"}, false)
if err != nil {
	fmt.Print("Error:", err.Error())
	os.Exit(1)
}
tpls.Logger.SetLevel(log.DEBUG)
// …
// Later… many times, for example in every HTTP request, each in its own
// goroutine and with its own stash (string, []byte, integers, floats,
// gledki.TagFunc).
stash := gl.Stash{"generator": "Гледки", "title": "Hello"}
stash["body"] = gl.TagFunc(func(w io.Writer, _ string) (int, error) {
	// Entries of the stash of this execution can be changed from within
	// a TagFunc.
	stash["generator"] = "Something"
	return w.Write([]byte("<p>Some complex callculations to construct the body.</p>"))
})

// See used templates in testdata/tpls.
tpls.Exec(os.Stdout, "simple", stash)
// Output:
// <!doctype html>
// <html>
//     <head>
//         <meta charset="UTF-8">
//         <meta name="generator" content="Гледки">
//         <title>Hello</title>
//     </head>
//     <body>
//         <header><h1>Hello</h1></header>
//         <h1>Hello</h1>
//         <section>
//             <p>Some complex callculations to construct the body.</p>
//             <p>Changed generator to "Something".</p>
//         </section>
//         <footer>Тази страница бе създадена с Something.</footer>
//     </body>
// </html>
```

See other examples in examples_test.go and examples_calls_test.go.

`Exec` does not use the shared `Gledki.Stash`, so one Gledki can be used by
many goroutines at the same time. `Gledki.Stash`, `MergeStash` and `Execute`
are deprecated: in v0.8.0 `Execute` takes the stash as an argument, like
`Exec`, and `Gledki.Stash`, `MergeStash` and `Exec` are removed.

## Calls and functions

A template can call a few functions with values from the stash, so that fewer
values have to be prepared in Go:

```html
<img src="${IfElse(signedIn, `/img/user.svg`, `/img/users-plus.svg`)}">
<p>${Unless(signedIn, `Please sign in.`)}</p>
${If(showForm, Exec(`partials/form`))}
${Set(`title`, `Books`)}${Exec(`partials/head`)}
${Set(`showCount`, true)}${If(showCount, count)} of ${IfElse(full, 10, 5)}
${If(user.Enabled, user.FirstName)}
```

- `If`, `IfElse` and `Unless` write one of their arguments; the condition must
  be a bool in the stash or a bool field, `true` or `false`, or a call of a
  registered function, which returns a bool (`If(IsAdmin(), …)`). A template
  cannot negate a condition, so use `Unless(a, …)` instead of `If(!a, …)`.
- `Exec` executes another template file with the same stash.
- `Set` writes a value in the stash; the tags after it and the templates
  executed with `Exec` after it see the value.
- An argument is a stash key, a field of a struct in the stash (see Dot
  notation), a literal or a nested call. A literal is a string, a number (also
  negative) or `true`, `false` or `nil`, which mean the same as in Go and are
  never stash keys as arguments. It gets the type of its parameter when the
  template is compiled, so nothing is converted at execution; one, which does
  not fit, is a compile error. Values from the stash and fields are not
  converted.
- A nested call is evaluated as in Go: it runs first, and its result is
  passed (`If(IsAdmin(), …)` with a function returning a bool). The parts of
  `If`, `IfElse` and `Unless` run only when they are chosen, as the branches
  of `if`, so the file `partials/form.htmc` above is executed only when
  `showForm` is true. `Set` keeps a call, as a closure: every `${x}` after
  `${Set(`x`, Hello())}` calls `Hello` again. A result, which does not fit
  the parameter, is a compile error: `If(Hello(), …)` with `Hello` returning a
  string, and `Exec`, `If` or `Set` anywhere else than in these two places. A
  result of type `any` is checked only at execution, and a value, which does
  not fit, panics, as a value from the stash does.
  Calls can be nested as deep as in Go, only to be as in Go: programming in
  the templates is your business.

A value to write is a string, a `[]byte`, a `TagFunc`, an integer or a float;
`nil` writes nothing. Floats are written in the shortest form (2.50 as 2.5), so
for another format, for example of money, put a string in the stash. A string
is also cheaper for a number, which is written many times. A bool and named
types (`type Cents int64`) panic, and so does any number in `FtExec` and its
siblings. They are deprecated: use `Exec`.

The calls are parsed once, when the template is compiled; a wrong call is a
compile error with the file and the line. A template sees only the stash, the
exported fields of the structs in it (see Dot notation) and the registered
functions: it cannot reach anything else in the program.

The program can register its own functions in `init()`:

```go
func init() {
	gl.Func("Selected", gl.StashFunc2(selected))
}

// selected returns "selected", when the value of key in the stash is want.
func selected(s gl.Stash, key, want string) string {
	if fmt.Sprint(s[key]) == want {
		return "selected"
	}
	return ""
}
```

```html
<option ${Selected(`currency`, `BGN`)}>BGN</option>
```

A function, which returns a bool, can be a condition. So a complex condition
is written in Go, and the template only names the answer:

```go
func init() {
	gl.Func("IsAdmin", gl.StashFunc0(isAdmin))
}

func isAdmin(s gl.Stash) bool {
	u, ok := s["user"].(*User)
	return ok && u.Enabled && u.Role == "admin"
}
```

```html
${If(IsAdmin(), Exec(`partials/admin`))}
```

The function gets the stash of the execution first. As a rule it only reads it
and returns a result; `Set` is the builtin, which writes to the stash. Nothing
checks this, so a stash must not be shared by executions, which run at the
same time.

## Dot notation

When a struct or a pointer to a struct is in the stash, a tag can write its
fields, and a call can take them as arguments:

```go
stash := gl.Stash{"user": &User{FirstName: "Ana", Enabled: true}}
```

```html
<b>${user.FirstName}</b>${If(user.Enabled, ` ✓`)}
```

- The names are read as in Go, with spaces allowed around the dot. Fields of
  embedded structs work too. There is only one dot, and calling methods is not
  supported yet.
- A key with the whole name (`"user.FirstName"`) in the stash comes first.
- When the value, the field or the struct is missing, or the pointer is nil,
  nothing is written, and an argument is nil, so a missing condition panics. A
  wrong name is not reported when the template is compiled.
- A tag writes a field as any other value: a bool, a named type and a pointer
  (`*string`) panic. An argument keeps its type, so a field of type bool can be
  a condition. Fields are not escaped.
- **A template can write any exported field of a struct in the stash:
  `${user.LoginPassword}` writes the password.** Only the fields named in the
  templates are read, but the programmer is responsible for what is put in the
  stash and for who may write templates. When a struct has secret fields, put
  another one, with only the allowed fields, in the stash.
- A struct must not be changed by another goroutine, while a template, which
  reads it, is executed.
- After an update from a version without dot notation, delete the compiled
  files (`*.htmc`).

All the rules are in the section [Dot
notation](https://pkg.go.dev/github.com/kberov/gledki#hdr-Dot_notation) of the
package documentation.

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
they go into the stash.

# TODO (May be some day...)

* Think of ways to allow usage of embedded filesystems.
