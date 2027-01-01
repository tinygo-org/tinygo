package runtime

import "unsafe"

// TimersFireConcurrently reports whether timer callbacks run concurrently with
// goroutines, so that Stop or Reset can run while a callback is in flight.
const TimersFireConcurrently = hasParallelism

// TimerBeginFiring does what the timer runner does when the channel timer t
// expires while a receiver waits. t is a *time.Timer or *time.Ticker.
func TimerBeginFiring(t unsafe.Pointer) uint32 {
	tim := &(*timeTimer)(t).timer
	timerChanBlock(tim)
	if !removeTimer(tim, false) {
		panic("timer not queued")
	}
	return tim.startFiring()
}

// TimerFinishFiring runs the callback of a timer from TimerBeginFiring, then
// releases the receiver.
func TimerFinishFiring(t unsafe.Pointer, gen uint32) {
	tim := &(*timeTimer)(t).timer
	tim.callback(tim, 0, gen)
	timerChanUnblock(tim)
}
