package main

import (
	"math"
	"time"
)

var timer = time.NewTimer(time.Millisecond)

func main() {
	// Test ticker.
	ticker := time.NewTicker(time.Millisecond * 500)
	println("waiting on ticker")
	go func() {
		time.Sleep(time.Millisecond * 150)
		println(" - after 150ms")
		time.Sleep(time.Millisecond * 200)
		println(" - after 200ms")
		time.Sleep(time.Millisecond * 300)
		println(" - after 300ms")
	}()
	<-ticker.C
	println("waited on ticker at 500ms")
	<-ticker.C
	println("waited on ticker at 1000ms")
	ticker.Stop()

	timer := time.NewTimer(time.Millisecond * 750)
	println("waiting on timer")
	go func() {
		time.Sleep(time.Millisecond * 200)
		println(" - after 200ms")
		time.Sleep(time.Millisecond * 400)
		println(" - after 400ms")
	}()
	<-timer.C
	println("waited on timer at 750ms")

	testTickerStop()
	testHugeTicker()
	testTimerStopReset()
	testLazyTimers()
	testHugeSleep()
}

func testTickerStop() {
	for i := 0; i < 10; i++ {
		ticker := time.NewTicker(time.Millisecond)
		<-ticker.C
		ticker.Stop()
		time.Sleep(5 * time.Millisecond)
		select {
		case <-ticker.C:
			panic("ticker fired after Stop")
		default:
		}
	}
}

func testTimerStopReset() {
	stopped := time.NewTimer(time.Millisecond)
	if len(stopped.C) != 0 || cap(stopped.C) != 0 {
		panic("timer channel was not synchronous")
	}
	time.Sleep(10 * time.Millisecond)
	if !stopped.Stop() {
		panic("Stop returned false for an unread fired timer")
	}
	select {
	case <-stopped.C:
		panic("Stop left a stale timer value")
	default:
	}
	if stopped.Stop() {
		panic("Stop returned true for a stopped timer")
	}

	reset := time.NewTimer(time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	if !reset.Reset(time.Hour) {
		panic("Reset returned false for an unread fired timer")
	}
	select {
	case <-reset.C:
		panic("Reset left a stale timer value")
	default:
	}
	reset.Reset(time.Millisecond)
	<-reset.C
	if reset.Reset(time.Millisecond) {
		panic("Reset returned true for a received timer")
	}
	<-reset.C
	if reset.Stop() {
		panic("Stop returned true for a received timer")
	}
}

func testHugeTicker() {
	ticker := time.NewTicker(math.MaxInt64)
	defer ticker.Stop()
	time.Sleep(10 * time.Millisecond)
	select {
	case <-ticker.C:
		panic("maximal-period ticker fired early")
	default:
	}
}

func testLazyTimers() {
	for i := 0; i < 100; i++ {
		select {
		case <-time.After(-time.Nanosecond):
		default:
			panic("expired timer was not ready")
		}
	}
	ticker := time.NewTicker(time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	select {
	case <-ticker.C:
	default:
		panic("expired ticker was not ready")
	}
	ticker.Stop()

	timer := time.NewTimer(time.Hour)
	started := make(chan struct{}, 2)
	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() {
			started <- struct{}{}
			<-timer.C
			done <- struct{}{}
		}()
	}
	<-started
	<-started
	timer.Reset(time.Millisecond)
	<-done
	timer.Reset(time.Millisecond)
	<-done
}

func testHugeSleep() {
	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		close(started)
		time.Sleep(math.MaxInt64)
		close(done)
	}()
	<-started
	time.Sleep(10 * time.Millisecond)
	select {
	case <-done:
		panic("maximal-duration sleep woke early")
	default:
	}
}
