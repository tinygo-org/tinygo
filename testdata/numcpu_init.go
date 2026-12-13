package main

import "runtime"

var early = runtime.NumCPU()

func init() {
	println("init positive:", runtime.NumCPU() > 0)
}

func main() {
	println("var positive:", early > 0)
	println("main positive:", runtime.NumCPU() > 0)
	println("same:", early == runtime.NumCPU())
}
