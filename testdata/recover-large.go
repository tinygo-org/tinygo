package main

// The result is kept in memory because it has more than 64 values.
type largeResult struct {
	a, b int
	pad  [64]uint8
}

func main() {
	large := recoverLargeResult(10)
	println("callee:", large.a, large.b, large.pad[63])
	large = recoverLargeResultClosure(20)
	println("closure:", large.a, large.b, large.pad[63])
}

//go:noinline
func fillLargeResult(r *largeResult, n int) {
	r.a, r.b, r.pad[63] = n, n+1, uint8(n+2)
	panic("fill")
}

// A callee stores the result and then panics.
//
//go:noinline
func recoverLargeResult(n int) (r largeResult) {
	defer func() { recover() }()
	fillLargeResult(&r, n)
	return
}

// A closure stores the result, and its deferred call panics.
//
//go:noinline
func recoverLargeResultClosure(n int) (r largeResult) {
	defer func() { recover() }()
	func() {
		defer func() { panic("closure") }()
		r.a, r.b, r.pad[63] = n, n+1, uint8(n+2)
	}()
	return
}
