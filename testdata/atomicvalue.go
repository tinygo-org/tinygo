package main

import "sync/atomic"

var value atomic.Value

func main() {
	value.Store("hello")
	println(value.Load().(string))
}
