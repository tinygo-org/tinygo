package main

import (
	_ "embed"
	"time"
)

//go:embed hello.txt
var hello string

func main() {
	for {
		print(hello)
		time.Sleep(time.Second)
	}
}
