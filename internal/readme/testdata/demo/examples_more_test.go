package demo_test

import "fmt"

func ExampleRun_quick() {
	fmt.Println("quick")
	// Output: quick
}

func ExampleRun_raw() {
	fmt.Print(`a
	b
`)
}
