package main

import (
	"os"
	"syscall/js"
	"time"
)

func main() {
	name := js.Global().Get("process").Get("argv").Index(3).String()
	println("wasmexit test:", name)
	switch name {
	case "normal":
		return
	case "exit-0":
		os.Exit(0)
	case "exit-0-sleep":
		time.Sleep(time.Millisecond)
		println("slept")
		os.Exit(0)
	case "exit-1":
		os.Exit(1)
	case "exit-1-sleep":
		time.Sleep(time.Millisecond)
		println("slept")
		os.Exit(1)
	}
	println("unknown wasmexit test")
}
