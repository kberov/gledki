# Gledki (Гледки)

Package gledki assembles text from template files and Go functions, using a
subset of Go syntax. It evolved from a preprocessor for [fasttemplate] and is
still evolving.

## Synopsis

Simple usage in the style of fasttemplate:

	// Once on startup. One Gledki for the whole application.
	tpls, err := gl.New(Roots, filesExt, [2]string{"<%", "%>"}, false)

	if err != nil {
		fmt.Print("Error:", err.Error())
		os.Exit(1)
	}

	// Later… many times, for example in every HTTP request, each in its own
	// goroutine and with its own stash (string, []byte, gledki.TagFunc).
	stash := gl.Stash{"generator": "Гледки", "title": "Hello"}

	stash["body"] = gl.TagFunc(func(w io.Writer, _ string) (int, error) {
		// Entries of the stash of this execution can be changed from within
		// a TagFunc.
		stash["generator"] = "Something"
		return w.Write([]byte("<p>Some complex calculations to construct the body.</p>"))
	})

	// See used templates in testdata/tpls.
	_, _ = tpls.Exec(os.Stdout, "simple", stash)
	// simple.htm

	<%wrapper partials/simple_layout%>
	<%include partials/simple_header%>
	<h1><%title%></h1>
	<section>
		<%body%>
		<p>Changed generator to "<%generator%>".</p>
	</section>
	<%include partials/simple_footer%>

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
	//             <p>Some complex calculations to construct the body.</p>
	//             <p>Changed generator to "Something".</p>
	//         </section>
	//         <footer>Тази страница бе създадена с Something.</footer>
	//     </body>
	// </html>

Use stavki to generate any HTML dynamically from within Go, for example in a
function, which some middleware calls for all handlers:

	stash[`signOutButton`] = If(
		!auth.SessionIsAboutToExpire(c),
		AnyHTML(
			userNames,
			groupName,
			Button(Attrs{
				`hx-put`:       `/sign/out`,
				`class`:        `button error`,
				`hx-target`:    `main.container`,
				`onclick`:      `hide('#sign_menu')`,
				`hx-indicator`: `#loading`,
			}, `Sign Out`),
		),
	)

Define your own functions to be called from within templates:

	func init() {
		gl.Func(`selectIf`, gl.StashFunc2(selectIf))
	}

	func selectIf(_ gl.Stash, value, wanted string) string {
		if value == wanted {
			return `selected`
		}
		return ``
	}

Wrap and include files, when a template is compiled (on its first use):

	${ # comments about book.htm, removed upon compilation. }
	${wrapper layouts/default}
	${flashes}
	${include partials/books_new}

	// Complex pages
	<!-- layouts/default.htm -->
	<div id="sign_menu" class="card is-hidden">
		${
			IfElse(
				IsUserSignedIn, signOutButton,
				Exec(`partials/sign_in_up_buttons`),
			)
		}
	</div>
	<main class="container">
		${content}
	</main>

	<!-- partials/books_new.htm -->
	<title>App Name / ${form_title}</title>

	${book_errors_style}
	<form hx-post="${scheme_host}/books/new" hx-target="main.container"
	  hx-indicator="#loading" class="book_form">
	  <div class="row">
		<div class="col-12">
		  <header>
			<h3>${form_title}</h3>
		  </header>
		  <div id="book_message" class="form_errors">${message}</div>
		</div>
		<!-- ... -->
		<div class="col-6" id="publish_date_field">
			${include partials/books_publish_date_field}
		</div>
		<!-- ... -->
		<select class="book_language" ${IfElse(is_published, `disabled`, `name="book_language"`)}>
		  <option value="bg" ${selectIf(language, `bg`)}>Български</option>
		  <option value="en" ${selectIf(language, `en`)}>English</option>
		  <option value="de" ${selectIf(language, `de`)}>Deutsch</option>
		</select>
		<!-- ... -->
		<table id="editions_table" class="${Unless(has_editions, `is-hidden`)}">
		  <thead><tr>
			<th>Year</th><th>Publisher</th><th>Price (${currency_value})</th>
		  </tr></thead>
		  <tbody>
			${Each(editions, Exec(`partials/books_edition_row`))}
		  </tbody>
		</table>
	  </div>
	</form>

Package gledki started as a small wrapper around fasttemplate with two
directives, `wrapper` and `include`. A page can be compiled from as many files
as you need, wrapped and included recursively.

The logic stays in Go: a [TagFunc] or a function, registered with [Func],
prepares a piece of the output, and the template only says where it goes. There
is no new template language to learn.

The output can be any text, not only HTML: the program in examples/book makes a
book in Markdown, with a cover, contents and chapters.

One [Gledki] can be used by many goroutines at the same time, when each passes
its own stash to [Gledki.Exec]. [Gledki.Stash], [Gledki.MergeStash] and
[Gledki.Execute] are deprecated: in v0.8.0 Execute takes the stash as an
argument, as Exec does now, and the other two and Exec are removed.

Ah, and „gledki (гледки)“ means "views" in Bulgarian.

## Features

  - Speed. Gledki has the syntax of fasttemplate and compiles the templates
    with it, but executes them through its own steps, cut once with code from
    fasttemplate, and is even faster than it. It is ten to nineteen times
    faster than [text/template] with values and TagFuncs, and two to eight
    times faster with numbers, fields, conditions and calls. See
    BenchmarkCompare in gledki\_compare\_test.go and the section Speed in
    README.md.
  - Compile-time template directives `wrapper path/to/file`
    and `include path/to/file`.
  - Strict separation of concerns. No templates intermingled with ifs and
    elses. No hard-to-read template files. Programming stays in Go. Templates
    only call functions, written in Go. Calls can be nested, as in
    ${Upper(Trim(name))}, but a tag with more than 50 calls and dots one in
    another logs a warning: write such logic in Go.
  - Two ways of use: TagFuncs made in Go, and calls in the templates (see Two
    ways of use).
  - Templates are compiled on first use. Calls are written in a very small
    subset of Go syntax (names, literals and calls). They are parsed once,
    when the template is compiled. Our own small and fast parser reads the
    usual calls. Anything rarer, for example "\\x7d" or 0xff, is read by
    [go/parser.ParseExpr]. Compiled templates are kept in memory and
    their compiled text in compiled files on disk. Set [CacheTemplates] to
    false during development to detect changes in template without restart.
  - Assign values to stash keys from within the template with the builtin Set;
    [Set] is also exported, so the same function can be used from Go.
  - Conditions are supported via builtin functions [If], [IfElse], [Unless].
  - Loops with the builtin [Each]: ${Each(items, Exec(`row`))} writes the row
    for every item, as a for loop in Go; Each is also exported. A function of
    the user can take a call not yet run with a parameter of type [Deferred]
    and write its own loop.
  - Dot notation `user.FirstName` for the fields of a struct in the stash.
  - Deep data from JSON or YAML: [SetDeep] flattens it into the stash, so
    ${schema.spec.namePrefix} and ${schema.spec.ports.0} are ordinary
    placeholders (see Deep data).
  - Functions, provided by the user.
  - More output types. In addition to the types supported by fasttemplate,
    Gledki also writes integers and floats. A function of the user can take a
    parameter of any type, also a type of the program, but it must return a
    type that can be written (see Values).
  - Comments `${# …}` are removed when the template is compiled.
  - The builtin Exec executes another template file with the same stash at
    run time, so a part can be chosen by a condition:
    ${If(showForm, Exec(`partials/form`))}.
  - Nested calls as in Go; the parts of If, IfElse and Unless run only when
    they are chosen.
  - Several root folders, walked in their order ([Gledki.Roots]), for themes
    and multi-domain sites. Nothing outside them is read or written (see
    Roots).
  - Delimiters of your choice ([Gledki.Tags]).
  - Wrapping, including and Exec are limited by [Gledki.IncludeLimit], so a
    template cannot include itself forever.
  - Clear errors: a compile error names the template file and the line; at
    run time a panic names the template with the chain of Exec calls, the call
    and the argument.
  - One Gledki can be used by many goroutines at the same time, each
    execution with its own stash.
  - The template files can be loaded all at once by [New], when its parameter
    loadFiles is true, or each one when it is needed.
  - Names in any alphabet, as in Go: ${потребител.Име}.
  - Ready components in the package [github.com/kberov/gledki/stavki]: the
    HTML tags, If, IfElse, Unless and Set, which return a [TagFunc] and can
    be used also with fasttemplate alone. stavki can also be used without any
    template: [stavki.WriteValue] writes a component or any other value
    directly to an [io.Writer], such as the http.ResponseWriter of net/http
    (over HTTP/1 and HTTP/2 alike), and [stavki.ToHTML] returns its HTML as
    a string. See also the [examples of stavki].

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

## Two ways of use

TagFuncs made in Go (with [github.com/kberov/gledki/stavki]). The program
decides everything in Go and puts in the stash values and functions of type
[TagFunc]: the ones that the HTML tags of stavki and [stavki.If],
[stavki.IfElse], [stavki.Unless] and [stavki.Set] return ([If], [IfElse],
[Unless] and [Set] of Gledki are their wrappers), and the ones that its own
functions of higher order return. The template has only tags and knows nothing about the
logic, and [Gledki.Exec] only writes the values in place of the tags. Executing
such a template is the fastest, because it has only tags (see the page with
TagFuncs in the section Speed in README.md), and it separates the logic from
the output completely. But everything is prepared in Go before the execution,
and If, IfElse and Unless make a new TagFunc for a non-empty string, a \[]byte
or a number each time they are called. See the example TagFuncs.

Calls in the templates. The template calls the builtins and the functions of
the user (see Calls and Functions of the user). The logic is still in Go, but
the template chooses what to call and when. This is more convenient, and still
two to five times faster than [text/template].

Both ways can be used in one template. A stash key, equal to the content of a
tag, wins over a call (see Calls). For the difference between the Go function
If and the builtin If in a template see How a call runs.

## Terms

Basic:

  - Delimiters - the starting and the ending sequence of characters that
    separate the tags from the text for output. They can be any combination of
    characters that are rarely used in the text of the template. They are
    passed to [New] (see [Gledki.Tags]); the examples in this documentation
    use `${` and `}`.
  - Tag or placeholder - everything between the delimiters. Note that
    the tag is everything, including spaces. For `${ a tag }` the tag is
    `" a tag "`. During preprocessing Gledki removes the leading and
    trailing spaces, so `" a tag "` becomes `"a tag"`. This means that you
    can safely write `${ a key }` and know that only "a key" will be looked
    for in the stash.
  - Stash - a map\[string]any. It is used to assign any type of data to a
    key, so that the tags that match the keys are replaced with their
    values.

The documentation uses these words for the different notions of a template:

  - template file: a file on disk under one of the [Gledki.Roots], for
    example `tpls/myhandler/view.htm`. The methods take its `path` without the
    root and the extension: `myhandler/view`. The first file, found in the
    roots, is used (see Roots).
  - template text: the content of a template file.
  - compiled text: the template text with the directives `wrapper` and
    `include` replaced by the texts of their files, and without comments. Only
    the placeholders are left in it. [Gledki.Compile] returns it.
  - compiled file: the file with the compiled text, for example `view.htmc`
    (see [CompiledSuffix]). It is in the first of the [Gledki.Roots], in the
    same folder as the template file in its own root. It is made again, when
    one of the template files it was made from is changed, so it never has to
    be deleted.
  - parsed template: the compiled text, cut once into pieces of text and tags,
    so that executing it only writes the output.
  - compiled template: the compiled text and its parsed template, kept in
    memory.

## Roots

Template files and compiled files are read and written only inside the
[Gledki.Roots]. A path, which goes out of them, is an error, which names the
path: `../`, which climbs above the root; an absolute path outside every root;
a symbolic link, which points out of its root or which is an absolute path
(even when it points inside). For `include` and `wrapper` the error names also
the template file and the line.

`../` never leaves the root, in which the file is looked for: `partials/../menu`
is allowed, because it stays in the root, but `../common/menu` is an error. To
use a template of another root, write its name without `../`, because every
name is looked for in all the roots in their order.

A file, which is missing in a root, is looked for in the next root. A path,
which goes out, is an error at once: going on quietly would take a template
with the same name from another root and would hide the mistake. So is every
other error: a folder, which cannot be read, or a part of the path, which is a
file and not a folder.

An absolute path is compared with the roots by its letters. Give it as the
root was given: a path, in which the symbolic links are resolved (for example
by [filepath.EvalSymlinks]), is not inside a root, given through them.

Give the roots from the most specific to the most common. For the site слово.бг
with the theme winter:

	[]string{
		"root/sites/слово.бг/themes/winter", // its own look of the theme
		"root/sites/слово.бг",               // its own templates
		"root/themes/winter",                // the theme, shared by the sites
		"root/common",                       // everything else
	}

For example.com without a theme:
`[]string{"root/sites/example.com", "root/common"}`. With the reverse order
the common template would always be taken.

The search starts again from the first root for every `include`, `wrapper` and
Exec, also in a template found in the last root. So a theme has only the
templates it changes, for example only `menu.htm`: the common `page.htm`
includes the menu of the theme. The last root has everything else.

Each site has its own Gledki instance and one Gledki serves one site. See the
example New (ManySites). You keep them by the name of the site, which the
program knows, and not by the Host of the request: a visitor can send any Host.
Do not change Gledki.Roots, while templates are executed.

The compiled files are written in the first root, and its missing folders are
made: for слово.бг the common `page.htm` is compiled to
`root/sites/слово.бг/themes/winter/page.htmc`. So give the own folder of the
site first, as above, and let the program write in it: sites with the same
first root make the compiled files of each other again, and without
permission to write every new process compiles again.

The folder of a site may contain its own theme, as above, but do not
give as a root a folder, which contains the folders of other sites (`root`
before `root/common`): it would let a site reach the templates of the other
sites, because their paths are inside that root.

## Calls

Since v0.7.11 a template can call a few Go functions (builtins) with values
from the [Stash], so that fewer values have to be assigned as stash values in
Go:

	<img src="${ IfElse(weHaveAUser, `/img/usr.svg`, `/img/usr-plus.svg`) }">
	${ If(showForm, Exec(`partials/form`)) }

A template sees only the stash: a name in it is a stash key, never a variable,
function or package of the Go program. It can call only the builtins below and
the functions that the program registers with [Func] (see Functions of the
user); a call of any other function stays a placeholder. So a template can use
the values that the program puts in the stash and the exported fields of
the structs under stash keys (see Dot notation), but it cannot reach anything
else in the program.

The builtins are [If], [IfElse], [Unless] (the opposite of If, since a
condition cannot be negated in a template), Exec (it executes another template
file with the same stash and writes its output, like [Gledki.Exec]), [Set]
(${Set(`key`, value)} writes the value under key in the stash and writes
nothing to the output), [Each] (${Each(items, Exec(`row`))} writes the row
for every item) and Get (${Get(`app.spec.type`)} returns the value of the
stash key "app.spec.type", which Go does not read as a name; see Dot
notation).

The condition of If, IfElse and Unless must be a boolean value in the stash, a
struct field of type `bool`, `true` or `false`, or a call of a function of the
user that returns a `bool` (${If(IsAdmin(), …)}, see Functions of the user).
Any other value from the stash or a field (also a missing one) panics, and the
panic names the template (with the chain of Exec calls), the call and the
argument; any other literal is a compile error.

An argument is one of:

  - a stash key (IsUserSignedIn): its value from the stash;
  - a dotted name: the value of a field of a struct in the stash, for example
    ${If(user.Enabled, user.FirstName)} (see Dot notation);
  - a literal: a string in backticks or double quotes ("partials/form"); an
    integer or a float, also a negative one (3, -1.5); or true, false; or nil
    (see Literals);
  - a nested call: as in Go, it runs first and its result is passed -
    ${If(IsAdmin(), …)}, ${Upper(Name())}. Only the parts of If, IfElse and
    Unless, a parameter of type [Deferred] (as the row of Each) and the value
    of Set are deferred: in the example above
    Exec(`partials/form`) runs only when showForm is true, as a branch of if
    in Go. See How a call runs.

Nothing else is allowed: no operators (a minus right before a number is
part of the number) and no characters ('a'). The logic stays in Go; the
template only calls. The tag content is parsed with [go/parser.ParseExpr] once,
when the template is compiled; a wrong call of a builtin is a compile error
with the template file and the line, and a call of an unknown function stays a
placeholder and is logged as a warning. When the template is executed, the
stash wins: if it has a key equal to the tag content, its value is written to
the output, and no call is invoked.

Only [Gledki.Exec] (and [Gledki.Execute]) run calls. An end delimiter inside a
literal (`${IfElse(a, "}", "x")}`) ends the tag, so such a call is a compile
error. To write a delimiter, use an escape sequence in a double-quoted string:
"\\x7d" is "}" (U+007D RIGHT CURLY BRACKET), so `${ If(true, "\x7d") }` writes
"}", and "\\x24\\x7b" is "${". In a string in backticks there are no escapes. See
[Unicode charts] and [Strings in Go]. Nested Exec calls are limited by
[Gledki.IncludeLimit]; a [TagFunc] in the stash that calls [Gledki.Exec] itself
starts the count again.

## Values

A value is written, when it is a string, a \[]byte, an integer (int, int8 to
int64, uint, uint8 to uint64), a float (float32 or float64) or a [TagFunc]; nil
writes nothing. A value of any other type panics, also a bool and any arbitrary
type of the current program, such as `type Cents int64`. This is true for the
values in the stash, for the fields of the structs in it, written by tags (see
Dot notation), for the results of calls and for the arguments that [If],
[IfElse] and [Unless] write.

Integers are written in decimal. A byte is a uint8 and a rune is an int32, so
they are written as numbers too. Floats are written in the shortest exact form,
without an exponent: 2.50 as 2.5 and 1e6 as 1000000. There are no options for
the format, because it is logic. For another format, for example of money, put
a string in the stash:

	stash["price"] = strconv.FormatFloat(price, 'f', 2, 64) // 2.50

A number is made a text every time it is written, so when the same number is
written many times, a string is cheaper.

## Dot notation

When a struct or a pointer to a struct is in the stash, a tag can write its
fields, and a call can take them as arguments:

	type User struct {
		FirstName     string
		Enabled       bool
		LoginPassword string
	}

	stash := gledki.Stash{"user": &User{FirstName: "Ana", Enabled: true}}

Then \<b>${user.FirstName}\</b> writes \<b>Ana\</b>, and
${If(user.Enabled, user.FirstName)} writes Ana.

A dotted name is a name, a dot and a name: a stash key and a field. It is read
with [go/parser.ParseExpr], so the names are Go identifiers (потребител.Име
too), and there may be spaces and comments around the dot, as in Go. A new line
may be only after the dot. All this is removed, when the template is compiled:
${ user . FirstName } becomes ${user.FirstName}. Spaces inside a name are not
removed, so ${us er.FirstName} is not a dotted name.

In the arguments of a call the spaces stay in the text of the call that the
messages show, but the name is the same: in ${If(u, user . FirstName)} it is
user.FirstName.

A field is only one dot deep. A name with more dots, ${a.b.c}, is a stash key
with the whole path, as [SetDeep] makes it (see Deep data), in a tag and in an
argument: ${If(a.b.c, `x`)} takes the value of the key "a.b.c". The spaces
around its dots are removed too: ${ a . b . c } becomes ${a.b.c}. As
arguments, nil.X, true.X and false.X are a compile error, also with more dots,
because nil, true and false are literals there:

	template file path/to/page.htm, line 2: nil is a literal and has no fields: nil.X

A part, which is not a name, can be only in a tag, where it is written as it
is, because Go does not read it as a name: the number in ${a.list.0}, a key
with a dash, such as ${app.spec.node-name}, and a key, which is a keyword of
Go, such as ${app.spec.type} (type, default, range, select, func, map …).
Such a key cannot be an argument: ${If(app.spec.type, `x`)} is a compile
error ("expected selector or type assertion, found 'type'"), and in a tag
with spaces, ${ app . spec . type }, it writes nothing. In such cases use the
builtin function Get, which takes the key name as a string:

	${If(Get(`app.spec.type`), `x`)}
	${Each(Get(`app.node-pools`), Exec(`pool`))}

Use Get only for such a key. For any other key write the name itself,
${If(app.tls, `x`)}, and not ${If(Get(`app.tls`), `x`)}:

  - the name is shorter and faster: Get is one call more;
  - for a field of a struct in the stash, such as user.Name, only the name
    works: Get(`user.Name`) looks only for the stash key "user.Name";
  - Set keeps a call, not its result (see How a call runs):
    ${Set(`on`, app.tls)} puts the bool in on, and ${If(on, `x`)} works;
    ${Set(`on`, Get(`app.tls`))} puts the call in on, and ${If(on, `x`)}
    panics, because on is a TagFunc, not a bool.

In a tag alone Get is not needed: ${app.spec.type} writes the value of the
key. A [TagFunc] under the key gets the key as its tag, as without Get, and
Get passes it to a function as a value, without running it.

The directives `include` and `wrapper` are recognized before dotted names, so
${include .X} is not the dotted name include.X: it includes the file ".X" +
[Gledki.Ext], for example ".X.htm".

The value is taken in this order, when the tag is written or when the call
runs:

  - When the stash has a key with the whole name ("user.FirstName"), its value
    is written, also when it is nil.
  - Otherwise it is resolved as the field of the struct under the key `user`.
    The struct can be a value or a pointer, but not a pointer to a pointer.
    Because it is read only then, a value that a call before it has put under
    user is seen, also in the templates executed with Exec. A call kept with
    Set reads the field each time it runs.
  - Otherwise there is no value. A tag writes nothing, and an argument is nil,
    as for a missing key. So a missing condition panics. This is so, when the
    stash is `nil` or has no key `user`, when the value under it is `nil`, a
    `nil` pointer, a map or anything else but a struct, when the struct has no
    such field or the field is not exported, when two embedded structs on the
    same level have it, and when it comes from an embedded struct through a nil
    pointer. So a wrong name is not reported: the type of the value is not
    known, when the template is compiled.

Calling methods is not supported yet. Only fields are looked for, so for a
method there is no value. The fields of embedded structs work as in Go:
${user.ID} also writes the field ID of a struct that is embedded in the
struct under user.

In a tag a struct field is written the same way a value in the stash is (see
Values). So a bool, a type of the current program and a pointer (\*string)
panic, and a `nil` interface writes nothing. A [TagFunc] is called with the
whole name (user.Body) as its tag. A `nil` TagFunc panics, also when it is a
field that the program has not set.

As an argument a field keeps its own type and value, and nothing is converted.
Its type is checked when the call runs, as for a value from the stash: a bool
can be a condition, and a field of `type Code string` fits a parameter of type
Code. For a field of an interface type the argument is the value in it. A
TagFunc is called with the whole name as its tag here too. A function can also
take the whole struct: for ${Badge(user)} its parameter is a \*User, when the
stash contains a key with associated pointer to a User struct as its value.

A template can write any exported field of a struct in the stash:
${user.LoginPassword} writes the password. Gledki reads only the fields that
are named in the templates, but it does not know which ones are secret. The
programmer is responsible for what is put in the stash and for who may write
templates. When a struct has secret fields, put another one, with only the
allowed fields, or only the needed values in the stash:

	stash := gledki.Stash{"user": PublicUser{FirstName: user.FirstName}}

Fields are not escaped, as no other value is. Escape them in Go, before they go
in the stash, or with a function that the program registers (see Functions
of the user), for example ${Escape(user.FirstName)}.

Gledki does not change the stash for a dotted name, and never changes the
struct, but it reads the struct during the execution. Many executions may read
one struct at the same time. When another goroutine changes it meanwhile, it is
a data race, as anywhere in Go. Each execution still needs its own stash.

The place of a field is looked for by name once and is remembered for the last
type under the key. When structs of different types take turns under one key,
it is looked for each time, which is slower. The same is true, when
[CacheTemplates] is false. A field of type string or \[]byte is written to the
output buffer without an allocation (a string only when the writer has a
WriteString method). For a number only its text may be allocated. As an
argument, a string field from a pointer to a struct usually costs one
allocation each time the call runs, and a bool costs none. For a value that
is used many times, a key of its own is cheaper:

	stash["firstName"] = user.FirstName

The names are read as in Go, but the following things behave differently for
reasons that may not be obvious:

  - A missing value or field, or a nil pointer, writes nothing, or is nil as an
    argument. In Go it is a compile error or a panic.
  - A stash key with the whole name is replaced first with its value, if found.
    If we have a stash key `user.Name`, it is used. The field `Name` of the
    stash key `user` is shadowed, because the engine always looks first for the
    whole tag and executes the dot notation only if such key is not found.
  - Methods are not supported, and they do not hide fields. In Go a method hides
    a field with the same name that is embedded deeper, and on the same level
    the name is ambiguous. Here the field is used.
  - A field is only one dot deep; more dots are a stash key with the whole
    path. There are no parentheses around the names.
  - Because the tags are simply strings, in the tags ${nil.X}, ${true.X} and
    ${false.X} the name before the dot is a stash key, so ${true.X} writes the
    field X of the struct under the key "true".

## Deep data

Data, which the program has not seen before, for example settings parsed from
JSON or YAML, is a tree of maps. [SetDeep] flattens it into the stash, once,
in Go, before the execution: every node and leaf gets a key with its whole
path. So the template takes only what it needs, without any new syntax, and
every placeholder is one lookup in a map, as fast as any other value:

	var data map[string]any
	json.Unmarshal(settings, &data) // {"spec": {"namePrefix": "shop", "tls": true,
	                                //  "ports": [443, 80], "containers": [{"name": "web"}]}}
	stash := gledki.Stash{}
	gledki.SetDeep(stash, "app", data)

	// in a template file
	name: ${app.spec.namePrefix}-web
	port: ${app.spec.ports.0}
	${If(app.spec.tls, `tls: on`)}
	${Each(app.spec.containers, Exec(`container`))}

	// container.htm: the keys of the item are its own
	- ${name}

The idea comes from kro ([https://kro.run]), whose resources are written with
${schema.spec.namePrefix}; see the example SetDeep. SetDeep walks down through
map\[string]any (like Stash) and map\[any]any with string keys (as
gopkg.in/yaml.v2 makes it), and through \[]any:

  - every map gets its key too, so a whole part can be passed to a function:
    ${Bucket(app.spec.input)};
  - every item of a list gets a key with its number: "app.spec.ports.0";
  - a list, whose items are all maps, becomes a \[]Stash of flattened items,
    ready for Each; any other list stays as it is, for a function, which takes
    the whole list; an empty list stays a \[]any too, and Each, as any \[]Stash
    parameter, takes it as no items, so the same template works with and
    without items; a null instead of a list is a nil leaf, and Each panics
    with it as with a missing key (encoding/json writes a nil slice of Go as
    null): put an empty \[]any under its key in Go;
  - everything else is a leaf and is written as any value in the stash (see
    Values): a bool panics, when it is written, but can be a condition;
    encoding/json makes every number a float64, written as 3 or 1000000; a
    time.Time panics;
  - a tree deeper than [stavki.DeepLimit] levels panics: a map, made in Go,
    which contains itself, would never end. It is not [Gledki.IncludeLimit],
    which limits nested executions.

A key, a part of which is a keyword of Go, has a dash or is a number, such
as "app.spec.type", is used in a tag as it is, ${app.spec.type}, and can be
used as an argument with the builtin Get: ${If(Get(`app.spec.type`), `x`)}
(see Dot notation).

A template does not call methods. Put their results in the stash in Go
(stash\["user.fullName"] = u.FullName()), register a function, which calls the
method (see Functions of the user), or put the method itself in the tree as a
TagFunc, when it has its signature: it runs only when the template reaches the
tag (see the example SetDeep (Method)):

	gledki.SetDeep(stash, "user", map[string]any{
		"name":  u.Name,
		"badge": gledki.TagFunc(u.WriteBadge),
	})

## Literals

The literals `true`, `false` and `nil` mean the same as in Go, so when used as
arguments, they are never stash keys. (Note: A tag that is only a name, such
as ${true}, is not a call, so it is still a key.) Numbers are written as in Go
too: 10, 1\_000, 0xff, 2.5, 1e3. An integer with an extra 0 in front is octal:
010 is 8, and 08 is a compile error. For the text 010 write the string `010`.

A literal gets the type of its parameter once, when the template is compiled,
by the rules of Go for constants without a type. For a function of the user
with an int64 parameter 3 is an int64, with a float64 parameter it is a
float64; with a parameter of type any it is an int (and 3.0 is a float64).
Named types work too: `GB` fits a parameter of `type Code string`. A literal
that does not fit is a compile error with the template file and the line,
for example 3.5 for an int, 300 for a uint8, a string for a bool or a \[]byte,
or nil for a string:

	If(`signedIn`, name): argument 1: `signedIn` does not fit bool

So nothing is converted at execution time. The values from the stash and the
fields are not known before that: their types are checked when the call runs,
and they are never converted. An int from the stash panics for an int64
parameter.

For a parameter of type TagFunc nil is a nil TagFunc. Calling it panics, and so
does returning it as the result, because it is called to be written. So a
function that may get nil must check for it first.

In the parts that If, IfElse and Unless write, a number becomes the text, as
it would be written (see Values), so ${If(u, 2.50)} writes 2.5; to output 2.50
you have to write the string `2.50`. There true and false are a compile error,
and nil writes nothing. Set keeps any literal, so after ${Set(`show`, true)}
the key show can be a condition.

## How a call runs

When the execution reaches a tag that is parsed as a call, three things
happen. First the arguments get their values: a stash key its value, a dotted
name the value of the field (or of the key with the whole name), a literal its
ready value and a nested call its result (see below). Then the function is
called with these values. Last, its result is written at the place of the tag,
as a stash value is (see Values): a TagFunc is called with the writer.

The builtins If, IfElse and Unless in a template are not the Go functions [If],
[IfElse] and [Unless]. The Go functions are called in Go: they choose the
argument and return a [TagFunc] that is put in the stash and writes the
chosen argument later, when fasttemplate reaches its tag. In a template the
builtin chooses the argument and writes it to the output at once, when the tag
is executed. No TagFunc is made, which saves one allocation for every call.

A nested call is evaluated as in Go. There are four rules, and a Go programmer
knows them all:

 1. The arguments are evaluated first, as f(g()) in Go: the nested function
    runs before the outer one, and its result is passed. So ${If(IsAdmin(), …)}
    works with a function that returns a bool, ${Upper(Name())} with one
    that returns a string, and a parameter of type any gets the value, not a
    function. A TagFunc that a nested function returns is passed as it is,
    and when it is written, it gets the text of the call that writes it as
    its tag.
 2. The parts of If, IfElse and Unless run only when they are chosen, as the
    branches of if in Go: in ${If(u, Exec(`p`))} the file `p` is executed
    only when u is true. Such a part gets a TagFunc that runs the nested call
    when it is written.
 3. Set keeps a call, as x := func() T { … } in Go keeps a closure: after
    ${Set(`x`, Hello())} every ${x} calls Hello again, after
    ${Set(`x`, Exec(`p`))} it executes the file `p` again, and after
    ${Set(`x`, If(u, `a`))} it reads u again. So the key x holds a TagFunc,
    and ${If(x, …)} panics, as a function is not a bool in Go.
 4. A parameter of type [Deferred] gets the call not yet run, as a func
    parameter in Go gets a function: the function of the user, for example
    Each, runs it when and as many times as it wants, and every time anew.
    Deferred takes only a call: a nested call, or a stash key or a field,
    whose value is a call (a TagFunc, for example one kept with Set); the
    value of a key is read every time the call runs. Any other value panics
    then, and a literal is a compile error (see below).

The result must fit the parameter, as in Go: it must be assignable to it (a
named type, type Code string, does not fit a string parameter). A result of
type any is checked at execution, and a value of another type panics, as a
value from the stash does. Anything else is a compile error with the template
file and the line. If, IfElse, Unless, Exec and Set write and have no value, so
they can be nested only as a part of If, IfElse or Unless, for a parameter of
type Deferred or as the value of Set:

	If(Hello(), `x`): argument 1: Hello() returns string, not bool
	Upper(Exec(`p`)): argument 1: Exec(`p`) has no value; only a part of If,
	IfElse or Unless, a Deferred parameter and the value of Set can be such a
	call
	Each(items, `-`): argument 2: Deferred takes only a call, not the literal `-`

Calls can be nested as deep as in Go. This is only so to be as in Go: the
logic belongs to Go, and the templates should only call. Programming in the
templates is the business of the user and not recommended.

## Functions of the user

The program can register its own functions for the templates with [Func], made
ready by one of the adapters [StashFunc0], [StashFunc1] and [StashFunc2] (the
number is the count of arguments in the template). Register them in init(),
before any template is compiled:

	func init() {
		gledki.Func("Selected", gledki.StashFunc2(selected))
	}

	// selected returns "selected", when the value of `key` in the stash is `want`.
	func selected(s gledki.Stash, key, want string) string {
		if s[key].(string) == want {
			return "selected"
		}
		return ""
	}

and call them like the builtins:

	<option ${Selected(`currency`, `BGN`)}>BGN</option>

A name can be registered only once in a program. When packages, for example
plugins, register functions for the same templates, give their names a prefix
of the package: ${shop\_Price(item)}. A dot cannot be in the name, because
${shop.Price} is dot notation.

A function that returns a bool can be the condition of If, IfElse and
Unless. So a condition, however complex, is written in Go, and the template
only names the answer. Gledki does not support operators on purpose: to
strictly separate the concerns, programming and output, and so that the user
does not have to learn a new language:

	// in Go
	func init() {
		gledki.Func("IsAdmin", gledki.StashFunc0(isAdmin))
	}

	func isAdmin(s gledki.Stash) bool {
		u, ok := s["user"].(*User)
		return ok && u.Enabled && u.Role == "admin"
	}
	// in a template file
	${If(IsAdmin(), Exec(`partials/admin`))}

A nested call of a function of the user runs first, as in Go, also for any
other parameter (see How a call runs). Only a parameter of type [Deferred]
gets the call not yet run, so the function can write it many times, as Each
does, or not at all (see the example of Deferred):

	func times(_ gledki.Stash, n int, content gledki.Deferred) gledki.TagFunc
	// in a template file
	${Times(2, Exec(`partials/row`))}

Such a function can also choose and prepare the items in Go and pass them to
[Each] (see the example Each (ForEachItem)).

A parameter can have any type. A literal is converted to it, when the template
is compiled (see Literals), so ${Stars(3)} calls this function with int64(3):

	func stars(_ gledki.Stash, n int64) string {
		return strings.Repeat("*", int(n))
	}

The stash of the current execution is passed first. As a rule, a function only
reads it and returns a result; [Set] is the builtin that writes to the stash.
Nothing checks this: the stash is a map, and a function can write to it. Then
a written value can be used with its tag after the call and in the templates
executed with Exec after it. A written key, equal to the content of a
later call tag, wins over that call, as any stash key does. So, as with Set, a
stash must not be shared by executions that run at the same time (see
[Gledki.Exec]).

## Missing features from text/template

Gledki does not try to have all the features of [text/template]. It has only
what makes a template convenient to write, and no more, so that the template
stays easy to read: the logic is in Go, and the template only calls it. Almost
all that text/template has, and Gledki has not, can be done with a function of
the user (see Functions of the user). The table says how. The mark ☕ says that
fasttemplate does not have it either:

	text/template         Gledki, with a function in Go           fasttemplate

	eq, lt, and, or, not  a function, which returns bool:         ☕
	                      ${If(IsAdmin(), Exec(`p`))}
	else if               IfElse as the part else of IfElse:      ☕
	                      ${IfElse(a, `x`, IfElse(b, `y`, `z`))}
	with                  If with a function, and user.Email in   ☕
	                      the part
	pipelines: x | f | g  nested calls: ${G(F(x))}                ☕
	variables: $x := f    Set: ${Set(`x`, F())}                   ☕
	range over a map, an  a function, which makes a []Stash and   ☕
	int, a func           passes it to Each (see the example
	                      Each (ForEachItem))
	range $i, $v := …     the function writes the number into a   ☕
	                      copy of the item
	range … else          IfElse with a function, which says if   ☕
	                      there are items
	break, continue       the function chooses the items before   ☕
	                      it passes them to Each
	fields: a.b.c, m.key  SetDeep, a function, or a key of its    ☕
	                      own in the stash (see Deep data)
	methods: user.Name    a function, which calls the method, or  ☕
	                      the method as a TagFunc (see Deep data)
	index, slice, len     a function: ${Len(items)}               ☕
	print, printf, html,  a function; for HTML stavki.Escape      ☕
	js, urlquery
	three or more         a function, which reads the rest from   ☕
	arguments             the stash
	a result (T, error)   the function panics with the error      ☕
	define, template,     a file and Exec, include or wrapper     ☕
	block
	missingkey=error      a function, which panics for a missing  ☕
	                      key; If and Each do it already

☕ Implement it yourself in Go and use it as a [fasttemplate.TagFunc], as
stavki does. This is how Gledki started to evolve.

[fasttemplate]: https://pkg.go.dev/github.com/valyala/fasttemplate
[TagFunc]: https://pkg.go.dev/github.com/kberov/gledki#TagFunc
[Func]: https://pkg.go.dev/github.com/kberov/gledki#Func
[Gledki]: https://pkg.go.dev/github.com/kberov/gledki#Gledki
[Gledki.Exec]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Exec
[Gledki.Stash]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Stash
[Gledki.MergeStash]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.MergeStash
[Gledki.Execute]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Execute
[text/template]: https://pkg.go.dev/text/template
[go/parser.ParseExpr]: https://pkg.go.dev/go/parser#ParseExpr
[CacheTemplates]: https://pkg.go.dev/github.com/kberov/gledki#CacheTemplates
[Set]: https://pkg.go.dev/github.com/kberov/gledki#Set
[If]: https://pkg.go.dev/github.com/kberov/gledki#If
[IfElse]: https://pkg.go.dev/github.com/kberov/gledki#IfElse
[Unless]: https://pkg.go.dev/github.com/kberov/gledki#Unless
[Each]: https://pkg.go.dev/github.com/kberov/gledki#Each
[Deferred]: https://pkg.go.dev/github.com/kberov/gledki#Deferred
[SetDeep]: https://pkg.go.dev/github.com/kberov/gledki#SetDeep
[Gledki.Roots]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Roots
[Gledki.Tags]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Tags
[Gledki.IncludeLimit]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.IncludeLimit
[New]: https://pkg.go.dev/github.com/kberov/gledki#New
[github.com/kberov/gledki/stavki]: https://pkg.go.dev/github.com/kberov/gledki/stavki
[stavki.WriteValue]: https://pkg.go.dev/github.com/kberov/gledki/stavki#WriteValue
[io.Writer]: https://pkg.go.dev/io#Writer
[stavki.ToHTML]: https://pkg.go.dev/github.com/kberov/gledki/stavki#ToHTML
[examples of stavki]: https://pkg.go.dev/github.com/kberov/gledki/stavki#pkg-examples
[stavki.If]: https://pkg.go.dev/github.com/kberov/gledki/stavki#If
[stavki.IfElse]: https://pkg.go.dev/github.com/kberov/gledki/stavki#IfElse
[stavki.Unless]: https://pkg.go.dev/github.com/kberov/gledki/stavki#Unless
[stavki.Set]: https://pkg.go.dev/github.com/kberov/gledki/stavki#Set
[Gledki.Compile]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Compile
[CompiledSuffix]: https://pkg.go.dev/github.com/kberov/gledki#CompiledSuffix
[filepath.EvalSymlinks]: https://pkg.go.dev/path/filepath#EvalSymlinks
[Stash]: https://pkg.go.dev/github.com/kberov/gledki#Stash
[Unicode charts]: https://www.unicode.org/charts/
[Strings in Go]: https://go.dev/blog/strings
[Gledki.Ext]: https://pkg.go.dev/github.com/kberov/gledki#Gledki.Ext
[https://kro.run]: https://kro.run
[stavki.DeepLimit]: https://pkg.go.dev/github.com/kberov/gledki/stavki#DeepLimit
[StashFunc0]: https://pkg.go.dev/github.com/kberov/gledki#StashFunc0
[StashFunc1]: https://pkg.go.dev/github.com/kberov/gledki#StashFunc1
[StashFunc2]: https://pkg.go.dev/github.com/kberov/gledki#StashFunc2
[fasttemplate.TagFunc]: https://pkg.go.dev/github.com/valyala/fasttemplate#TagFunc

## Examples

### New

```go
tpls, err := gl.New(Roots, filesExt, tagsPair, false)
if err != nil {
	fmt.Print("Error:", err.Error())
	os.Exit(1)
}
fmt.Printf(`A gledki object properties:
	Stash: %#v
	Ext: %#v
	Tags: %#v
	IncludeLimit: %d (default)
	Logger: %T from "github.com/labstack/gommon/log"
`, tpls.Stash, tpls.Ext,
	tpls.Tags, tpls.IncludeLimit, tpls.Logger)
```

Output:

```text
A gledki object properties:
	Stash: map[string]interface {}{}
	Ext: ".htm"
	Tags: [2]string{"${", "}"}
	IncludeLimit: 4 (default)
	Logger: *log.Logger from "github.com/labstack/gommon/log"
```

### New (Err)

```go
// New may return various errors
if _, err := gl.New([]string{"/ala/bala"}, filesExt, tagsPair, false); err != nil {
	fmt.Println(err.Error())
}
```

Output:

```text
gledki root directory '/ala/bala': file does not exist
```

### Gledki.Execute (Simple)

```go
// Once on startup.
tpls, err := gl.New(Roots, filesExt, [2]string{"<%", "%>"}, false)
if err != nil {
	fmt.Print("Error:", err.Error())
	os.Exit(1)
}
tpls.Logger.SetLevel(log.DEBUG)
// …
// Later… many times and with various data (string, []byte, gledki.TagFunc)
tpls.Stash = map[string]any{"generator": "Гледки"}

// Somewhere else in your program…
tpls.MergeStash(gl.Stash{
	"title": "Hello",
	"body": gl.TagFunc(func(w io.Writer, _ string) (int, error) {

		// tmpls.Stash entries and even the entire Stash can be modified
		// from within tmpls.TagFunc
		tpls.Stash["generator"] = "Something"
		return w.Write([]byte("<p>Some complex calculations to construct the body.</p>"))
	}),
})

// Even later…
// See used templates in testdata/tpls.
tpls.Execute(os.Stdout, "simple")
```

Output:

```text
<!doctype html>
<html>
    <head>
        <meta charset="UTF-8">
        <meta name="generator" content="Гледки">
        <title>Hello</title>
    </head>
    <body>
        <header><h1>Hello</h1></header>
        <h1>Hello</h1>
        <section>
            <p>Some complex calculations to construct the body.</p>
            <p>Changed generator to "Something".</p>
        </section>
        <footer>Тази страница бе създадена с Something.</footer>
    </body>
</html>
```

### Gledki.Exec

```go
// Once on startup. One Gledki for the whole application.
tpls, err := gl.New(Roots, filesExt, [2]string{"<%", "%>"}, false)
if err != nil {
	fmt.Print("Error:", err.Error())
	os.Exit(1)
}

// Later… many times, for example in every HTTP request, each in its own
// goroutine and with its own stash (string, []byte, gledki.TagFunc).
stash := gl.Stash{"generator": "Гледки", "title": "Hello"}
stash["body"] = gl.TagFunc(func(w io.Writer, _ string) (int, error) {
	// Entries of the stash of this execution can be changed from within
	// a TagFunc.
	stash["generator"] = "Something"
	return w.Write([]byte("<p>Some complex calculations to construct the body.</p>"))
})

// See used templates in testdata/tpls.
_, _ = tpls.Exec(os.Stdout, "simple", stash)
```

Output:

```text
<!doctype html>
<html>
    <head>
        <meta charset="UTF-8">
        <meta name="generator" content="Гледки">
        <title>Hello</title>
    </head>
    <body>
        <header><h1>Hello</h1></header>
        <h1>Hello</h1>
        <section>
            <p>Some complex calculations to construct the body.</p>
            <p>Changed generator to "Something".</p>
        </section>
        <footer>Тази страница бе създадена с Something.</footer>
    </body>
</html>
```

### If

```go
tpls := newExamples()
// examples/if.htm:
// <p>${If(signedIn, `Welcome back!`)}</p>
for _, signedIn := range []bool{true, false} {
	_, _ = tpls.Exec(os.Stdout, "examples/if", gl.Stash{"signedIn": signedIn})
	fmt.Println()
}
```

Output:

```text
<p>Welcome back!</p>
<p></p>
```

### IfElse

```go
tpls := newExamples()
// examples/ifelse.htm:
// <img src="${IfElse(signedIn, `/img/user.svg`, `/img/users-plus.svg`)}">
for _, signedIn := range []bool{true, false} {
	_, _ = tpls.Exec(os.Stdout, "examples/ifelse", gl.Stash{"signedIn": signedIn})
	fmt.Println()
}
```

Output:

```text
<img src="/img/user.svg">
<img src="/img/users-plus.svg">
```

### Unless

```go
tpls := newExamples()
// examples/unless.htm:
// <p>${Unless(signedIn, `Please sign in.`)}</p>
for _, signedIn := range []bool{true, false} {
	_, _ = tpls.Exec(os.Stdout, "examples/unless", gl.Stash{"signedIn": signedIn})
	fmt.Println()
}
```

Output:

```text
<p></p>
<p>Please sign in.</p>
```

### Package (Exec)

Exec executes another template file with the same stash. Nested in If, it
runs only when the condition is true.

```go
tpls := newExamples()
// examples/exec.htm:
// <main>${If(showForm, Exec(`examples/form`))}</main>
// examples/form.htm:
// <form><h2>${title}</h2></form>
for _, showForm := range []bool{true, false} {
	_, _ = tpls.Exec(os.Stdout, "examples/exec", gl.Stash{"showForm": showForm, "title": "New book"})
	fmt.Println()
}
```

Output:

```text
<main><form><h2>New book</h2></form></main>
<main></main>
```

### Package (Set)

Set writes a value in the stash and writes nothing. The tags after it and
the templates executed with Exec after it see the value.

```go
tpls := newExamples()
// examples/set.htm:
// ${Set(`title`, `Books`)}${Exec(`examples/head`)}<h1>${title}</h1>
// examples/head.htm:
// <title>${title}</title>
_, _ = tpls.Exec(os.Stdout, "examples/set", gl.Stash{})
```

Output:

```text
<title>Books</title><h1>Books</h1>
```

### Package (Literals)

A number, true, false and nil can be arguments, and mean the same as in Go.
Numbers are also written, here count from the stash and 10 from the
template.

```go
tpls := newExamples()
// examples/literals.htm:
// ${Set(`showCount`, true)}<p>${If(showCount, count)} of ${IfElse(full, 10, 5)}</p>
_, _ = tpls.Exec(os.Stdout, "examples/literals", gl.Stash{"count": 3, "full": true})
```

Output:

```text
<p>3 of 10</p>
```

### Package (Fields)

With dot notation a tag writes a field of a struct in the stash, and a call
takes it as an argument.

```go
tpls := newExamples()
// examples/fields.htm:
// <b>${user.FirstName}</b>${If(user.Enabled, ` ✓`)}
_, _ = tpls.Exec(os.Stdout, "examples/fields", gl.Stash{
	"user": &exampleUser{FirstName: "Ana", Enabled: true}})
```

Output:

```text
<b>Ana</b> ✓
```

### Package (Condition)

IsAdmin is registered in init() of this file. The function, which returns
a bool, is the condition, so the logic stays in Go:

	gl.Func("IsAdmin", gl.StashFunc0(isAdmin))

```go
tpls := newExamples()
// examples/condition.htm:
// ${If(IsAdmin(), `<a href="/admin">Admin</a>`)}
_, _ = tpls.Exec(os.Stdout, "examples/condition", gl.Stash{"admin": true})
```

Output:

```text
<a href="/admin">Admin</a>
```

### Func

Selected is registered in init() of this file:

	func init() {
		gl.Func("Selected", gl.StashFunc2(selected))
	}

```go
tpls := newExamples()
// examples/func.htm:
// <select name="currency">
//     <option ${Selected(`currency`, `BGN`)}>BGN</option>
//     <option ${Selected(`currency`, `EUR`)}>EUR</option>
// </select>
_, _ = tpls.Exec(os.Stdout, "examples/func", gl.Stash{"currency": "EUR"})
```

Output:

```text
<select name="currency">
    <option >BGN</option>
    <option selected>EUR</option>
</select>
```

### SetDeep

SetDeep lets a template write data, which the program has not seen before:
here the settings of an application, parsed from JSON, become a manifest in
the spirit of Kubernetes. The idea comes from kro (https://kro.run), whose
resources are written with ${schema.spec.namePrefix}. The template takes
only what it needs: a name with a prefix, a number of a list, a condition
and the list of containers, which Each goes through.

```go
var data map[string]any
err := json.Unmarshal([]byte(`{"spec": {
		"namePrefix": "shop",
		"replicas": 3,
		"tls": true,
		"ports": [443, 80],
		"containers": [
			{"name": "web", "image": "nginx:1.27"},
			{"name": "cache", "image": "redis:7"}]}}`), &data)
if err != nil {
	log.Fatal(err)
}
stash := gl.Stash{}
gl.SetDeep(stash, "app", data)
// examples/manifest.htm:
// name: ${app.spec.namePrefix}-web
// replicas: ${app.spec.replicas}
// port: ${app.spec.ports.0}
// ${If(app.spec.tls, `tls: on`)}
// containers:${Each(app.spec.containers, Exec(`examples/container`))}
// examples/container.htm (it starts with a new line):
//
//   - name: ${name}
//     image: ${image}
_, _ = newExamples().Exec(os.Stdout, "examples/manifest", stash)
```

Output:

```text
name: shop-web
replicas: 3
port: 443
tls: on
containers:
  - name: web
    image: nginx:1.27
  - name: cache
    image: redis:7
```

### SetDeep (Site)

The settings of a site, kept in a JSON file, write its page: the title, the
name of the author and the menu. A new item of the menu needs no change in
Go.

```go
var site map[string]any
err := json.Unmarshal([]byte(`{
		"title": "Notes on Go",
		"author": {"name": "Ana"},
		"menu": [
			{"label": "Home", "href": "/"},
			{"label": "Archive", "href": "/archive"}]}`), &site)
if err != nil {
	log.Fatal(err)
}
stash := gl.Stash{}
gl.SetDeep(stash, "site", site)
// examples/site.htm:
// <h1>${site.title}</h1>
// <p>by ${site.author.name}</p>
// <nav>${Each(site.menu, Exec(`examples/menu_item`))}</nav>
// examples/menu_item.htm:
// <a href="${href}">${label}</a>
_, _ = newExamples().Exec(os.Stdout, "examples/site", stash)
```

Output:

```text
<h1>Notes on Go</h1>
<p>by Ana</p>
<nav><a href="/">Home</a><a href="/archive">Archive</a></nav>
```

### SetDeep (Method)

A template does not call methods, but a tree made in Go can hold a method
as a TagFunc. It runs only when the template reaches ${user.badge}, so the
logic stays in Go and the template only says where its output goes.

```go
u := &deepUser{Name: "Ana", Admin: true}
stash := gl.Stash{}
gl.SetDeep(stash, "user", map[string]any{
	"name":  u.Name,
	"badge": gl.TagFunc(u.WriteBadge),
})
// examples/badge.htm:
// <p>${user.name} ${user.badge}</p>
_, _ = newExamples().Exec(os.Stdout, "examples/badge", stash)
```

Output:

```text
<p>Ana <b>admin</b></p>
```

### Deferred

A function of the user with a Deferred parameter gets the call not yet run
and runs it as many times as it wants. A call kept with Set is a call too.
Times is registered in init() of this file:

	gl.Func("Times", gl.StashFunc2(times))

```go
tpls := newExamples()
// examples/deferred.htm:
// <ul>${Times(2, Exec(`examples/each_row`))}</ul>
// ${Set(`row`, Exec(`examples/each_row`))}<ul>${Times(1, row)}</ul>
// examples/each_row.htm:
// <li>${title}: ${name}</li>
_, _ = tpls.Exec(os.Stdout, "examples/deferred", gl.Stash{"title": "Books", "name": "Go"})
```

Output:

```text
<ul><li>Books: Go</li><li>Books: Go</li></ul>
<ul><li>Books: Go</li></ul>
```

### Each

Each writes the row for every item. The row sees the keys of the page, and a
key of the item shadows the key of the page with the same name: the second
book has its own title.

```go
tpls := newExamples()
// examples/each.htm:
// <h2>${title}</h2><ul>${Each(books, Exec(`examples/each_row`))}</ul>
// examples/each_row.htm:
// <li>${title}: ${name}</li>
_, _ = tpls.Exec(os.Stdout, "examples/each", gl.Stash{"title": "Books",
	"books": []gl.Stash{{"name": "Go"}, {"name": "Perl", "title": "Camel"}}})
```

Output:

```text
<h2>Books</h2><ul><li>Books: Go</li><li>Camel: Perl</li></ul>
```

### Each (Go)

In Go, Each gets a Deferred, here one that executes the template of a row,
and returns a TagFunc, which is put in the stash.

```go
tpls := newExamples()
stash := gl.Stash{"title": "Books", "books": []gl.Stash{{"name": "Go"}, {"name": "Perl", "title": "Camel"}}}
row := gl.Deferred(func(w io.Writer, _ string) (int, error) {
	n, err := tpls.Exec(w, "examples/each_row", stash)
	return int(n), err
})
stash["list"] = gl.Each(stash, stash["books"].([]gl.Stash), row)
// examples/each_go.htm:
// <ul>${list}</ul>
_, _ = tpls.Exec(os.Stdout, "examples/each_go", stash)
```

Output:

```text
<ul><li>Books: Go</li><li>Camel: Perl</li></ul>
```

### Each (ForEachItem)

A function of the user chooses and prepares the items in Go and passes them
to Each with the Deferred it got. ForEachItem is registered in init() of
this file:

	gl.Func("ForEachItem", gl.StashFunc2(forEachItem))

```go
tpls := newExamples()
// examples/foreach.htm:
// <ol>${ForEachItem(books, Exec(`examples/foreach_row`))}</ol>
// examples/foreach_row.htm:
// <li>${row_number}. ${name}</li>
_, _ = tpls.Exec(os.Stdout, "examples/foreach", gl.Stash{
	"books": []gl.Stash{{"name": "Go"}, {"name": "Perl", "hidden": true}, {"name": "C"}}})
```

Output:

```text
<ol><li>1. Go</li><li>2. C</li></ol>
```

### New (ManySites)

One program serves many sites. Every site has its own theme with only the
templates it changes; the rest are taken from the common root.

```go
package gledki_test

import (
	"fmt"
	"os"
	"sync"

	"github.com/kberov/gledki"
)

// site returns a function, which makes the Gledki of a site with these roots,
// when it is called for the first time, and returns the same one after that.
// It can be called by many goroutines at the same time. So a program, run as
// CGI, makes only the Gledki of the requested site.
func site(roots ...string) func() (*gledki.Gledki, error) {
	return sync.OnceValues(func() (*gledki.Gledki, error) {
		return gledki.New(roots, ".htm", [2]string{"${", "}"}, false)
	})
}

// One program serves many sites. Every site has its own theme with only the
// templates it changes; the rest are taken from the common root.
func ExampleNew_manySites() {
	const dir = "testdata/tpls/examples/sites/"
	// The map is only read after this, so it needs no lock.
	sites := map[string]func() (*gledki.Gledki, error){
		"слово.бг":    site(dir+"winter", dir+"common"),
		"example.com": site(dir+"summer", dir+"common"),
	}
	for _, domain := range []string{"слово.бг", "example.com"} {
		site, ok := sites[domain]
		if !ok {
			fmt.Printf("unknown domain %q\n", domain)
			continue
		}
		g, err := site()
		if err != nil {
			fmt.Println(err)
			continue
		}
		if _, err = g.Exec(os.Stdout, "page", gledki.Stash{"domain": domain}); err != nil {
			fmt.Println(err)
		}
		fmt.Println()
	}
}
```

Output:

```text
<h1>слово.бг</h1>
the winter menu
<h1>example.com</h1>
the common menu
```

### Package (TagFuncs)

TagFuncs made in Go: the program decides everything and puts the results in
the stash, and the template has only tags, no calls. If, IfElse and Unless
choose when they are called in Go and return a TagFunc that writes the
chosen value. partial is a function of higher order, made by the program
(a stavka): it returns a TagFunc that executes a template file when its
tag is written. Its TagFunc is chosen by If, so the file examples/form is
executed only when showForm is true.

```go
tpls := newExamples()
partial := func(path string, stash gl.Stash) gl.TagFunc {
	return func(w io.Writer, _ string) (int, error) {
		n, err := tpls.Exec(w, path, stash)
		return int(n), err
	}
}
// examples/tagfuncs.htm:
// <header><img src="${avatar}"> ${welcome}${signIn}</header><main>${form}</main>
// examples/form.htm:
// <form><h2>${title}</h2></form>
for _, signedIn := range []bool{true, false} {
	showForm := signedIn
	stash := gl.Stash{"title": "New book"}
	stash["avatar"] = gl.IfElse(signedIn, "/img/user.svg", "/img/users-plus.svg")
	stash["welcome"] = gl.If(signedIn, "Welcome back!")
	stash["signIn"] = gl.Unless(signedIn, `<a href="/signin">Sign in</a>`)
	stash["form"] = gl.If(showForm, partial("examples/form", stash))
	_, _ = tpls.Exec(os.Stdout, "examples/tagfuncs", stash)
	fmt.Println()
}
```

Output:

```text
<header><img src="/img/user.svg"> Welcome back!</header><main><form><h2>New book</h2></form></main>
<header><img src="/img/users-plus.svg"> <a href="/signin">Sign in</a></header><main></main>
```

### Set (TagFunc)

In Go Set writes the value at once, as stash["title"] = "Books" does. The
TagFunc that it returns writes nothing, so it can stay under a tag in the
template.

```go
tpls := newExamples()
// examples/tagfuncs_set.htm:
// ${setTitle}<h1>${title}</h1>
stash := gl.Stash{}
stash["setTitle"] = gl.Set(stash, "title", "Books")
_, _ = tpls.Exec(os.Stdout, "examples/tagfuncs_set", stash)
```

Output:

```text
<h1>Books</h1>
```
