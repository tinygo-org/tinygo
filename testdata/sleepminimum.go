package main

import "time"

func main() {
	var failures int
	for _, d := range []time.Duration{500 * time.Nanosecond, 1501 * time.Nanosecond} {
		for i := 0; i < 10; i++ {
			start := time.Now()
			time.Sleep(d)
			if elapsed := time.Since(start); elapsed < d {
				failures++
			}
		}
	}
	if failures != 0 {
		panic("time.Sleep returned early")
	}
	println("sleep minimum ok")
}
