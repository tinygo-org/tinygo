package main

// Goroutine and channel tests that need more RAM than AVR has.

import (
	"github.com/tinygo-org/tinygo/testdata/concurrency/chanrecover"
	"github.com/tinygo-org/tinygo/testdata/concurrency/contention"
	"github.com/tinygo-org/tinygo/testdata/concurrency/stringfrombytes"
	"github.com/tinygo-org/tinygo/testdata/concurrency/waves"
)

func main() {
	println("# waves")
	waves.Test()
	println("# contention")
	contention.Test()
	println("# chanrecover")
	chanrecover.Test()
	println("# stringfrombytes")
	stringfrombytes.Test()
}
