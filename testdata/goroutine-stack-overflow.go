package main

type big struct{ a, b, c, d, e, f, g, h int64 }

//go:noinline
func recurse(n int, b big) big {
	defer func(x big) { _ = x.a }(b)
	if n == 0 {
		return b
	}
	return recurse(n-1, b)
}

func main() {
	done := make(chan bool)
	go func() {
		recurse(1<<20, big{})
		done <- true
	}()
	<-done
	println("finished")
}
