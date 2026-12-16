package stavki_test

import (
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"

	// The package is imported with a dot, so its functions are called without
	// "stavki." in front of them: Div instead of stavki.Div.
	. "github.com/kberov/gledki/stavki"
)

// Escape the data of the user, before it becomes the content of a tag or the
// value of an attribute. Otherwise the browser would run the script, and the
// quote in the name would end the value of alt and add onmouseover to the tag.
func ExampleEscape() {
	comment := `<script>alert("x")</script> & co`
	fmt.Println(ToHTML(Div(nil, Escape(comment))))
	name := `Ana" onmouseover="alert(1)`
	fmt.Println(ToHTML(Img(Attrs{Alt: Escape(name)})))
	// Output:
	// <div>&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; &amp; co</div>
	// <img alt="Ana&#34; onmouseover=&#34;alert(1)" />
}

// invoice is a row of a list of invoices.
type invoice struct {
	ID     int64
	Number string
	Buyer  string
	Total  float64
}

// invoicesList makes a list of invoices in a loop: a row for each invoice,
// with a background, which changes from row to row. The number is a link to
// the invoice. The buyer comes from outside, so it is escaped. The total is a
// number, which is written as it is.
func invoicesList(invoices []invoice) TagFunc {
	rows := make([]any, 0, len(invoices))
	for i, inv := range invoices {
		background := `bg-light`
		if i%2 == 1 {
			background = `bg-white`
		}
		href := `/invoices/` + strconv.FormatInt(inv.ID, 10)
		rows = append(rows,
			Div(Attrs{Class: `row ` + background},
				Div(Attrs{Class: `col`}, A(Attrs{Href: href}, Escape(inv.Number))),
				Div(Attrs{Class: `col`}, Escape(inv.Buyer)),
				Div(Attrs{Class: `col`}, inv.Total),
			),
		)
	}
	return AnyHTML(rows...)
}

// Make a piece of HTML from data in a loop, without a template.
func Example_list() {
	fmt.Println(
		ToHTML(
			invoicesList([]invoice{
				{ID: 1, Number: `0000000001`, Buyer: `Smith & Sons`, Total: 120.50},
				{ID: 2, Number: `0000000002`, Buyer: `"Bros" <Ltd>`, Total: 99}}),
		),
	)
	// Output:
	// <div class="row bg-light">
	//     <div class="col">
	//       <a href="/invoices/1">0000000001</a></div>
	//     <div class="col">Smith &amp; Sons</div>
	//     <div class="col">120.5</div></div>
	//   <div class="row bg-white">
	//     <div class="col">
	//       <a href="/invoices/2">0000000002</a></div>
	//     <div class="col">&#34;Bros&#34; &lt;Ltd&gt;</div>
	//     <div class="col">99</div></div>
}

// signOut shows the name of the user and a button for signing out, but only
// when the session is not about to expire.
func signOut(firstName, lastName string, aboutToExpire bool) TagFunc {
	return If(!aboutToExpire,
		AnyHTML(
			Div(Attrs{Class: `col`}, Escape(firstName, ` `, lastName)),
			Button(Attrs{`hx-put`: `/sign/out`}, `Sign Out`),
		),
	)
}

// Write a part only when a condition is true.
func ExampleIf() {
	fmt.Println(ToHTML(signOut(`Ana`, `O'Brien`, false)))
	fmt.Printf("%q\n", ToHTML(signOut(`Ana`, `O'Brien`, true)))
	// Output:
	// <div class="col">Ana O&#39;Brien</div>
	//   <button hx-put="/sign/out">Sign Out</button>
	// ""
}

// orEmpty writes the list of invoices, or a card, which says that there are
// no invoices yet. The card sends the user to the settings, until they are
// saved.
func orEmpty(invoices []invoice, hasSettings bool) TagFunc {
	return IfElse(len(invoices) > 0,
		invoicesList(invoices),
		Div(Attrs{Class: `card`}, `There are no issued invoices yet. `,
			If(!hasSettings, AnyHTML(
				`Please, go to`,
				A(Attrs{Href: `/settings`}, `Settings`),
				` for initial setup.`)),
		),
	)
}

// Choose between two parts; a part can have its own condition inside.
func ExampleIfElse() {
	fmt.Println(ToHTML(orEmpty(nil, false)))
	fmt.Println(ToHTML(orEmpty(nil, true)))
	// Output:
	// <div class="card">There are no issued invoices yet. Please, go to
	//     <a href="/settings">Settings</a> for initial setup.</div>
	// <div class="card">There are no issued invoices yet. </div>
}

// Write a part directly to the http.ResponseWriter of a handler, without a
// template and without making a string first.
func Example_responseWriter() {
	page := Div(Attrs{Class: `card`}, P(nil, Escape(`Tom & Jerry`)))
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(`Content-Type`, `text/html; charset=utf-8`)
		if _, err := WriteValue(w, `page`, page); err != nil {
			// The status and a part of the page are already sent, so the
			// error can only be logged.
			log.Printf("writing the page: %v", err)
		}
	})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, `/`, nil))
	fmt.Println(rec.Header().Get(`Content-Type`))
	fmt.Println(rec.Body.String())
	// Output:
	// text/html; charset=utf-8
	// <div class="card">
	//   <p>Tom &amp; Jerry</p></div>
}

// SetDeep flattens data, which the program has not seen before, into the
// stash: here the settings of an application, parsed from JSON. Every node and
// leaf gets a key with its whole path, so a template can write
// ${app.spec.namePrefix} or ${app.spec.ports.0}. The list of containers
// becomes a []map[string]any with flattened items, ready for Each of gledki.
func ExampleSetDeep() {
	var data map[string]any
	err := json.Unmarshal([]byte(`{"spec": {
		"namePrefix": "shop",
		"replicas": 3,
		"ports": [443, 80],
		"containers": [{"name": "web", "image": "nginx"}]}}`), &data)
	if err != nil {
		log.Fatal(err)
	}
	stash := map[string]any{}
	SetDeep(stash, "app", data)
	for _, key := range slices.Sorted(maps.Keys(stash)) {
		switch v := stash[key].(type) {
		case map[string]any, []any, []map[string]any:
			fmt.Printf("%s: %T\n", key, v)
		default:
			fmt.Printf("%s: %v\n", key, v)
		}
	}
	// Output:
	// app: map[string]interface {}
	// app.spec: map[string]interface {}
	// app.spec.containers: []map[string]interface {}
	// app.spec.containers.0: map[string]interface {}
	// app.spec.containers.0.image: nginx
	// app.spec.containers.0.name: web
	// app.spec.namePrefix: shop
	// app.spec.ports: []interface {}
	// app.spec.ports.0: 443
	// app.spec.ports.1: 80
	// app.spec.replicas: 3
}
