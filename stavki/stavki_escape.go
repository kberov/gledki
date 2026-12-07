package stavki

import (
	"fmt"
	"html"
	"strings"
)

// Escape escapes the special HTML characters (<, >, &, ' and ") in each part
// and returns the parts joined in one string. A part must be a string or a
// []byte; any other type, also a [TagFunc] or a number, panics.
//
// stavki does not escape by itself: a string or a []byte as the content of a
// tag, and the value of an attribute in [Attrs], are written as they are, so
// they can be ready HTML. Pass the data of the user (names, messages,
// anything that comes from outside) through Escape, before it becomes the
// content of a tag or the value of an attribute. Escape escapes the quotes
// too, so its result is safe between the double quotes of an attribute:
//
//	Div(nil, Escape(user.FirstName, " ", user.LastName))
//	Img(Attrs{Alt: Escape(user.FirstName)})
func Escape(parts ...any) string {
	if len(parts) == 1 {
		return escapeOne(parts[0])
	}
	var b strings.Builder
	for _, part := range parts {
		b.WriteString(escapeOne(part))
	}
	return b.String()
}

// escapeOne escapes one part for [Escape]. Strings come first, because they
// are passed most often.
func escapeOne(part any) string {
	switch p := part.(type) {
	case string:
		return html.EscapeString(p)
	case []byte:
		return html.EscapeString(string(p))
	default:
		panic(fmt.Sprintf(`Escape: unexpected part type %T, expected string or []byte`, part))
	}
}
