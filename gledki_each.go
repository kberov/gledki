package gledki

import "io"

// Each writes `row` once for every item of `items`; in a template it is the
// builtin Each: ${Each(items, Exec(`row`))}. While the row is written for
// an item, the stash has the values of the page and of the item, as the body
// of a for loop in Go sees the names outside of it:
//
//   - every key of the page is seen;
//   - a key of the item shadows the key of the page with the same name, as :=
//     in the body of the loop;
//   - Set is as = in Go: Set of a key of the item changes the value of this
//     item, which goes away with it; Set of another key changes the value of
//     the page, which stays after the item and after Each. A function of the
//     user, which writes to the stash, does the same as Set.
//
// After every item, also after an error or a panic, the keys of the item are
// taken back: a shadowed key has the value of the page again, and a key, which
// the page did not have, is deleted. The map itself stays the same, because
// the templates, which are executed, use it. A nested Each is one more inner
// scope.
//
// A stash key as the second argument, for example `row` in
// ${Set(`row`, Exec(`row`))}${Each(items, row)}, is read for every item, in
// the scope of the item: an item with a key of the same name shadows it, and
// then the value of the item must be a call too (see [Deferred]).
//
// What Each does with `items`:
//
//   - An empty []Stash writes nothing.
//   - A nil []Stash writes nothing.
//   - In a template an empty []any writes nothing. This is what [SetDeep]
//     would produce from an empty list from JSON or YAML.
//   - In a template a missing key panics. Its name may be mistyped.
//   - In a template a null from JSON panics. It looks like a missing key.
//   - In a template any other value panics.
//
// From Go a function of the user can choose and prepare the items and pass
// them to Each, with the Deferred it got (see the example).
func Each(stash Stash, items []Stash, row Deferred) TagFunc {
	return func(w io.Writer, tag string) (nn int, err error) {
		var undo []undoEntry
		for _, item := range items {
			undo = overlay(stash, item, undo[:0])
			n, err := writeItem(w, tag, stash, row, undo)
			nn += n
			if err != nil {
				return nn, err
			}
		}
		return nn, nil
	}
}

// undoEntry is what [overlay] remembers about one key of the stash, so that
// [restore] can take the key back.
//
// Why it exists: Each lays the values of an item over the stash of the page
// and takes them back after the item, instead of copying the whole page for
// every item. Only the keys of the item are remembered, so the work is as
// much as the item has keys, not as much as the page has.
type undoEntry struct {
	key   string
	value any  // the value of the page under key
	had   bool // the page had key
}

// overlay writes the values of `item` into `stash`. For every key it appends
// to `undo` what the stash had under it and returns `undo`.
func overlay(stash, item Stash, undo []undoEntry) []undoEntry {
	for k, v := range item {
		old, had := stash[k]
		undo = append(undo, undoEntry{key: k, value: old, had: had})
		stash[k] = v
	}
	return undo
}

// restore takes back the keys in `undo` (see [overlay]), the last one first.
func restore(stash Stash, undo []undoEntry) {
	for i := len(undo) - 1; i >= 0; i-- {
		u := undo[i]
		if u.had {
			stash[u.key] = u.value
		} else {
			delete(stash, u.key)
		}
	}
}

// writeItem writes `row` for one item, which is already laid over `stash`
// with `undo`, and takes the item back, also when the row panics.
func writeItem(w io.Writer, tag string, stash Stash, row Deferred, undo []undoEntry) (int, error) {
	defer restore(stash, undo)
	return row(w, tag)
}
