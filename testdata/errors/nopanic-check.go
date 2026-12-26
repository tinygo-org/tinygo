package main

import "os"

//go:nopanic index
func proven(s []int) int {
	sum := 0
	for i := 0; i < len(s); i++ {
		sum += s[i]
	}
	return sum
}

//go:nopanic index
func unproven(s []int, i int) int {
	return s[i] + s[i+1]
}

//go:nopanic slice
func provenSlice(s []int) []int {
	return s[:len(s):len(s)]
}

//go:nopanic slice
func unprovenSlice(s []int, i int) []int {
	return s[i:]
}

//go:nopanic slice
func unprovenMake(n int) []int {
	return make([]int, n)
}

func main() {
	s := []int{1, 2, 3}
	println(proven(s), unproven(s, len(os.Args)), unproven(s, len(os.Args)-1))
	println(len(provenSlice(s)), len(unprovenSlice(s, len(os.Args))), len(unprovenMake(len(os.Args)-5)))
}

// ERROR: nopanic-check.go:16:10: //go:nopanic check is not proven
// ERROR: nopanic-check.go:16:17: //go:nopanic check is not proven
// ERROR: nopanic-check.go:26:10: //go:nopanic check is not proven
// ERROR: nopanic-check.go:31:13: //go:nopanic check is not proven
