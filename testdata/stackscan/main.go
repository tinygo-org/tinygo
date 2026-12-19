package main

// Goroutine stacks of the tasks and cores schedulers: the GC must keep what the
// live part of a paused stack references, and with the precise GC it must not
// keep what only dead frames below it reference.

import (
	"runtime"
	"weak"
)

const (
	numTasks = 4
	depth    = 32 // frames of the deep call
	deadObjs = 16 // the deepest frames that allocate
)

type obj struct {
	id   int
	data [8]int
}

var (
	argWeak  [numTasks]weak.Pointer[obj]
	liveWeak [numTasks]weak.Pointer[obj]
	deadWeak [numTasks + 1][deadObjs]weak.Pointer[obj]

	ready = make(chan int)
	wake  = make(chan struct{})
	done  = make(chan bool)
)

func main() {
	// Start the tasks, then collect before they get to run: the argument is
	// only referenced from the initial registers on their new stacks.
	start := make(chan struct{})
	for i := 0; i < numTasks; i++ {
		arg := &obj{id: i}
		argWeak[i] = weak.Make(arg)
		go worker(arg, start)
	}
	collect()
	for i := 0; i < numTasks; i++ {
		if argWeak[i].Value() == nil {
			panic("lost a goroutine argument")
		}
	}
	println("args: ok")
	close(start)

	// Wait until every task returned from its deep call and is parked.
	for i := 0; i < numTasks; i++ {
		<-ready
	}
	collect()
	for i := 0; i < numTasks; i++ {
		if liveWeak[i].Value() == nil {
			panic("lost an object referenced by a parked goroutine")
		}
	}
	println("live frames: ok")

	retained := 0
	for i := 0; i < numTasks; i++ {
		retained += retainedDead(i)
	}
	checkDeadFrames(retained, numTasks)
	println("dead frames: ok")

	// The goroutine that runs the GC must not keep its own dead frames either.
	if deep(numTasks, depth) == 0 {
		panic("unreachable")
	}
	collect()
	checkDeadFrames(retainedDead(numTasks), 1)
	println("own dead frames: ok")

	// Resume the tasks: they check their objects themselves.
	close(wake)
	for i := 0; i < numTasks; i++ {
		if !<-done {
			panic("corrupted object in a resumed goroutine")
		}
	}
	println("resumed: ok")
}

func retainedDead(id int) int {
	n := 0
	for j := 0; j < deadObjs; j++ {
		if deadWeak[id][j].Value() != nil {
			n++
		}
	}
	return n
}

func collect() {
	for i := 0; i < 3; i++ {
		runtime.GC()
	}
}

func worker(arg *obj, start chan struct{}) {
	<-start
	id := arg.id
	if deep(id, depth) == 0 {
		panic("unreachable")
	}
	park(id, arg)
}

// deep allocates in its deepest frames and keeps each object live across the
// next call, so its pointer is stored in that frame. After it returns, these
// words are stale and lie below the stack pointer of the parked goroutine.
// The padding frame keeps them well below the frames of park.
//
//go:noinline
func deep(id, n int) int {
	if n == 0 {
		return 1
	}
	if n == deadObjs+1 {
		return padded(id, n-1) + 1
	}
	if n > deadObjs {
		return deep(id, n-1) + 1
	}
	o := &obj{id: id*1000 + n}
	deadWeak[id][n-1] = weak.Make(o)
	r := deep(id, n-1)
	return r + o.id&1 + 1
}

var padSink int

//go:noinline
func padded(id, n int) int {
	var buf [64]int
	for i := range buf {
		buf[i] = n + i
	}
	padSink += buf[n&63]
	return deep(id, n) + buf[0] - n
}

// park blocks with an object that only its own frame references.
//
//go:noinline
func park(id int, arg *obj) {
	live := &obj{id: id + 100}
	for i := range live.data {
		live.data[i] = id*10 + i
	}
	liveWeak[id] = weak.Make(live)
	ready <- id
	<-wake
	ok := live.id == id+100 && arg.id == id
	for i := range live.data {
		ok = ok && live.data[i] == id*10+i
	}
	done <- ok
}
