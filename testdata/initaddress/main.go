package main

// Package initializers that store, load and copy addresses. Each case has its
// own package, so a rollback of one initializer does not affect the others.

import (
	"github.com/tinygo-org/tinygo/testdata/initaddress/addressbytes"
	"github.com/tinygo-org/tinygo/testdata/initaddress/misaligned"
	"github.com/tinygo-org/tinygo/testdata/initaddress/pointerstore"
	"github.com/tinygo-org/tinygo/testdata/initaddress/rawlayout"
	"github.com/tinygo-org/tinygo/testdata/initaddress/wideaddress"
	"github.com/tinygo-org/tinygo/testdata/initaddress/writeback"
)

func main() {
	println("addressbytes")
	addressbytes.Print()
	println("misaligned")
	misaligned.Print()
	println("pointerstore")
	pointerstore.Print()
	println("rawlayout")
	rawlayout.Print()
	println("wideaddress")
	wideaddress.Print()
	println("writeback")
	writeback.Print()
}
