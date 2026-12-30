package main

import (
	"runtime"
	"time"
)

func main() {
	runtime.AdjustTimeOffset(1136214245 * 1e9)
	println(time.Now().Unix())
}
