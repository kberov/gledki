package demo_test

import "fmt"

// say has a name to greet.
type say struct {
	name string
}

func ExampleRun_whole() {
	fmt.Println(say{name: "whole"}.name)
	// Output: whole
}
