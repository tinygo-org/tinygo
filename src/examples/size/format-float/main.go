package main

import "strconv"

var values = []float64{0, 1, -2.5, 3.14159}

func main() {
	for _, v := range values {
		println(strconv.FormatFloat(v, 'f', -1, 64))
	}
}
