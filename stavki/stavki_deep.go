package stavki

import (
	"fmt"
	"strconv"
)

// DeepLimit is how many levels of maps and lists [SetDeep] goes down. Data
// from JSON or YAML is never so deep. A map, made in Go, which contains
// itself, would make SetDeep go on without end, until the stack overflows,
// and in Go that is a fatal error, which recover cannot catch. So SetDeep
// panics, when it goes deeper. It is a constant, because no real data needs
// more, and it is not one more setting to explain. It is not
// Gledki.IncludeLimit: that limits nested executions of templates and is 4
// by default, less than the levels of ordinary data.
const DeepLimit = 100

// SetDeep flattens the tree `v` into the stash `s`: it writes `v` under `key`
// and every node and leaf of the tree under a key with its whole path, the
// names joined with dots. So data, which the program has not seen before,
// for example parsed from JSON or YAML, can be written by templates without
// any new syntax: the key "schema.spec.namePrefix" is an ordinary key. For
// templates see [gledki.SetDeep].
//
// The tree is walked down through:
//   - map[string]any (also gledki.Stash, which is the same type), and
//     map[any]any, which gopkg.in/yaml.v2 makes; there only the string keys
//     are walked, the others are skipped;
//   - []any: each item gets a key with its number, from 0: "ports.0",
//     "ports.1".
//
// Everything else is a leaf and is written as it is: a string, a number, a
// bool, nil, a TagFunc, a struct, a time.Time, a []string, a
// map[string]string and so on. A list, whose items are all maps, is written
// under its key as a []map[string]any, so that gledki.Each can go through
// it: each item is a new map, in which the item is flattened by the same
// rules, with keys of its own ("name", not "containers.0.name"). Any other
// list, also an empty one, is written as it is, for a function, which takes
// the whole list; gledki.Each takes an empty []any as no items.
//
// Note:
//   - A bool leaf cannot be written by a template: as any bool in the stash
//     it panics, but it can be a condition, for example in [If].
//   - encoding/json makes every number a float64: 3 is written as 3, and 1e6
//     as 1000000.
//   - A time.Time, which gopkg.in/yaml.v3 makes, is a leaf and panics, when
//     it is written.
//   - A key, which is already in the stash, is overwritten.
//
// SetDeep panics, when `s` is nil or when the tree is deeper than
// [DeepLimit].
func SetDeep(s map[string]any, key string, v any) {
	if s == nil {
		panic(fmt.Sprintf("SetDeep(%q): the stash is nil", key))
	}
	setDeep(s, key, key, v, 0)
}

// setDeep is [SetDeep] for the value `v` at the depth `depth` under the key
// `key`. `top` is the key of the first call, for the message of the panic.
func setDeep(s map[string]any, top, key string, v any, depth int) {
	if depth > DeepLimit {
		panic(fmt.Sprintf("SetDeep(%q): more than %d levels; does a map contain itself?", top, DeepLimit))
	}
	s[key] = v
	setChildren(s, top, key+".", v, depth)
	if list, ok := v.([]any); ok {
		if items, ok := flatItems(list, top, depth); ok {
			s[key] = items
		}
	}
}

// setChildren is [setDeep] for the items of the map or the list `v` at the
// depth `depth`. Their keys start with `prefix`. For any other `v` it does
// nothing.
func setChildren(s map[string]any, top, prefix string, v any, depth int) {
	switch t := v.(type) {
	case map[string]any:
		for k, item := range t {
			setDeep(s, top, prefix+k, item, depth+1)
		}
	case map[any]any:
		for k, item := range t {
			if ks, ok := k.(string); ok {
				setDeep(s, top, prefix+ks, item, depth+1)
			}
		}
	case []any:
		for i, item := range t {
			setDeep(s, top, prefix+strconv.Itoa(i), item, depth+1)
		}
	}
}

// flatItems returns the items of the list `list` as flattened maps, when they
// are all maps (see [SetDeep]). An empty list is not changed: it stays a list
// of leaves, for a function, which takes a []any. `depth` is the depth of the
// list.
func flatItems(list []any, top string, depth int) ([]map[string]any, bool) {
	if len(list) == 0 {
		return nil, false
	}
	items := make([]map[string]any, 0, len(list))
	for _, item := range list {
		switch item.(type) {
		case map[string]any, map[any]any:
		default:
			return nil, false
		}
		flat := map[string]any{}
		setChildren(flat, top, "", item, depth+1)
		items = append(items, flat)
	}
	return items, true
}
