package main

// Tests that run on every target. Each test has its own package, so a rollback
// of one package initializer does not affect the others.

import (
	"github.com/tinygo-org/tinygo/testdata/languageall/atomics"
	"github.com/tinygo-org/tinygo/testdata/languageall/initializer"
	"github.com/tinygo-org/tinygo/testdata/languageall/interfaces"
	"github.com/tinygo-org/tinygo/testdata/languageall/iterators"
)

func main() {
	println("# atomics")
	atomics.Test()
	println("# initializer")
	initializer.Test()
	println("# interfaces")
	interfaces.Test()
	println("# iterators")
	iterators.Test()
}
