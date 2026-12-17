package gledki

import (
	"encoding/json"
	"testing"
)

// init registers deepLen, which takes a list of leaves, as SetDeep leaves it.
func init() {
	Func("deepLen", StashFunc1(func(_ Stash, list []any) int { return len(list) }))
}

// deepCases are the cases of [TestSetDeepTemplates]: the data is parsed from
// JSON and put in the stash with [SetDeep] under the key "app".
var deepCases = []struct{ name, json, page, want string }{
	{"leaves", `{"spec": {"name": "shop", "replicas": 3}}`,
		"${app.spec.name}:${app.spec.replicas}", "shop:3"},
	{"a number of a list", `{"ports": [443, 80]}`, "${app.ports.1}", "80"},
	{"a condition", `{"tls": true}`, "${If(app.tls, `on`)}", "on"},
	{"each item", `{"items": [{"n": "a"}, {"n": "b"}]}`, "${Each(app.items, Exec(`row`))}", "[a][b]"},
	{"an empty list", `{"items": []}`, "${Each(app.items, Exec(`row`))}", ""},
	{"a list of leaves", `{"tags": ["a", "b"]}`, "${deepLen(app.tags)}", "2"},
	{"an empty list of leaves", `{"tags": []}`, "${deepLen(app.tags)}", "0"},
}

// TestSetDeepTemplates checks that the keys of SetDeep are written by tags and
// taken by calls as any other key, also an empty list by Each.
func TestSetDeepTemplates(t *testing.T) {
	for _, c := range deepCases {
		t.Run(c.name, func(t *testing.T) {
			var data map[string]any
			if err := json.Unmarshal([]byte(c.json), &data); err != nil {
				t.Fatal(err)
			}
			stash := Stash{}
			SetDeep(stash, "app", data)
			runCallCases(t, []callCase{{name: c.name,
				files: map[string]string{"page.htm": c.page, "row.htm": "[${n}]"},
				stash: stash, want: c.want}})
		})
	}
}
