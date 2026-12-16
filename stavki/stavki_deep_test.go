package stavki

import (
	"fmt"
	"reflect"
	"testing"
)

// deepCase is one case of [TestSetDeep]: what [SetDeep] puts in an empty
// stash for the value `v` under the key `key`.
type deepCase struct {
	name string
	key  string
	v    any
	want map[string]any
}

// designData is the data from the section "Behaviour" of the design, as
// encoding/json makes it from YAML: numbers are float64.
func designData() map[string]any {
	return map[string]any{"spec": map[string]any{
		"namePrefix": "eda",
		"enabled":    true,
		"ports":      []any{80.0, 443.0},
		"containers": []any{map[string]any{"name": "web", "image": "nginx"}},
	}}
}

// designWant is what SetDeep makes of [designData] under the key "schema".
func designWant() map[string]any {
	d := designData()
	spec := d["spec"].(map[string]any)
	container := spec["containers"].([]any)[0]
	return map[string]any{
		"schema":                         d,
		"schema.spec":                    spec,
		"schema.spec.namePrefix":         "eda",
		"schema.spec.enabled":            true,
		"schema.spec.ports":              spec["ports"],
		"schema.spec.ports.0":            80.0,
		"schema.spec.ports.1":            443.0,
		"schema.spec.containers":         []map[string]any{{"name": "web", "image": "nginx"}},
		"schema.spec.containers.0":       container,
		"schema.spec.containers.0.name":  "web",
		"schema.spec.containers.0.image": "nginx",
	}
}

// deepCases are the cases of [TestSetDeep].
var deepCases = []deepCase{
	{name: "design table", key: "schema", v: designData(), want: designWant()},
	{name: "item flattened", key: "k",
		v: []any{map[string]any{"name": "web", "ports": []any{80.0}}},
		want: map[string]any{
			"k":           []map[string]any{{"name": "web", "ports": []any{80.0}, "ports.0": 80.0}},
			"k.0":         map[string]any{"name": "web", "ports": []any{80.0}},
			"k.0.name":    "web",
			"k.0.ports":   []any{80.0},
			"k.0.ports.0": 80.0,
		}},
	{name: "mixed list", key: "k", v: []any{1.0, map[string]any{"a": "x"}},
		want: map[string]any{
			"k":     []any{1.0, map[string]any{"a": "x"}},
			"k.0":   1.0,
			"k.1":   map[string]any{"a": "x"},
			"k.1.a": "x",
		}},
	{name: "empty list", key: "k", v: []any{},
		want: map[string]any{"k": []map[string]any{}}},
	{name: "yaml.v2 keys", key: "k", v: map[any]any{"a": "x", 1: "y"},
		want: map[string]any{"k": map[any]any{"a": "x", 1: "y"}, "k.a": "x"}},
	{name: "yaml.v2 items", key: "k", v: []any{map[any]any{"a": "x"}},
		want: map[string]any{
			"k":     []map[string]any{{"a": "x"}},
			"k.0":   map[any]any{"a": "x"},
			"k.0.a": "x",
		}},
	{name: "leaf", key: "k", v: 5, want: map[string]any{"k": 5}},
	{name: "nil", key: "k", v: nil, want: map[string]any{"k": nil}},
	{name: "typed map is a leaf", key: "k", v: map[string]string{"a": "x"},
		want: map[string]any{"k": map[string]string{"a": "x"}}},
}

func TestSetDeep(t *testing.T) {
	for _, c := range deepCases {
		t.Run(c.name, func(t *testing.T) {
			s := map[string]any{}
			SetDeep(s, c.key, c.v)
			if !reflect.DeepEqual(s, c.want) {
				t.Errorf("got\n%#v\nwant\n%#v", s, c.want)
			}
		})
	}
}

// TagFunc values cannot be compared with reflect.DeepEqual, so a TagFunc leaf
// is checked by its type.
func TestSetDeepTagFuncLeaf(t *testing.T) {
	s := map[string]any{}
	SetDeep(s, "k", map[string]any{"badge": TagFunc(noop)})
	if _, ok := s["k.badge"].(TagFunc); !ok {
		t.Errorf("k.badge is %T, want TagFunc", s["k.badge"])
	}
}

func TestSetDeepOverwrites(t *testing.T) {
	s := map[string]any{"k.a": "old"}
	SetDeep(s, "k", map[string]any{"a": "x"})
	if s["k.a"] != "x" {
		t.Errorf("k.a is %v, want x", s["k.a"])
	}
}

func TestSetDeepNilStash(t *testing.T) {
	got := panicMessage(func() { SetDeep(nil, "k", 1) })
	if want := `SetDeep("k"): the stash is nil`; got != want {
		t.Errorf("panic %q, want %q", got, want)
	}
}

// nested returns `n` maps, one in the other, with a leaf in the last one.
func nested(n int) any {
	var v any = "leaf"
	for range n {
		v = map[string]any{"a": v}
	}
	return v
}

func TestSetDeepLimit(t *testing.T) {
	want := fmt.Sprintf(`SetDeep("k"): more than %d levels; does a map contain itself?`, DeepLimit)
	if got := panicMessage(func() { SetDeep(map[string]any{}, "k", nested(DeepLimit)) }); got != "" {
		t.Errorf("%d levels: panic %q", DeepLimit, got)
	}
	if got := panicMessage(func() { SetDeep(map[string]any{}, "k", nested(DeepLimit+1)) }); got != want {
		t.Errorf("%d levels: panic %q, want %q", DeepLimit+1, got, want)
	}
	self := map[string]any{}
	self["self"] = self
	if got := panicMessage(func() { SetDeep(map[string]any{}, "k", self) }); got != want {
		t.Errorf("a map in itself: panic %q, want %q", got, want)
	}
}

// BenchmarkSetDeep measures SetDeep for the tree of the page Deep of
// BenchmarkCompare in gledki: the cost of flattening, when the data comes anew
// for every execution. The stash is made anew too, as for every request.
func BenchmarkSetDeep(b *testing.B) {
	data := map[string]any{"spec": map[string]any{
		"name":  "shop",
		"env":   map[string]any{"region": "eu-west-1", "account": "123456789"},
		"image": map[string]any{"repo": "nginx", "tag": "1.27"},
	}}
	b.ReportAllocs()
	for b.Loop() {
		SetDeep(map[string]any{}, "app", data)
	}
}
