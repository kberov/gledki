package demo_test

import (
	"fmt"

	"example.com/demo"
)

func ExampleRun() {
	demo.Run()
	fmt.Println("ran")
	// Output: ran
}

// More shows more.
func Example_more() {
	fmt.Println("more")
	// Output: more
}
