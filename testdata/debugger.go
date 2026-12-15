package main

import "errors"

type point struct{ x, y int }

// Globals have a fixed address in DWARF, so every field is readable.
var (
	gStr  = "hello"
	gSl   = []int{1, 2, 3}
	gAny  any = 42
	gNil  error
	gErr  = errors.New("boom")
	gP    = point{3, 4}
	sink  []any
	stops int
)

//go:noinline
func stop() { stops++ }

func main() {
	stop()
	sink = []any{gStr, gSl, gAny, gNil, gErr, gP}
}
