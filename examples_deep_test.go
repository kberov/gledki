package gledki_test

import (
	"encoding/json"
	"io"
	"log"
	"os"

	gl "github.com/kberov/gledki"
)

// SetDeep lets a template write data, which the program has not seen before:
// here the settings of an application, parsed from JSON, become a manifest in
// the spirit of Kubernetes. The idea comes from kro (https://kro.run), whose
// resources are written with ${schema.spec.namePrefix}. The template takes
// only what it needs: a name with a prefix, a number of a list, a condition
// and the list of containers, which Each goes through.
func ExampleSetDeep() {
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
	// Output:
	// name: shop-web
	// replicas: 3
	// port: 443
	// tls: on
	// containers:
	//   - name: web
	//     image: nginx:1.27
	//   - name: cache
	//     image: redis:7
}

// The settings of a site, kept in a JSON file, write its page: the title, the
// name of the author and the menu. A new item of the menu needs no change in
// Go.
func ExampleSetDeep_site() {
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
	// Output:
	// <h1>Notes on Go</h1>
	// <p>by Ana</p>
	// <nav><a href="/">Home</a><a href="/archive">Archive</a></nav>
}

// deepUser is the user of [ExampleSetDeep_method].
type deepUser struct {
	Name  string
	Admin bool
}

// WriteBadge writes the badge of the user. Its signature is that of a
// TagFunc, so the method itself can be put in the stash.
func (u *deepUser) WriteBadge(w io.Writer, _ string) (int, error) {
	if !u.Admin {
		return 0, nil
	}
	return io.WriteString(w, "<b>admin</b>")
}

// A template does not call methods, but a tree made in Go can hold a method
// as a TagFunc. It runs only when the template reaches ${user.badge}, so the
// logic stays in Go and the template only says where its output goes.
func ExampleSetDeep_method() {
	u := &deepUser{Name: "Ana", Admin: true}
	stash := gl.Stash{}
	gl.SetDeep(stash, "user", map[string]any{
		"name":  u.Name,
		"badge": gl.TagFunc(u.WriteBadge),
	})
	// examples/badge.htm:
	// <p>${user.name} ${user.badge}</p>
	_, _ = newExamples().Exec(os.Stdout, "examples/badge", stash)
	// Output:
	// <p>Ana <b>admin</b></p>
}
