/*
Package gledki assembles text from template files and Go functions, using a
subset of Go syntax. It evolved from a preprocessor for [fasttemplate] and is
still evolving.

# Synopsis

Simple usage in the style of fasttemplate:

	// Once on startup. One Gledki for the whole application.
	tpls, err := gl.New(Roots, filesExt, [2]string{"<%", "%>"}, false)

	if err != nil {
		fmt.Print("Error:", err.Error())
		os.Exit(1)
	}

	// Later… many times, for example in every HTTP request, each in its own
	// goroutine and with its own stash.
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
function, which some middleware calls for all HTTP handlers:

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

# Features

  - Speed. Gledki has the syntax of fasttemplate and compiles the templates
    with it, but executes them through its own steps, cut once with code from
    fasttemplate, and is even faster than it. It is ten to nineteen times
    faster than [text/template] with values and TagFuncs, and two to eight
    times faster with numbers, fields, conditions and calls. See
    BenchmarkCompare in gledki_compare_test.go and the section Speed in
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
    usual calls. Anything rarer, for example "\x7d" or 0xff, is read by
    [go/parser.ParseExpr]. Compiled templates are kept in memory and
    their compiled text in compiled files on disk. Set [CacheTemplates] to
    false during development to detect changes in templates without restart.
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
  - Several root folders, walked in their order (see [New]), for themes
    and multi-domain sites. Nothing outside them is read or written (see
    Roots).
  - Delimiters of your choice (see [New]).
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

# Two ways of use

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
and If, IfElse and Unless make a new TagFunc for a non-empty string, a []byte
or a number each time they are called. See the example TagFuncs.

Calls in the templates. The template calls the builtins and the functions of
the user (see Calls and Functions of the user). The logic is still in Go, but
the template chooses what to call and when. This is more convenient, and still
two to five times faster than [text/template].

Both ways can be used in one template. A stash key, equal to the content of a
tag, wins over a call (see Calls). For the difference between the Go function
If and the builtin If in a template see How a call runs.

# Terms

Basic:

  - Delimiters - the starting and the ending sequence of characters that
    separate the tags from the text for output. They can be any combination of
    characters that are rarely used in the text of the template. They are
    passed to [New]; the examples in this documentation use `${` and `}`.
  - Tag or placeholder - everything between the delimiters. Note that
    the tag is everything, including spaces. For `${ a tag }` the tag is
    `" a tag "`. During preprocessing Gledki removes the leading and
    trailing spaces, so `" a tag "` becomes `"a tag"`. This means that you
    can safely write `${ a key }` and know that only "a key" will be looked
    for in the stash.
  - Stash - a map[string]any. It is used to assign any type of data to a
    key, so that the tags that match the keys are replaced with their
    values.

The documentation uses these words for the different notions of a template:

  - template file: a file on disk under one of the roots, given to [New], for
    example `tpls/myhandler/view.htm`. The methods, `include`, `wrapper` and
    the builtin Exec take its `path` in the root, usually without the
    extension: `myhandler/view`. The first file, found in the roots, is used
    (see Roots).
  - template text: the content of a template file.
  - compiled text: the template text with the directives `wrapper` and
    `include` replaced by the texts of their files, and without comments. Only
    the placeholders are left in it. [Gledki.Compile] returns it.
  - compiled file: the file with the compiled text, for example `view.htmc`
    (see [CompiledSuffix]). It is in the first of the roots, in the
    same folder as the template file in its own root. It is made again, when
    one of the template files it was made from is changed, so it never has to
    be deleted.
  - parsed template: the compiled text, cut once into pieces of text and tags,
    so that executing it only writes the output.
  - compiled template: the compiled text and its parsed template, kept in
    memory.

# Roots

Template files and compiled files are read and written only inside the roots,
given to [New]. A path, which goes out of them, is an error, which names the
path: `../`, which climbs above the root; a symbolic link, which points out of
its root or which is an absolute path (even when it points inside). For
`include` and `wrapper` the error names also the template file and the line.

`../` never leaves the root, in which the file is looked for: `partials/../menu`
is allowed, because it stays in the root, but `../common/menu` is an error. To
use a template of another root, write its name without `../`, because every
name is looked for in all the roots in their order.

A file, which is missing in a root, is looked for in the next root. A path,
which goes out, is an error at once: going on quietly would take a template
with the same name from another root and would hide the mistake. So is every
other error: a folder, which cannot be read, or a part of the path, which is a
file and not a folder.

A root can be an absolute or a relative path, but a template is always given by
its path in a root, also in `include`, `wrapper` and Exec:

	tpls.Exec(w, "partials/form", stash)     // partials/form.htm in the first root, which has it
	tpls.Exec(w, "partials/form.htm", stash) // the same

	${include partials/field} in partials/form.htm, and not ${include field}

An absolute path of a template is an error, also when it is inside a root. So
is `/partials/form`: the slash at the start does not mean the root.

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
The roots cannot be changed after New.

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

# Calls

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
template only calls. The tag content is parsed as a Go expression once, when
the template is compiled; a wrong call of a builtin is a compile error
with the template file and the line, and a call of an unknown function stays a
placeholder and is logged as a warning. When the template is executed, the
stash wins: if it has a key equal to the tag content, its value is written to
the output, and no call is invoked.

Only [Gledki.Exec] (and [Gledki.Execute]) run calls. An end delimiter inside a
literal (`${IfElse(a, "}", "x")}`) ends the tag, so such a call is a compile
error. To write a delimiter, use an escape sequence in a double-quoted string:
"\x7d" is "}" (U+007D RIGHT CURLY BRACKET), so `${ If(true, "\x7d") }` writes
"}", and "\x24\x7b" is "${". In a string in backticks there are no escapes. See
[Unicode charts] and [Strings in Go]. Nested Exec calls are limited by
[Gledki.IncludeLimit]; a [TagFunc] in the stash that calls [Gledki.Exec] itself
starts the count again.

# Values

A value is written, when it is a string, a []byte, an integer (int, int8 to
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

# Dot notation

When a struct or a pointer to a struct is in the stash, a tag can write its
fields, and a call can take them as arguments:

	type User struct {
		FirstName     string
		Enabled       bool
		LoginPassword string
	}

	stash := gledki.Stash{"user": &User{FirstName: "Ana", Enabled: true}}

Then <b>${user.FirstName}</b> writes <b>Ana</b>, and
${If(user.Enabled, user.FirstName)} writes Ana.

A dotted name is a name, a dot and a name: a stash key and a field. It is read
as a Go expression, so the names are Go identifiers (потребител.Име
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
the extension, given to [New], for example ".X.htm".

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
Values). So a bool, a type of the current program and a pointer (*string)
panic, and a `nil` interface writes nothing. A [TagFunc] is called with the
whole name (user.Body) as its tag. A `nil` TagFunc panics, also when it is a
field that the program has not set.

As an argument a field keeps its own type and value, and nothing is converted.
Its type is checked when the call runs, as for a value from the stash: a bool
can be a condition, and a field of `type Code string` fits a parameter of type
Code. For a field of an interface type the argument is the value in it. A
TagFunc is called with the whole name as its tag here too. A function can also
take the whole struct: for ${Badge(user)} its parameter is a *User, when the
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
[CacheTemplates] is false. A field of type string or []byte is written to the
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

# Deep data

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

The idea comes from kro (https://kro.run), whose resources are written with
${schema.spec.namePrefix}; see the example SetDeep. SetDeep walks down through
map[string]any (like Stash) and map[any]any with string keys (as
gopkg.in/yaml.v2 makes it), and through []any:

  - every map gets its key too, so a whole part can be passed to a function:
    ${Bucket(app.spec.input)};
  - every item of a list gets a key with its number: "app.spec.ports.0";
  - a list, whose items are all maps, becomes a []Stash of flattened items,
    ready for Each; any other list stays as it is, for a function, which takes
    the whole list; an empty list stays a []any too, and Each, as any []Stash
    parameter, takes it as no items, so the same template works with and
    without items; a null instead of a list is a nil leaf, and Each panics
    with it as with a missing key (encoding/json writes a nil slice of Go as
    null): put an empty []any under its key in Go;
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
(stash["user.fullName"] = u.FullName()), register a function, which calls the
method (see Functions of the user), or put the method itself in the tree as a
TagFunc, when it has its signature: it runs only when the template reaches the
tag (see the example SetDeep (Method)):

	gledki.SetDeep(stash, "user", map[string]any{
		"name":  u.Name,
		"badge": gledki.TagFunc(u.WriteBadge),
	})

# Literals

The literals `true`, `false` and `nil` mean the same as in Go, so when used as
arguments, they are never stash keys. (Note: A tag that is only a name, such
as ${true}, is not a call, so it is still a key.) Numbers are written as in Go
too: 10, 1_000, 0xff, 2.5, 1e3. An integer with an extra 0 in front is octal:
010 is 8, and 08 is a compile error. For the text 010 write the string `010`.

A literal gets the type of its parameter once, when the template is compiled,
by the rules of Go for constants without a type. For a function of the user
with an int64 parameter 3 is an int64, with a float64 parameter it is a
float64; with a parameter of type any it is an int (and 3.0 is a float64).
Named types work too: `GB` fits a parameter of `type Code string`. A literal
that does not fit is a compile error with the template file and the line,
for example 3.5 for an int, 300 for a uint8, a string for a bool or a []byte,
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

# How a call runs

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

# Functions of the user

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
of the package: ${shop_Price(item)}. A dot cannot be in the name, because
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

# Missing features from text/template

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

[Unicode charts]: https://www.unicode.org/charts/
[Strings in Go]: https://go.dev/blog/strings
[examples of stavki]: https://pkg.go.dev/github.com/kberov/gledki/stavki#pkg-examples
*/
package gledki

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kberov/gledki/stavki"
	"github.com/labstack/gommon/log"
)

/*
TagFunc is an alias for [stavki.TagFunc]. It is a value in the stash, which
writes itself when the template is executed. [Gledki.Exec] passes it the name
of the tag in the argument `tag`. The parts of
[github.com/kberov/gledki/stavki] (HTML tags, [stavki.If] and the others) are
TagFuncs, so they can be put in the stash as they are.

TagFunc must be safe to call from concurrently running goroutines.

TagFunc must write contents to w and return the number of bytes written.

Up to and including v0.7.16 TagFunc was [fasttemplate.TagFunc]; now it is
not. What follows from this:
  - A fasttemplate.TagFunc in the stash panics in Exec, as a value of an
    unknown type. Convert it: stavki.TagFunc(f).
  - fasttemplate.Execute with a stash, which has a TagFunc (also one returned
    by [If] and the others), does not recognize it and panics. Execute such a
    stash with fasttemplate.ExecuteFunc and write each value with
    [stavki.WriteValue].
  - The error messages say stavki.TagFunc instead of fasttemplate.TagFunc.
*/
type TagFunc = stavki.TagFunc

// loadedFile is a template file, as it was read from disk: its text and its
// [fs.FileInfo], taken from the same opened file before reading it. They are
// kept together, because the header of a compiled file must have the time and
// the size of the text in it (see [sourceFile]). With the time of the file now
// and an older text from memory the compiled file would never be made again.
type loadedFile struct {
	text string
	info fs.FileInfo
}

// filesMap keeps the read files by their full path (full path =>
// [loadedFile]). One [Gledki] instance is often used by many goroutines at the same
// time (for example one per HTTP request), and the first requests may load or
// compile the same template at the same moment. A plain map would be changed
// and read by them at the same time (a data race). So filesMap keeps the
// entries in a [sync.Map], which is safe for this. Every entry is written once
// and then only read – the case for which sync.Map is made. The zero value is
// ready for use. Do not copy a filesMap after first use.
type filesMap struct {
	m sync.Map
}

// load returns the file stored for `path` and true, or an empty loadedFile and
// false if nothing is stored for it.
func (f *filesMap) load(path string) (loadedFile, bool) {
	file, ok := f.m.Load(path)
	if !ok {
		return loadedFile{}, false
	}
	return file.(loadedFile), true
}

// store keeps `file` as the file for `path`.
func (f *filesMap) store(path string, file loadedFile) {
	f.m.Store(path, file)
}

// Stash is an alias for `map[string]any` for replacement into templates. Its
// values can be of any type, but only these can be written:
//   - []byte - the fastest value type;
//   - string - convenient value type;
//   - TagFunc - flexible value type;
//   - an integer or a float (see Values in the package documentation).
type Stash = map[string]any

// Gledki manages files and data for fasttemplate.
type Gledki struct {
	// A map for replacement into templates by [Gledki.Execute].
	//
	// Deprecated: The Stash is shared by all goroutines, which use this
	// Gledki, so it cannot be used by many of them at the same time. Pass a
	// Stash to [Gledki.Exec] instead. Removed in v0.8.0.
	Stash Stash
	// full path => the read file
	files filesMap
	// compiled and parsed templates
	compiled compiledMap
	// byName are the compiled templates by the name given to Exec
	byName namedCache
	// File extension of the templates, for example: ".htm".
	ext string
	// roots are the root folders, given to [New], opened by it and never
	// changed, so many goroutines read them without a lock. The path of a root
	// is its Name. They are walked in their order to find a template file; see
	// Roots in the package documentation.
	//
	// Why an os.Root: it opens a file only inside its folder. It follows a
	// symbolic link step by step and refuses one, which goes out, which no
	// check of the path alone can see. The garbage collector closes the roots
	// together with their Gledki.
	roots []*os.Root
	// The pair of delimiters, for example "${" and "}".
	tags [2]string
	// How deeply files can be wrapped and included into each other. The main
	// template file is at depth 0; every `include` and every `wrapper` puts
	// the file it names one level deeper. Default: 4 (one wrapper and three
	// levels of inclusions in it). It also limits how deeply the builtin Exec
	// can be called from templates, executed by other Exec calls (see Calls in
	// the package documentation). It does not limit [SetDeep]: see
	// [stavki.DeepLimit].
	IncludeLimit int
	// Any logger defining Debug, Error, Info, Warn... See [Logger].
	Logger Logger
	// fullPaths remembers, for each template path passed to findFile, the
	// full path of the file which findFile found on disk. The next time the
	// same template is needed, its full path is taken from here, without
	// checking the disk again. A [sync.Map] is used, because one Gledki
	// instance is often used by many goroutines at the same time (for example
	// one per HTTP request), and because every entry is written once and then
	// only read – the case for which sync.Map is made.
	fullPaths sync.Map
}

const defaultLogHeader = `${prefix}:${level}:${short_file}:${line}`

// CompiledSuffix is appended to the extension of compiled templates.
var CompiledSuffix = "c"

var spf = fmt.Sprintf

// CacheTemplates can be set to false to disable caching during development, so
// that every change in a template file is seen without restarting the
// application. Then [Gledki.Compile] compiles the template file every time: it
// does not take the compiled template from memory or the compiled text from
// the compiled file (see [CompiledSuffix]) and does not store them there;
// [Gledki.LoadFile] reads the template file every time; and the full paths of the template files are not
// remembered. Set it once, before the first template is compiled, and do not
// change it while templates are compiled in other goroutines.
var CacheTemplates = true

/*
New instantiates a new [Gledki] struct and returns a reference to it. Prepares
[Stash] and loads all template files from disk under the given `roots` if
`loadFiles` is true. Otherwise postpones the loading of the needed file until
[Gledki.Compile] is invoked automatically in [Gledki.Execute].

  - roots are the folders with the template files, for example
    []string{"root/sites/example.com", "root/common"}. A template is looked
    for in them in this order, and the first found file is used. A relative
    root is looked for in the working folder and then in the folders above it.
  - ext is the extension of the template files, for example ".htm".
  - tags are the two delimiters, for example [2]string{"${", "}"}.

They cannot be changed after New.

New opens each root folder and returns an error, if one is missing or cannot
be opened. When `loadFiles` is true, a template file, which is a symbolic link
out of its root, is an error too (see Roots in the package documentation).
*/
func New(roots []string, ext string, tags [2]string, loadFiles bool) (*Gledki, error) {
	t := &Gledki{
		Stash:        make(Stash, 15),
		ext:          ext,
		tags:         tags,
		IncludeLimit: 4,
		Logger:       log.New("gledki"),
	}
	if err := t.findRoots(roots); err != nil {
		return nil, err
	}
	t.Logger.SetOutput(os.Stderr)
	t.Logger.SetLevel(log.WARN)
	t.Logger.SetHeader(defaultLogHeader)
	if loadFiles {
		if err := t.loadFiles(); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// Must is a convenient wrapper for [New], which returns only &Gledki or panics
// in case of any error.
func Must(roots []string, ext string, tags [2]string, loadFiles bool) *Gledki {
	gl, err := New(roots, ext, tags, loadFiles)
	if err != nil {
		panic(err.Error())
	}
	return gl
}

/*
Compile makes the compiled text of the template file `path` and returns it
or an error (see Terms in the package documentation). `path` is the path of
the file in a root, as in [Gledki.Exec]. The compiled text can
be executed with [Gledki.Exec]. This means:
  - The template text is read from the template file using [Gledki.LoadFile].
  - If the template text contains `${wrapper some/file}`, the template text of
    the wrapper file is wrapped around it: the template text is put in place of
    `${content}` in the wrapper file. A `${content}` in a file included into
    the wrapper file stays a placeholder for a value in the [Stash]. Only the
    first `wrapper` directive in a template file is used; every other `wrapper`
    directive in the same file is removed like a comment, its file is not read,
    and a warning with the template file and the line is logged. A wrapper file
    can have its own wrapper.
  - If the template text contains any `${include some/file}`, the template
    texts of these files are read, wrapped (if there is a wrapper directive
    in them) and included at these places without replacing any
    placeholders. The inclusion is done recursively. See
    [Gledki.IncludeLimit]. The result is the compiled text.
  - A wrapper or included file, which cannot be read (for example
    `${include no/such/file}`), is an error, which names the template file
    and the line of the directive. A template text with a NUL byte is an
    error too.
  - Every call of a builtin (see Calls in the package documentation) is
    checked: a wrong call is an error with the template file and the line; a
    call of an unknown function stays a placeholder and is logged as a
    warning, like a start delimiter without an end delimiter.
  - The compiled text is parsed into a parsed template (its steps): every
    placeholder is found once, so that executing it later only writes the
    output.
  - Every template text (of the template file, of its wrapper and of the
    included files) is checked for a start delimiter without an end delimiter,
    also one followed by another start delimiter before the next end delimiter.
    The first one is logged as a warning with the template file and the line,
    and [Gledki.MustCompile] panics with it. As in v0.7.8 it is not an error:
    the compiled text from such a start delimiter on is written as it is.
  - If [CacheTemplates] is true, the compiled template (the compiled text and
    its parsed template) is kept in memory, in a private map attached to *Gledki
    (the current instance), for subsequent use during the same run of the
    application. The compiled text is also written to the compiled file (in the
    first root, with [CompiledSuffix] attached to the extension of the template
    file), after a header with the template files it was made from. Compile
    returns the compiled text without the header, after the compiled file is
    written. If the compiled file cannot be written, a warning is logged and the
    compiled template is used: the next run of the application only compiles it
    again.
  - If CacheTemplates is true, the next call (in the same run, from memory)
    or the next run of the application (from the compiled file) simply takes
    the compiled template. All the steps above are skipped, except that the
    compiled text from a compiled file is parsed once. A compiled file, one
    of whose template files is different now, or whose compiled text cannot
    be parsed, is not used: the compiled text is made
    again from the template files (so that the template file with the start
    tag without an end tag is reported) and the compiled file is overwritten.
    Then the compiled template is kept in memory, so the compiled file is not
    read again in the same run.
  - If CacheTemplates is false (during development), nothing is kept or
    taken: every call makes the compiled text again from the template files
    and parses it, so every change in them is seen at once.

Panics in case the *Gledki.IncludeLimit is reached, also by a cycle of
wrappers or inclusions. If you have deeply nested wrapped or included files
you may need to set a bigger integer. This method is suitable
for use in a ft.TagFunc to prepare parts of the output to be replaced in the
main template.
*/
func (t *Gledki) Compile(path string) (string, error) {
	compiledT, err := t.compile(path)
	if err != nil {
		return "", err
	}
	return compiledT.text, nil
}

/*
MustCompile does the same as [Gledki.Compile], but panics in case of any
error: a template file, which cannot be read, or a start delimiter without an
end delimiter in one of the template texts. The panic message names the
template file and the line of the start delimiter. Use it during development (with
[CacheTemplates] false, so that every template file is checked) or at the
start of the application to see at once that a template is broken.
*/
func (t *Gledki) MustCompile(path string) string {
	compiledT, err := t.compile(path)
	if err == nil {
		err = compiledT.tagErr
	}
	if err != nil {
		t.Logger.Panic(err)
	}
	return compiledT.text
}

// compile does the work of [Gledki.Compile] and returns the compiled template
// (the compiled text and its parsed template) of the template file `path`.
// [Gledki.Compile] returns only the compiled text; [Gledki.Execute] executes
// the parsed template.
//
// The first thing it does is to look for the template by the name `path`,
// which the program gives (see [namedCache]): when it was compiled before, it
// is returned, and nothing else is done. builtinsRead is already set then.
// Everything else is in [Gledki.compileFile], so that this function, which
// runs in every execution, stays small: its place on the stack is made each
// time, also when the template is in memory.
func (t *Gledki) compile(path string) (*compiledTemplate, error) {
	if CacheTemplates {
		if compiledT, ok := t.byName.load(path); ok {
			return compiledT, nil
		}
	}
	return t.compileFile(path)
}

// compileFile does the work of [Gledki.compile] for a template, which is not
// found by its name in memory: it takes it from the compiled file or compiles
// it from the template files.
func (t *Gledki) compileFile(path string) (compiledT *compiledTemplate, err error) {
	if !builtinsRead.Load() {
		builtinsRead.Store(true)
	}
	name := path
	var info fs.FileInfo
	if path, info, err = t.findInfo(path); err != nil {
		return nil, err
	}
	if CacheTemplates {
		if compiledT, err = t.loadCompiled(path, info); err == nil {
			t.byName.store(name, compiledT)
			return compiledT, nil
		}
	}
	// t.Logger.Debugf("compile('%s')", path)

	file, err := t.loadFound(path)
	if err != nil {
		return nil, err
	}
	r, compiled, err := t.compiledFile(path)
	if err != nil {
		return nil, err
	}
	tCheck := &tagCheck{}
	sources := &sourceList{dir: filepath.Dir(filepath.Join(r.Name(), compiled))}
	sources.add(name, path, file.info)
	text, err := t.preprocess(path, file.text, 0, tCheck, sources)
	if err != nil {
		return nil, err
	}
	compiledT = t.parse(text)
	compiledT.tagErr = tCheck.err
	if compiledT.unclosed && compiledT.tagErr == nil {
		compiledT.tagErr = fmt.Errorf(
			"template file %s: start delimiter %q without end delimiter", path, t.tags[0])
	}
	if compiledT.tagErr != nil {
		t.Logger.Warn(compiledT.tagErr)
	}
	if CacheTemplates {
		t.compiled.store(path, compiledT)
		if err := t.storeCompiled(path, text, sources.list); err != nil {
			// The page is still shown: a compiled file, which cannot be
			// written, only makes the next process compile it again.
			t.Logger.Warnf("compiled file %s: %v", filepath.Join(r.Name(), compiled), err)
		}
		t.byName.store(name, compiledT)
	}
	return compiledT, nil
}

// loadCompiled returns the compiled template of the template file `fullPath`
// with a nil error. It takes it from memory, if it is there. Otherwise it
// reads the compiled file (see [Gledki.compiledFile]), checks with
// [Gledki.checkSources] that its template files are the same as when it was
// written (`info` is the FileInfo of the template file), parses its
// compiled text into a parsed template and keeps both in memory for the next
// call. If the compiled file cannot be read (also when it is outside the
// roots), has no header, was made from other template files or its
// compiled text cannot be parsed, it returns nil and the error.
func (t *Gledki) loadCompiled(fullPath string, info fs.FileInfo) (*compiledTemplate, error) {
	if compiledT, ok := t.compiled.load(fullPath); ok {
		return compiledT, nil
	}
	// t.Logger.Debugf("loadCompiled('%s')", fullPath)
	r, rel, err := t.compiledFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("compiled file: %w", err)
	}
	data, err := r.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("compiled file: %w", err)
	}
	name := filepath.Join(r.Name(), rel)
	sources, text, ok := parseHeader(t.tags, string(data))
	if !ok {
		return nil, fmt.Errorf("compiled file %s: no header of version %d", name, compiledVersion)
	}
	if err = t.checkSources(filepath.Dir(name), fullPath, info, sources); err != nil {
		return nil, fmt.Errorf("compiled file %s: %w", name, err)
	}
	compiledT := t.parse(text)
	if compiledT.unclosed {
		// Compile it again from the template files, so that the template
		// file with the start delimiter without an end delimiter is reported.
		return nil, fmt.Errorf(
			"compiled file %s: start delimiter %q without end delimiter", name, t.tags[0])
	}
	if compiledT.callErr != nil {
		// Compile it again from the template files, so that the wrong call
		// is reported with the template file and the line.
		return nil, fmt.Errorf("compiled file %s: %w", name, compiledT.callErr)
	}
	t.compiled.store(fullPath, compiledT)
	return compiledT, nil
}

// storeCompiled writes the header with the template files `sources` and the
// compiled text `text` to the compiled file of the template file `fullPath`
// (see [Gledki.compiledFile]). It returns an error, if the compiled file
// cannot be written, also when it would be outside the roots.
//
// The file is replaced at once (atomically): the content is first written to a new
// temporary file in the same directory, and then the temporary file is renamed
// to the compiled file. Writing straight into the compiled file would first
// empty it and then fill it. Another goroutine, which reads the compiled file
// in between (for example while serving another of the first requests after
// the start of the application), would get an empty template without an
// error and would render an empty page. A rename never shows a half written
// file: a reader gets either the old file or the new one. The name of the
// temporary file also ends with the extension of the compiled files, so
// cleaning them (for example `rm *.htmc`) removes a temporary file, which was
// left after a crash, too.
// TODO: Decide whether the file has to contain also a private stash of the
// template (for example as a gob).
func (t *Gledki) storeCompiled(fullPath, text string, sources []sourceFile) error {
	// t.Logger.Debugf("storeCompiled('%s')", fullPath)
	header, err := formatHeader(t.tags, sources)
	if err != nil {
		return err
	}
	r, rel, err := t.compiledFile(fullPath)
	if err != nil {
		return err
	}
	dir, name := filepath.Split(rel)
	if dir != "" {
		// The template file may be in a folder, which the first root does not
		// have. It is made open for the other users of the system: the program
		// may be run by another one the next time, and a folder, which it
		// cannot open, is an error, also when the template file is in the next
		// root. os.Root needs also the right to read the folder.
		if err = r.MkdirAll(filepath.Clean(dir), 0o755); err != nil {
			return err
		}
	}
	ext := t.ext + CompiledSuffix
	tmp, tmpRel, err := createTemp(r, dir, strings.TrimSuffix(name, ext)+".*"+ext)
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(header + text)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = r.Rename(tmpRel, rel)
	}
	if err != nil {
		_ = r.Remove(tmpRel)
	}
	return err
}

// Execute takes the compiled template of the template file `path` (making it
// first, if needed – see [Gledki.Compile]) and executes its parsed template
// with the values from [Gledki.Stash] and clears Gledki.Stash afterwards.
//
// `path` is the path of the template file in a root, as in [Gledki.Exec]. The
// extension, given to [New], is added, if it is missing. Example: with the root
// /home/user/app/templates "view" is /home/user/app/templates/view.htm.
//
// Deprecated: Execute uses the shared [Gledki.Stash], so it cannot be used by
// many goroutines at the same time. In v0.8.0 Execute takes the stash as an
// argument, like [Gledki.Exec]. Until then use Exec.
func (t *Gledki) Execute(w io.Writer, path string) (int64, error) {
	defer clear(t.Stash)
	return t.Exec(w, path, t.Stash)
}

// loadFiles walks the paths in roots and loads each template file
// (a file with the extension, given to [New]).
func (t *Gledki) loadFiles() error {
	for _, root := range t.roots {
		// With the separator at the end WalkDir goes also into a root, which is
		// a symbolic link.
		if err := filepath.WalkDir(root.Name()+string(filepath.Separator),
			func(path string, _ fs.DirEntry, err error) error {
				if strings.HasSuffix(path, t.ext) {
					if _, err = t.loadFound(path); err != nil {
						return err
					}
				}
				return err
			}); err != nil {
			return err
		}
	}
	return nil
}

// LoadFile is used to load a template from disk or, if [CacheTemplates] is
// true, from memory, if it was already loaded before. Returns the template
// text or error if template cannot be loaded. `path` is the path of the file
// in a root, for example partials/form; an absolute path or a path out of the
// roots is an error (see Roots in the package documentation).
func (t *Gledki) LoadFile(path string) (string, error) {
	_, file, err := t.loadFile(path)
	return file.text, err
}

// loadFile does the work of [Gledki.LoadFile] and returns the full path of the
// template file `path` and the file with its [fs.FileInfo] from the time, when
// its text was read.
func (t *Gledki) loadFile(path string) (string, loadedFile, error) {
	fullPath, err := t.findFile(path)
	if err != nil {
		return "", loadedFile{}, err
	}
	file, err := t.loadFound(fullPath)
	if err != nil {
		return "", loadedFile{}, err
	}
	return fullPath, file, nil
}

// loadFound returns the template file with the full path `fullPath`, which is
// already found in a root: from memory, if [CacheTemplates] is true and the
// file was loaded before, or from disk.
func (t *Gledki) loadFound(fullPath string) (loadedFile, error) {
	if CacheTemplates {
		if file, ok := t.files.load(fullPath); ok && file.text != `` {
			return file, nil
		}
	}
	file, err := t.readFile(fullPath)
	if err != nil {
		return loadedFile{}, err
	}
	if CacheTemplates {
		t.files.store(fullPath, file)
	}
	return file, nil
}

// readFile reads the template file `fullPath` from disk. Its [fs.FileInfo] is
// taken before the text: if the file is changed meanwhile, the next process
// sees another time and makes the compiled file again.
func (t *Gledki) readFile(fullPath string) (file loadedFile, err error) {
	r, rel, ok := t.deepestRoot(fullPath)
	if !ok {
		return loadedFile{}, fmt.Errorf("template %s: %w", fullPath, errOutsideRoots)
	}
	f, err := r.Open(rel)
	if err != nil {
		return loadedFile{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return loadedFile{}, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return loadedFile{}, err
	}
	return loadedFile{text: string(data), info: info}, nil
}

/*
MustLoadFile does the same as [Gledki.LoadFile], but panics in case the
template file cannot be loaded.
*/
func (t *Gledki) MustLoadFile(path string) string {
	partial, err := t.LoadFile(path)
	if err != nil {
		t.Logger.Panic(err)
	}
	return partial
}

// MergeStash adds entries into [Gledki.Stash], used by [Gledki.Execute]. If
// entries with the same key exist, they will be overridden with the new
// values.
//
// Deprecated: Gledki.Stash is shared by all goroutines, which use this
// Gledki. Pass a Stash to [Gledki.Exec] instead. Removed in v0.8.0.
func (t *Gledki) MergeStash(data Stash) {
	maps.Copy(t.Stash, data)
}

// findRoots finds the given root paths, opens them and keeps them in
// [Gledki.roots] with their absolute paths. A relative root is looked for in
// the working folder and then in the folders above it. If some of the roots
// does not exist or cannot be opened as an [os.Root], this function returns an
// error.
func (t *Gledki) findRoots(roots []string) error {
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			absRoot := findDirUp(root)
			if absRoot == "" {
				return fmt.Errorf(
					"gledki root directory '%s': %w! You have to create it",
					root, os.ErrNotExist)
			}
			root = absRoot
		} else if !dirExists(root) {
			return fmt.Errorf("gledki root directory '%s': %w", root, os.ErrNotExist)
		}
		r, err := os.OpenRoot(root)
		if err != nil {
			return fmt.Errorf("gledki root directory '%s': %w", root, err)
		}
		t.roots = append(t.roots, r)
	}
	return nil
}

func findDirUp(dir string) string {
	cwd, _ := os.Getwd()
	absRoot := filepath.Join(cwd, dir)
	if dirExists(absRoot) {
		return absRoot
	}
	for !dirExists(absRoot) {
		cwd = filepath.Dir(cwd)
		absRoot = filepath.Join(cwd, dir)
		if dirExists(absRoot) {
			return absRoot
		}
		if cwd[len(cwd)-1] == filepath.Separator {
			break
		}
	}
	return ""
}

func dirExists(path string) bool {
	finfo, err := os.Stat(path)
	return err == nil && finfo.IsDir()
}

// Logger is implemented by gommon/log on which we depend.
type Logger interface {
	Debug(args ...any)
	Debugf(format string, args ...any)
	DisableColor()
	Error(args ...any)
	Errorf(format string, args ...any)
	Fatal(i ...any)
	Fatalf(format string, args ...any)
	Info(args ...any)
	Infof(format string, args ...any)
	Panic(i ...any)
	Panicf(format string, args ...any)
	SetHeader(h string)
	SetLevel(v log.Lvl)
	SetOutput(w io.Writer)
	Warn(args ...any)
	Warnf(format string, args ...any)
}
