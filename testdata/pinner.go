package main

import "runtime"

func main() {
	var p runtime.Pinner
	p.Pin(new(int))
	p.Pin(new(string))
	p.Unpin()
}
