package main

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

var wg sync.WaitGroup

type intchan chan int

var (
	initValue   = 1
	initPointer *int
	initResult  int
	initDone    = make(chan bool)
)

func initSet(p **int) {
	**p = 2
	initDone <- true
}

// The goroutine changes initValue through initPointer before init reads it,
// so the read must not be done at compile time.
func init() {
	initPointer = &initValue
	go initSet(&initPointer)
	<-initDone
	initResult = initValue
}

func testMixedSelects() {
	for _, nonblocking := range []bool{false, true} {
		received := false
		in := make(chan int, 1)
		out := make(chan int, 1)
		for range 64 {
			in <- 42
			index, _, _ := selectMixedChannels([4]chan int{in, out}, nonblocking)
			received = received || index == 0
			if index == 1 {
				<-in
				<-out
			}
		}
		if !received {
			panic("mixed select always preferred the ready send")
		}
	}

	for _, nonblocking := range []bool{false, true} {
		for ready := -1; ready < 4; ready++ {
			if ready < 0 && !nonblocking {
				continue
			}
			var channels [4]chan int
			if ready >= 0 {
				channels[ready] = make(chan int, 1)
				if ready%2 == 0 {
					channels[ready] <- 42
				}
			}
			index, value, ok := selectMixedChannels(channels, nonblocking)
			if index != ready {
				panic("mixed select case index")
			}
			if ready >= 0 && ready%2 == 0 && (value != 42 || !ok) {
				panic("mixed select receive value")
			}
			if ready >= 0 && ready%2 != 0 && <-channels[ready] != 42 {
				panic("mixed select send value")
			}
		}
	}

	var order []int
	channel := func(index int) chan int {
		order = append(order, index)
		return nil
	}
	value := func(index int) int {
		order = append(order, index)
		return 42
	}
	select {
	case <-channel(1):
	case channel(2) <- value(3):
	case <-channel(4):
	default:
	}
	if len(order) != 4 || order[0] != 1 || order[1] != 2 || order[2] != 3 || order[3] != 4 {
		panic("mixed select evaluation order")
	}
}

// Cases 0 and 1 are ready. Trying the cases in order from a random start would
// still pick case 0 three times out of four.
func testSelectFairness() {
	recv, send, never := make(chan int, 1), make(chan int, 1), make(chan int)
	var counts [4]int
	for range 1000 {
		select {
		case recv <- 42:
		default:
		}
		select {
		case <-send:
		default:
		}
		select {
		case <-recv:
			counts[0]++
		case send <- 42:
			counts[1]++
		case <-never:
			counts[2]++
		case never <- 42:
			counts[3]++
		}
	}
	if counts[0] < 400 || counts[1] < 400 {
		panic("select did not pick its ready cases evenly")
	}
}

func selectMixedChannels(channels [4]chan int, nonblocking bool) (int, int, bool) {
	if nonblocking {
		select {
		case value, ok := <-channels[0]:
			return 0, value, ok
		case channels[1] <- 42:
			return 1, 0, false
		case value, ok := <-channels[2]:
			return 2, value, ok
		case channels[3] <- 42:
			return 3, 0, false
		default:
			return -1, 0, false
		}
	}
	select {
	case value, ok := <-channels[0]:
		return 0, value, ok
	case channels[1] <- 42:
		return 1, 0, false
	case value, ok := <-channels[2]:
		return 2, value, ok
	case channels[3] <- 42:
		return 3, 0, false
	}
}

func main() {
	testMixedSelects()
	testSelectFairness()
	println("value set by goroutine in init:", initResult)

	ch := make(chan int, 2)
	ch <- 1
	println("len, cap of channel:", len(ch), cap(ch), ch == nil)

	ch = make(chan int)
	println("len, cap of channel:", len(ch), cap(ch), ch == nil)

	wg.Add(1)
	go sender(ch)

	n, ok := <-ch
	println("recv from open channel:", n, ok)

	for n := range ch {
		println("received num:", n)
	}

	wg.Wait()
	n, ok = <-ch
	println("recv from closed channel:", n, ok)

	// Test various channel size types.
	_ = make(chan int, int8(2))
	_ = make(chan int, int16(2))
	_ = make(chan int, int32(2))
	_ = make(chan int, int64(2))
	_ = make(chan int, uint8(2))
	_ = make(chan int, uint16(2))
	_ = make(chan int, uint32(2))
	_ = make(chan int, uint64(2))

	// Zero-size elements allow the largest buffer size the channel can store.
	maxSize := int(^uintptr(0) >> 1)
	println("cap of chan struct{} is max size:", cap(make(chan struct{}, maxSize)) == maxSize)

	// Test that named channels don't crash the compiler.
	named := make(intchan, 1)
	named <- 3
	<-named
	select {
	case <-named:
	default:
	}

	// Test bigger values
	ch2 := make(chan complex128)
	wg.Add(1)
	go sendComplex(ch2)
	println("complex128:", <-ch2)
	wg.Wait()

	// Test multi-sender.
	ch = make(chan int)
	wg.Add(3)
	go fastsender(ch, 10)
	go fastsender(ch, 23)
	go fastsender(ch, 40)
	slowreceiver(ch)
	wg.Wait()

	// Test multi-receiver.
	ch = make(chan int)
	wg.Add(3)
	var result atomic.Uint32
	go fastreceiveradd(ch, &result)
	go fastreceiveradd(ch, &result)
	go fastreceiveradd(ch, &result)
	slowsender(ch)
	wg.Wait()
	println("sum of sums:", result.Load())

	// Test iterator style channel.
	ch = make(chan int)
	wg.Add(1)
	go iterator(ch, 100)
	sum := 0
	for i := range ch {
		sum += i
	}
	wg.Wait()
	println("sum(100):", sum)

	// Test simple selects.
	wg.Add(1)
	go selectDeadlock()
	wg.Wait()

	wg.Add(1)
	go selectNoOp()
	wg.Wait()

	// Test select with a single send operation (transformed into chan send).
	ch = make(chan int)
	wg.Add(1)
	go fastreceiver(ch)
	select {
	case ch <- 5:
	}
	close(ch)
	wg.Wait()
	println("did send one")

	// Test select with a single recv operation (transformed into chan recv).
	select {
	case n := <-ch:
		println("select one n:", n)
	}

	// Test select recv with channel that has one entry.
	ch = make(chan int)
	wg.Add(1)
	go func(ch chan int) {
		runtime.Gosched()
		ch <- 55
		wg.Done()
	}(ch)
	select {
	case make(chan int) <- 3:
		println("unreachable")
	case <-(chan int)(nil):
		println("unreachable")
	case n := <-ch:
		println("select n from chan:", n)
	case n := <-make(chan int):
		println("unreachable:", n)
	}
	wg.Wait()

	// Test select recv with closed channel.
	close(ch)
	select {
	case make(chan int) <- 3:
		println("unreachable")
	case n := <-ch:
		println("select n from closed chan:", n)
	case n := <-make(chan int):
		println("unreachable:", n)
	}

	// Test select send.
	ch = make(chan int)
	wg.Add(1)
	go fastreceiver(ch)
	select {
	case ch <- 235:
		println("select send")
	case n := <-make(chan int):
		println("unreachable:", n)
	}
	close(ch)
	wg.Wait()

	// test non-concurrent buffered channels
	ch = make(chan int, 2)
	ch <- 1
	ch <- 2
	println("non-concurrent channel receive:", <-ch)
	println("non-concurrent channel receive:", <-ch)

	// test closing channels with buffered data
	ch <- 3
	ch <- 4
	close(ch)
	println("closed buffered channel receive:", <-ch)
	println("closed buffered channel receive:", <-ch)
	println("closed buffered channel receive:", <-ch)

	// test using buffered channels as regular channels with special properties
	wg.Add(6)
	ch = make(chan int, 2)
	go send(ch)
	go send(ch)
	go send(ch)
	go send(ch)
	go receive(ch)
	go receive(ch)
	wg.Wait()
	close(ch)
	var count int
	for range ch {
		count++
	}
	println("hybrid buffered channel receive:", count)

	// test blocking selects
	ch = make(chan int)
	sch1 := make(chan int)
	sch2 := make(chan int)
	sch3 := make(chan int)
	wg.Add(3)
	go func() {
		defer wg.Done()
		time.Sleep(time.Millisecond)
		sch1 <- 1
	}()
	go func() {
		defer wg.Done()
		time.Sleep(time.Millisecond)
		sch2 <- 2
	}()
	go func() {
		defer wg.Done()
		// merge sch2 and sch3 into ch
		for i := 0; i < 2; i++ {
			var v int
			select {
			case v = <-sch1:
			case v = <-sch2:
			}
			select {
			case sch3 <- v:
				panic("sent to unused channel")
			case ch <- v:
			}
		}
	}()
	sum = 0
	for i := 0; i < 2; i++ {
		select {
		case sch3 <- sum:
			panic("sent to unused channel")
		case v := <-ch:
			sum += v
		}
	}
	wg.Wait()
	println("blocking select sum:", sum)
}

func send(ch chan<- int) {
	ch <- 1
	wg.Done()
}

func receive(ch <-chan int) {
	<-ch
	wg.Done()
}

func sender(ch chan int) {
	for i := 1; i <= 8; i++ {
		ch <- i
	}
	close(ch)
	wg.Done()
}

func sendComplex(ch chan complex128) {
	ch <- 7 + 10.5i
	wg.Done()
}

func fastsender(ch chan int, n int) {
	ch <- n
	ch <- n + 1
	wg.Done()
}

func slowreceiver(ch chan int) {
	sum := 0
	for i := 0; i < 6; i++ {
		sum += <-ch
		time.Sleep(time.Microsecond)
	}
	println("sum of n:", sum)
}

func slowsender(ch chan int) {
	for n := 0; n < 6; n++ {
		time.Sleep(time.Microsecond)
		ch <- 12 + n
	}
}

func fastreceiver(ch chan int) {
	sum := 0
	for i := 0; i < 2; i++ {
		n := <-ch
		sum += n
	}
	println("sum:", sum)
	wg.Done()
}

func fastreceiveradd(ch chan int, result *atomic.Uint32) {
	sum := 0
	for i := 0; i < 2; i++ {
		n := <-ch
		sum += n
	}
	result.Add(uint32(sum))
	wg.Done()
}

func iterator(ch chan int, top int) {
	for i := 0; i < top; i++ {
		ch <- i
	}
	close(ch)
	wg.Done()
}

func selectDeadlock() {
	println("deadlocking")
	wg.Done()
	select {}
	println("unreachable")
}

func selectNoOp() {
	println("select no-op")
	select {
	default:
	}
	println("after no-op")
	wg.Done()
}
