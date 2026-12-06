/*
Package demo shows a README.

# Usage

Call [Run], [fmt.Println] or see [demo]; write `x` with ${x}.
The type [Demo] is not the package [demo].

Delete the `*.htmc` and `a_b` files, a_b and 2*3.

Wrapped lines stay
as they are in the source, `also
code` across lines.
# 1 is not a heading in Markdown.

  - one
  - two, which goes on
    in the next line

Code:

	${If(a, `b`)}

# Features

It is a demo.

# Details

The details.
*/
package demo

// Run runs.
func Run() {}

// Demo is a type.
type Demo struct{}
