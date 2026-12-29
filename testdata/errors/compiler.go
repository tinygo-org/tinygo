package main

import _ "unsafe"

//go:wasmimport foo bar
func foo() {
}

//go:align 7
var global int

// Test for https://github.com/tinygo-org/tinygo/issues/4486
type genericType[T any] struct{}

func (genericType[T]) methodWithoutBody()

func callMethodWithoutBody() {
	msg := &genericType[int]{}
	msg.methodWithoutBody()
}

// Two functions exported under one name.
//
//export redeclared
func redeclared1() {}

//export redeclared
func redeclared2() {}

//go:linkname badDecompose internal/abi.DecomposeInterface
func badDecompose(itf interface{}) int

func callBadDecompose() int {
	return badDecompose(nil)
}

type printStruct struct{ a, b int }

func goPrintStruct() {
	go println(printStruct{1, 2})
}

// ERROR: # command-line-arguments
// ERROR: compiler.go:6:6: can only use //go:wasmimport on declarations
// ERROR: compiler.go:10:5: global variable alignment must be a positive power of two
// ERROR: compiler.go:15:23: missing function body
// ERROR: compiler.go:28:6: redeclared redeclared in this program
// ERROR: {{\s}}previous declaration at {{.*}}compiler.go:25
// ERROR: compiler.go:34:21: unsupported signature for internal/abi.DecomposeInterface
// ERROR: compiler.go:40:2: unknown arg type: struct{a int; b int}
