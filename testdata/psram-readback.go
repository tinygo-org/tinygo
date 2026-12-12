package main

//go:section .psram
var buffer uint32

func main() {
	println(&buffer)
}
