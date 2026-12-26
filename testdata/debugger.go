package main

import "errors"

type point struct{ x, y int }

// Globals have a fixed address in DWARF, so every field is readable.
var (
	gStr      = "hello"
	gSl       = []int{1, 2, 3}
	gAny  any = 42
	gNil  error
	gErr      = errors.New("boom")
	gP        = point{3, 4}
	gPtr      = &gP
	gPP   any = &gPtr
	gMap      = map[string]int{"a": 1, "b": 2}
	gMapP     = map[int]point{7: {1, 2}}
	gMapB     = map[string][40]int{"big": {9}}
	gMapI     = map[string]any{"x": 5}
	gMapN map[string]int
	sink  []any
	stops int
)

//go:noinline
func stop() { stops++ }

func main() {
	gMap["c"] = 3
	stop()
	sink = []any{gStr, gSl, gAny, gPP, gNil, gErr, gP, gMap, gMapP, gMapB, gMapI, gMapN}
}
