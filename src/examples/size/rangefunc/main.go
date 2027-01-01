package main

// This program uses range-over-func loops over standard and custom iterators.
// See https://github.com/tinygo-org/tinygo/issues/7309.

import (
	"maps"
	"slices"
)

type reading struct {
	sensor uint8
	value  int16
}

var readings []reading

// above is an iterator over the readings at or above a limit.
func above(limit int16) func(func(int, reading) bool) {
	return func(yield func(int, reading) bool) {
		for i, r := range readings {
			if r.value >= limit && !yield(i, r) {
				return
			}
		}
	}
}

//go:noinline
func lastAbove(limit int16) int {
	for i := range above(limit) {
		return i
	}
	return -1
}

//go:noinline
func sumBackward() int {
	sum := 0
	for _, r := range slices.Backward(readings) {
		sum = sum*3 + int(r.value)
	}
	return sum
}

//go:noinline
func peaks(limit int16) map[uint8]int16 {
	peak := map[uint8]int16{}
	for _, r := range above(limit) {
		peak[r.sensor] = max(peak[r.sensor], r.value)
	}
	return peak
}

func main() {
	for i := range 16 {
		readings = append(readings, reading{uint8(i % 3), int16(i*7%11 - 3)})
	}
	println(lastAbove(5), sumBackward())
	peak := peaks(0)
	for _, sensor := range slices.Sorted(maps.Keys(peak)) {
		println(sensor, peak[sensor])
	}
}
