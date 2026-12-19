package gledki_test

import (
	"fmt"
	"os"
	"sync"

	"github.com/kberov/gledki"
)

// site returns a function, which makes the Gledki of a site with these roots,
// when it is called for the first time, and returns the same one after that.
// It can be called by many goroutines at the same time. So a program, run as
// CGI, makes only the Gledki of the requested site.
func site(roots ...string) func() (*gledki.Gledki, error) {
	return sync.OnceValues(func() (*gledki.Gledki, error) {
		return gledki.New(roots, ".htm", [2]string{"${", "}"}, false)
	})
}

// One program serves many sites. Every site has its own theme with only the
// templates it changes; the rest are taken from the common root.
func ExampleNew_manySites() {
	const dir = "testdata/tpls/examples/sites/"
	// The map is only read after this, so it needs no lock.
	sites := map[string]func() (*gledki.Gledki, error){
		"слово.бг":    site(dir+"winter", dir+"common"),
		"example.com": site(dir+"summer", dir+"common"),
	}
	for _, domain := range []string{"слово.бг", "example.com"} {
		site, ok := sites[domain]
		if !ok {
			fmt.Printf("unknown domain %q\n", domain)
			continue
		}
		g, err := site()
		if err != nil {
			fmt.Println(err)
			continue
		}
		if _, err = g.Exec(os.Stdout, "page", gledki.Stash{"domain": domain}); err != nil {
			fmt.Println(err)
		}
		fmt.Println()
	}
	// Output:
	// <h1>слово.бг</h1>
	// the winter menu
	// <h1>example.com</h1>
	// the common menu
}
