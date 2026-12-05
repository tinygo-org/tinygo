package runtime

import (
	"internal/task"
	"sync/atomic"
	"unsafe"
)

const semTabSize = 16

var semtable [semTabSize]semaRoot

type semaRoot struct {
	lock  task.PMutex
	head  *task.Task
	tail  *task.Task
	nwait atomic.Uint32
}

func semroot(sema *uint32) *semaRoot {
	return &semtable[(uintptr(unsafe.Pointer(sema))>>2)%semTabSize]
}

func canSemacquire(sema *uint32) bool {
	for {
		v := atomic.LoadUint32(sema)
		if v == 0 {
			return false
		}
		if atomic.CompareAndSwapUint32(sema, v, v-1) {
			return true
		}
	}
}

func (r *semaRoot) enqueue(t *task.Task) {
	t.Next = nil
	if r.tail == nil {
		r.head = t
	} else {
		r.tail.Next = t
	}
	r.tail = t
}

func (r *semaRoot) dequeue(sema *uint32) *task.Task {
	var prev *task.Task
	for t := r.head; t != nil; t = t.Next {
		if t.Data == uint64(uintptr(unsafe.Pointer(sema))) {
			if prev == nil {
				r.head = t.Next
			} else {
				prev.Next = t.Next
			}
			if t.Next == nil {
				r.tail = prev
			}
			t.Next = nil
			return t
		}
		prev = t
	}
	return nil
}

//go:noheap
//go:linkname semacquire internal/poll.runtime_Semacquire
func semacquire(sema *uint32) {
	if canSemacquire(sema) {
		return
	}
	if !hasScheduler && !hasParallelism {
		deadlock()
		return
	}
	root := semroot(sema)
	t := task.Current()
	t.Data = uint64(uintptr(unsafe.Pointer(sema)))
	for {
		root.lock.Lock()
		root.nwait.Add(1)
		if canSemacquire(sema) {
			root.nwait.Add(^uint32(0))
			root.lock.Unlock()
			return
		}
		root.enqueue(t)
		root.lock.Unlock()
		task.Pause()
		if canSemacquire(sema) {
			return
		}
	}
}

//go:linkname semrelease internal/poll.runtime_Semrelease
func semrelease(sema *uint32) {
	atomic.AddUint32(sema, 1)
	if !hasScheduler && !hasParallelism {
		return
	}
	root := semroot(sema)
	if root.nwait.Load() == 0 {
		return
	}
	root.lock.Lock()
	if root.nwait.Load() == 0 {
		root.lock.Unlock()
		return
	}
	t := root.dequeue(sema)
	if t != nil {
		root.nwait.Add(^uint32(0))
	}
	root.lock.Unlock()
	if t != nil {
		scheduleTask(t)
	}
}
