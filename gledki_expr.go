package gledki

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"
)

// parseExpr parses the tag content `content` as a Go expression: with
// [quickExpr], when it knows everything in it, else with [parser.ParseExpr],
// so the errors and their messages are those of go/parser.
func parseExpr(content string) (ast.Expr, error) {
	if e, ok := quickExpr(content); ok {
		return e, nil
	}
	return parser.ParseExpr(content)
}

// quickExpr parses the tag content `content` into the same tree as
// [parser.ParseExpr], with the same places, but only when the content has
// nothing but names (also with dots), calls, strings in “ or "" without a
// backslash, decimal integers and floats (also with a minus before them),
// spaces, tabs and new lines (see [quickParser.lines]), and is not too complex
// (see [maxNesting]). For anything else ok is false and go/parser decides.
//
// Why it exists: a program run as CGI is a new process for every request, and
// it parses the calls of the compiled files again. go/parser is made for all of
// Go and does much more than a tag needs, so most of the time of reading a
// compiled file with calls went into it.
func quickExpr(content string) (e ast.Expr, ok bool) {
	p := quickParser{s: content}
	p.lines()
	if e, ok = p.expr(); !ok {
		return nil, false
	}
	if p.space(); p.i != len(p.s) {
		return nil, false
	}
	return e, true
}

// maxNesting is how many calls and dots, one in another or one after another,
// [quickExpr] takes. go/parser has a limit too (100000), because a parser, which
// calls itself for each of them, would fill the stack, and that stops the whole
// program. 50 is much more than a template needs.
const maxNesting = 50

// tooComplex tells whether the tag content `content` has more than
// [maxNesting] calls and dots one in another or one after another.
func tooComplex(content string) bool {
	if strings.Count(content, "(")+strings.Count(content, ".") <= maxNesting {
		return false
	}
	p := quickParser{s: content}
	p.lines()
	_, ok := p.expr()
	return !ok && p.nesting > maxNesting
}

// quickParser is the state of [quickExpr]: the content, where it is in it and
// in how many calls and dots it is.
type quickParser struct {
	s       string
	i       int
	nesting int
}

// pos returns the place of the current byte, as go/parser counts it.
func (p *quickParser) pos() token.Pos {
	return token.Pos(p.i + 1)
}

// space skips spaces and tabs.
func (p *quickParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

// lines skips spaces, tabs and new lines. It is for the places, where an
// expression in Go may continue on the next line: at the start and after "(",
// "," and ".". Anywhere else a new line ends the expression, as in Go.
func (p *quickParser) lines() {
	for p.space(); p.i < len(p.s) && (p.s[p.i] == '\n' || p.s[p.i] == '\r'); p.space() {
		p.i++
	}
}

// expr parses an operand: a negative number, a number, a string, or a name
// with its selectors and calls.
func (p *quickParser) expr() (ast.Expr, bool) {
	if p.i >= len(p.s) {
		return nil, false
	}
	switch c := p.s[p.i]; {
	case c == '-':
		e := &ast.UnaryExpr{OpPos: p.pos(), Op: token.SUB}
		p.i++
		p.space()
		lit, ok := p.number()
		e.X = lit
		return e, ok
	case c >= '0' && c <= '9':
		return p.number()
	case c == '`' || c == '"':
		return p.str()
	}
	return p.operand()
}

// number parses a decimal integer without a leading zero, or `digits.digits`.
func (p *quickParser) number() (*ast.BasicLit, bool) {
	start := p.i
	lit := &ast.BasicLit{ValuePos: p.pos(), Kind: token.INT}
	p.digits()
	if p.i == start || (p.s[start] == '0' && p.i-start > 1) {
		return nil, false
	}
	if p.i < len(p.s) && p.s[p.i] == '.' {
		p.i++
		fraction := p.i
		if p.digits(); p.i == fraction || p.s[start] == '0' && fraction-start > 2 {
			return nil, false
		}
		lit.Kind = token.FLOAT
	}
	if p.i < len(p.s) {
		// 1e3, 0x1, 1_000, 1.5.3 and the like are for go/parser.
		if r, _ := utf8.DecodeRuneInString(p.s[p.i:]); r == '.' || isLetter(r) || isDigit(r) {
			return nil, false
		}
	}
	lit.Value, lit.ValueEnd = p.s[start:p.i], p.pos()
	return lit, true
}

// digits skips the ASCII digits.
func (p *quickParser) digits() {
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
}

// str parses a string in “ or "" on one line, without a backslash and without
// a character, which go/parser would refuse or change.
func (p *quickParser) str() (*ast.BasicLit, bool) {
	quote := p.s[p.i]
	start := p.i
	lit := &ast.BasicLit{ValuePos: p.pos(), Kind: token.STRING}
	for p.i++; p.i < len(p.s); {
		r, size := utf8.DecodeRuneInString(p.s[p.i:])
		switch {
		case r == rune(quote):
			p.i++
			lit.Value, lit.ValueEnd = p.s[start:p.i], p.pos()
			return lit, true
		case r == '\\' || r == '\n' || r == '\r' || r == 0 || r == '\uFEFF' || r == utf8.RuneError:
			return nil, false
		}
		p.i += size
	}
	return nil, false
}

// operand parses a name and then its selectors (`.name`) and calls
// (`(arguments)`), as many as there are, up to [maxNesting].
func (p *quickParser) operand() (ast.Expr, bool) {
	var e ast.Expr
	var ok bool
	if e, ok = p.name(); !ok {
		return nil, false
	}
	outside := p.nesting
	for p.space(); p.i < len(p.s) && (p.s[p.i] == '.' || p.s[p.i] == '('); p.space() {
		if p.nesting++; p.nesting > maxNesting {
			return nil, false
		}
		if p.s[p.i] == '.' {
			p.i++
			p.lines()
			sel, ok := p.name()
			if !ok {
				return nil, false
			}
			e = &ast.SelectorExpr{X: e, Sel: sel}
		} else if e, ok = p.call(e); !ok {
			return nil, false
		}
	}
	p.nesting = outside
	return e, true
}

// name parses an identifier, which is not a keyword of Go.
func (p *quickParser) name() (*ast.Ident, bool) {
	start := p.i
	for p.i < len(p.s) {
		r, size := utf8.DecodeRuneInString(p.s[p.i:])
		if !isLetter(r) && (p.i == start || !isDigit(r)) {
			break
		}
		p.i += size
	}
	name := p.s[start:p.i]
	if name == "" || token.IsKeyword(name) {
		return nil, false
	}
	return &ast.Ident{NamePos: token.Pos(start + 1), Name: name}, true
}

// call parses the arguments of a call of `fun`, from its "(" to its ")". As in
// Go, there may be a comma after the last argument, so that ")" can be on a
// line of its own.
func (p *quickParser) call(fun ast.Expr) (*ast.CallExpr, bool) {
	c := &ast.CallExpr{Fun: fun, Lparen: p.pos()}
	p.i++
	for p.lines(); p.i < len(p.s) && p.s[p.i] != ')'; p.lines() {
		arg, ok := p.expr()
		if !ok {
			return nil, false
		}
		c.Args = append(c.Args, arg)
		if p.space(); p.i < len(p.s) && p.s[p.i] == ')' {
			break
		}
		if p.i >= len(p.s) || p.s[p.i] != ',' {
			return nil, false
		}
		p.i++
	}
	if p.i >= len(p.s) {
		return nil, false
	}
	c.Rparen = p.pos()
	p.i++
	return c, true
}

// isLetter and isDigit tell the letters and the digits of Go names, as the
// scanner of Go does.
func isLetter(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || r == '_' ||
		r >= utf8.RuneSelf && unicode.IsLetter(r)
}

func isDigit(r rune) bool {
	return '0' <= r && r <= '9' || r >= utf8.RuneSelf && unicode.IsDigit(r)
}
