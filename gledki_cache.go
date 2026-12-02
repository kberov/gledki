package gledki

import (
	"maps"
	"sync"
	"sync/atomic"
)

// namedCache keeps the compiled templates by the name, which the program gives
// to [Gledki.Exec] (for example "page"), so that the next execution finds its
// template with one lookup, as the first thing it does, and does nothing else
// (see [Gledki.compile]).
//
// Why not a [sync.Map], as for the other caches: a sync.Map hashes its key as
// an any, which costs more than hashing a string, and on a page with only
// values this lookup is a large part of the work of Gledki. The templates are
// stored rarely, once for every name, and read at every execution, so the map
// is never changed: a store copies it, adds the name and puts the new map in
// place. A read is an atomic load and a lookup in an ordinary map.
type namedCache struct {
	m  atomic.Pointer[map[string]*compiledTemplate]
	mu sync.Mutex // only for store
}

// load returns the compiled template kept under `name`.
func (c *namedCache) load(name string) (*compiledTemplate, bool) {
	m := c.m.Load()
	if m == nil {
		return nil, false
	}
	compiledT, ok := (*m)[name]
	return compiledT, ok
}

// store keeps `compiledT` under `name`.
func (c *namedCache) store(name string, compiledT *compiledTemplate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.m.Load()
	m := make(map[string]*compiledTemplate, 1)
	if old != nil {
		m = make(map[string]*compiledTemplate, len(*old)+1)
		maps.Copy(m, *old)
	}
	m[name] = compiledT
	c.m.Store(&m)
}
