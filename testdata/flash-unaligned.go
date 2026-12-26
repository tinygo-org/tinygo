package main

import "machine"

func main() {
	check(machine.Flash.EraseBlocks(0, 1))
	write("<<", 248)
	write("unaligned", 250) // crosses the 256 byte page
	write(">>", 259)

	got := make([]byte, 13)
	_, err := machine.Flash.ReadAt(got, 248)
	check(err)
	println(string(got))
}

func write(s string, off int64) {
	n, err := machine.Flash.WriteAt([]byte(s), off)
	check(err)
	if n != len(s) {
		println("wrong length", n)
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
