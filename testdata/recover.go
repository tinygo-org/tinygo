package main

import (
	"runtime"
	"sync"
	"time"
	"unsafe"
)

var wg sync.WaitGroup
var panicMap = map[interface{}]int{}
var recoveredInitValue = recoveredInit()
var initRecoveryValues = initRecoveries()
var repeatedPanicFunc = repeatedPanic

func main() {
	println("recovered init:", recoveredInitValue)
	for i, value := range initRecoveryValues {
		println("init recovery:", i, value)
	}
	println("# simple recover")
	recoverSimple()

	println("\n# repeated recover")
	for i := 0; i < 2048; i++ {
		recoverRepeatedDirect()
		recoverRepeatedIndirect()
	}
	println("repeated recovery: ok")

	println("\n# recover with result")
	result := recoverWithResult()
	println("result:", result)

	println("\n# nested defer frame")
	nestedDefer()

	println("\n# defer arguments")
	for i := 0; i < 4; i++ {
		deferArguments(i)
	}

	println("\n# nested panic: panic inside recover")
	nestedPanic()

	println("\n# panic inside defer")
	panicInsideDefer()

	println("\n# panic replace")
	panicReplace()

	println("\n# defer panic")
	deferPanic()

	println("\n# indirect recover")
	indirectRecover()

	println("\n# runtime.Goexit")
	runtimeGoexit()

	println("\n# repanic")
	recoverRepanic()

	println("\n# recover runtime errors")
	recoverRuntimeError()

	println("\n# recover runtime error messages")
	recoverRuntimeErrorMessages()

	println("\n# recover from nil map and closed channel")
	recoverNilMapAndChan()

	println("\n# recover from hardware signals")
	recoverSignals()
}

func recoveredInit() (result int) {
	defer func() {
		if recover() == "init panic" {
			result += 2
		}
	}()
	result = 40
	panic("init panic")
}

func initRecoveries() [8]int {
	var values [8]int
	for i, body := range []func(){
		func() {},
		initPanic,
		func() { initPanic() },
		func() { defer initPanic() },
		func() {
			defer initPanic()
			defer func() {
				if recover() != nil {
					panic("unexpected panic")
				}
			}()
		},
		func() {
			defer func() {
				defer func() {}()
				_ = recover()
			}()
		},
		func() {
			i := 5
			var a [2]int
			_ = a[i]
		},
		func() {
			defer func() { _ = recover() }()
			defer initPanic()
		},
	} {
		initRecovery(&values[i], body)
	}
	return values
}

func initRecovery(value *int, body func()) {
	*value = 40
	defer func() {
		if recover() == nil {
			*value += 1
		} else {
			*value += 2
		}
	}()
	body()
}

func initPanic() {
	panic("init panic")
}

func recoverSimple() {
	defer func() {
		println("recovering...")
		printitf("recovered:", recover())
	}()
	println("running panic...")
	panic("panic")
}

//go:noinline
func repeatedPanic() {
	panic("repeated")
}

func checkRepeatedRecovery() {
	if recover() != "repeated" {
		panic("unexpected repeated panic")
	}
}

func recoverRepeatedDirect() {
	defer checkRepeatedRecovery()
	repeatedPanic()
}

func recoverRepeatedIndirect() {
	defer checkRepeatedRecovery()
	repeatedPanicFunc()
}

func recoverWithResult() (result int) {
	defer func() {
		printitf("recovered:", recover())
	}()
	result = 3
	println("running panic...")
	panic("panic")
}

func nestedDefer() {
	defer func() {
		printitf("recovered:", recover())
	}()

	func() {
		// The defer here doesn't catch the panic using recover(), so the outer
		// panic should do that.
		defer func() {
			println("deferred nested function")
		}()
		panic("panic")
	}()
	println("unreachable")
}

// The arguments of a deferred call must survive a panic.
func deferArguments(n int) {
	defer func() {
		printitf("recovered:", recover())
	}()
	defer printArguments("first", &n, n)
	panicIf(n == 0)
	n += 10
	if n != 12 {
		p := new(int)
		*p = n * 2
		defer func(a, b int) {
			println("  second", *p, a, b)
		}(n, n+1)
		runtime.GC()
		panicIf(n == 11)
	}
	n += 10
	panicIf(n == 22)
}

func printArguments(name string, p *int, n int) {
	println(" ", name, *p, n)
}

//go:noinline
func panicIf(cond bool) {
	if cond {
		panic("argument panic")
	}
}

func nestedPanic() {
	defer func() {
		printitf("recovered 1:", recover())

		defer func() {
			printitf("recovered 2:", recover())
		}()

		panic("foo")
	}()
	panic("panic")
}

func panicInsideDefer() {
	defer func() {
		printitf("recovered:", recover())
	}()
	defer func() {
		panic("panic")
	}()
}

func panicReplace() {
	defer func() {
		printitf("recovered:", recover())
	}()
	defer func() {
		println("panic 2")
		panic("panic 2")
	}()
	println("panic 1")
	panic("panic 1")
}

func deferPanic() {
	defer func() {
		printitf("recovered from deferred call:", recover())
	}()

	// This recover should not do anything.
	defer recover()

	defer panic("deferred panic")
	println("defer panic")
}

// TODO: Go only allows recover() to succeed when called directly from a
// deferred function. Update this test once runtime recover can distinguish it.
func indirectRecover() {
	defer func() {
		if r := indirectRecoverHelper(); r == nil {
			println("indirect recover returned nil")
		} else {
			printitf("indirect recover returned:", r)
		}
	}()
	panic("indirect panic")
}

//go:noinline
func indirectRecoverHelper() interface{} {
	return recover()
}

func runtimeGoexit() {
	wg.Add(1)
	go func() {
		defer func() {
			println("Goexit deferred function, recover is nil:", recover() == nil)
			wg.Done()
		}()

		runtime.Goexit()
	}()
	wg.Wait()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runtimeGoexitRecoveredPanic()
		println("unreachable after Goexit helper")
	}()
	wg.Wait()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runtimeGoexitNestedRecoveredPanic()
		println("unreachable after nested Goexit helper")
	}()
	wg.Wait()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runtimeGoexitLoopDefers()
		println("unreachable after loop Goexit helper")
	}()
	wg.Wait()
}

func runtimeGoexitRecoveredPanic() {
	defer func() {
		if r := recover(); r != nil {
			printitf("Goexit recovered deferred panic:", r)
		}
	}()
	defer func() {
		panic("panic during Goexit")
	}()
	runtime.Goexit()
}

func runtimeGoexitNestedRecoveredPanic() {
	defer func() {
		defer func() {
			if r := recover(); r != nil {
				printitf("Goexit nested recovered deferred panic:", r)
			}
		}()
		panic("nested panic during Goexit")
	}()
	runtime.Goexit()
}

func runtimeGoexitLoopDefers() {
	for i := 0; i < 2; i++ {
		defer func() {
			println("Goexit loop defer")
		}()
	}
	defer func() {
		if r := recover(); r != nil {
			printitf("Goexit loop recovered deferred panic:", r)
		}
	}()
	defer func() {
		panic("loop panic during Goexit")
	}()
	runtime.Goexit()
}

// Test that a repanic inside a deferred function propagates correctly
// instead of re-running the same defer. This is a regression test for
// tinygo-org/tinygo issue 3449.
func recoverRepanic() {
	// Two defers: inner recovers and repanics, outer should catch it.
	defer func() {
		r := recover()
		if r != nil {
			printitf("outer recovered:", r)
		}
	}()
	defer func() {
		r := recover()
		if r != nil {
			println("inner, repanicking")
			panic(r)
		}
	}()
	panic("repanic value")
}

func printitf(msg string, itf interface{}) {
	switch itf := itf.(type) {
	case string:
		println(msg, itf)
	default:
		println(msg, itf)
	}
}

// Test recovering from runtime errors (bounds checks, type assertions, etc.)
func recoverRuntimeError() {
	recoverMustPanic("index", func() {
		s := make([]int, 5)
		_ = s[99]
	})
	recoverMustPanic("index from helper", func() {
		s := []byte{1}
		_ = readOutOfBounds(s)
	})
	recoverMustPanic("slice", func() {
		s := make([]int, 5)
		_ = s[3:99]
	})
	recoverMustPanic("type assert", func() {
		var x interface{} = 1
		_ = x.(string)
	})
	recoverEmptyInterfaceTypeAssert()
	recoverMustPanic("interface compare", func() {
		var x interface{} = []int{}
		_ = x == x
	})
	recoverMustPanic("map key", func() {
		panicMap[[]int{}] = 1
	})
	recoverMustPanic("map lookup key", func() {
		m := map[interface{}]int{}
		_ = m[[]int{}]
	})
	recoverMustPanic("map delete key", func() {
		m := map[interface{}]int{}
		delete(m, []int{})
	})
}

func recoverRuntimeErrorMessages() {
	recoverRuntimeErrorValue(func() {
		var pointer *int
		_ = *pointer
	})
	recoverRuntimeErrorValue(func() {
		zero := 0
		_ = 1 / zero
	})
	recoverRuntimeErrorValue(func() {
		var values [1]int
		index := 2
		_ = values[index]
	})
	recoverRuntimeErrorValue(func() {
		var values [1]int
		index := 2
		_ = values[:index]
	})
	recoverRuntimeErrorValue(func() {
		values := make([]int, 1)
		_ = (*[2]int)(values)
	})
	recoverRuntimeErrorValue(func() {
		length := 1
		_ = unsafe.Slice((*int)(nil), length)
	})
	recoverRuntimeErrorValue(func() {
		shift := -1
		_ = 1 << shift
	})
	recoverRuntimeErrorValue(func() {
		var left interface{} = []int{1}
		var right interface{} = []int{1}
		_ = left == right
	})
}

//go:noinline
func readOutOfBounds(s []byte) byte {
	return s[2]
}

func recoverEmptyInterfaceTypeAssert() {
	defer func() {
		r := recover()
		if r != nil {
			println("  failed empty interface type assert")
		} else {
			println("  recovered: empty interface type assert")
		}
	}()
	var intf interface{} = 3
	typed := intf.(interface{})
	useEmptyInterface(typed)
}

func useEmptyInterface(typed interface{}) {
	if typed.(int) != 3 {
		println("  failed empty interface value")
	}
}

func recoverMustPanic(name string, f func()) {
	defer func() {
		r := recover()
		if r != nil {
			println("  recovered:", name)
		} else {
			println("  failed to recover:", name)
		}
	}()
	f()
}

func recoverRuntimeErrorValue(f func()) {
	defer func() {
		r := recover()
		err, ok := r.(runtime.Error)
		if ok {
			println("  recovered runtime error:", err.Error())
		} else {
			println("  failed runtime error:", r)
		}
	}()
	f()
}

// Test recovering from nil map assignment and closed channel send.
func recoverNilMapAndChan() {
	recoverMustPanic("nil map", func() {
		var m map[string]int
		m["x"] = 1
	})
	recoverRuntimeErrorValue(func() {
		var m map[string]int
		m["x"] = 1
	})
	recoverMustPanic("closed chan", func() {
		ch := make(chan int)
		close(ch)
		ch <- 1
	})
	recoverMustPanic("closed chan select", func() {
		ch := make(chan int)
		close(ch)
		select {
		case ch <- 1:
		default:
		}
	})
	func() {
		defer func() { println("  recovered closed chan blocking select:", recover() != nil) }()
		ch := make(chan int, 1)
		block := make(chan int)
		close(ch)
		select {
		case ch <- 1:
		case <-block:
		}
	}()
	func() {
		other := make(chan int, 1)
		block := make(chan int)
		select {
		case other <- 1:
		case <-block:
		}
		println("  select after recover ok")
	}()
	recoverMustPanic("close nil chan", func() {
		var ch chan int
		close(ch)
	})
	for _, size := range []int{0, 1} {
		for mode := 0; mode < 6; mode++ {
			testClosedSend(size, mode)
		}
	}
	println("  closed send recovery: ok")
}

func testClosedSend(size, mode int) {
	ch := make(chan int, size)
	if size != 0 {
		ch <- 7
	}
	other := make(chan int, 1)
	send := func() {
		defer func() {
			err, ok := recover().(error)
			if !ok || err.Error() != "send on closed channel" {
				panic("unexpected closed send panic")
			}
		}()
		switch mode {
		case 0, 4:
			ch <- 1
		case 1:
			select {
			case ch <- 1:
			default:
				panic("closed send chose default")
			}
		case 2, 5:
			select {
			case ch <- 1:
			case <-other:
				panic("closed send chose blocked receive")
			}
		case 3:
			select {
			case ch <- 1:
			case ch <- 2:
			case <-other:
				panic("closed send chose blocked receive")
			default:
				panic("closed send chose default")
			}
		}
		panic("closed send did not panic")
	}
	if mode < 4 {
		close(ch)
		send()
	} else {
		started := make(chan struct{})
		done := make(chan struct{})
		go func() {
			close(started)
			send()
			close(done)
		}()
		<-started
		time.Sleep(time.Millisecond)
		close(ch)
		<-done
	}

	if size != 0 {
		if value := <-ch; value != 7 {
			panic("closed send changed buffered value")
		}
	}
	if value, ok := <-ch; value != 0 || ok {
		panic("closed send changed closed receive")
	}
	select {
	case other <- 2:
	case <-other:
		panic("blocked receive selected")
	}
	select {
	case value := <-other:
		if value != 2 {
			panic("incorrect send after recovery")
		}
	default:
		panic("send after recovery failed")
	}
	other <- 4
	if value := <-other; value != 4 {
		panic("incorrect receive after recovery")
	}
}

// Test recovering from hardware signals (SIGFPE, SIGSEGV).
func recoverSignals() {
	recoverMustPanic("divide by zero", func() {
		var x int
		println(1 / x)
	})
	recoverMustPanic("nil pointer dereference", func() {
		var p *int
		println(*p)
	})
}
