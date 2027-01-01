package sync

import "internal/task"

// Cond is a condition variable.
type Cond struct {
	L Locker

	lock task.PMutex

	// Each Wait call takes the ticket wait and is woken once notify has passed
	// it. Both can wrap around.
	wait   uint32
	notify uint32

	// Paused tasks, oldest first. Task.Data holds the ticket.
	head, tail *task.Task
}

func NewCond(l Locker) *Cond {
	return &Cond{L: l}
}

func (c *Cond) Signal() {
	c.lock.Lock()
	if c.notify == c.wait {
		c.lock.Unlock()
		return
	}
	ticket := c.notify
	c.notify++

	// A waiter that is not in the list has yet to check its ticket.
	var prev *task.Task
	t := c.head
	for t != nil && t.DataUint32() != ticket {
		prev, t = t, t.Next
	}
	if t != nil {
		if prev == nil {
			c.head = t.Next
		} else {
			prev.Next = t.Next
		}
		if c.tail == t {
			c.tail = prev
		}
	}
	c.lock.Unlock()
	if t != nil {
		wakeCondWaiter(t)
	}
}

func (c *Cond) Broadcast() {
	c.lock.Lock()
	t := c.head
	c.head, c.tail = nil, nil
	c.notify = c.wait
	c.lock.Unlock()
	for t != nil {
		next := t.Next
		wakeCondWaiter(t)
		t = next
	}
}

func wakeCondWaiter(t *task.Task) {
	if t.SynctestBubble != nil && task.Current().SynctestBubble != t.SynctestBubble {
		runtimeFatal("semaphore wake of synctest goroutine from outside bubble")
	}
	t.Next = nil
	scheduleTask(t)
}

func (c *Cond) Wait() {
	c.lock.Lock()
	ticket := c.wait
	c.wait++
	c.lock.Unlock()

	// Unlock can block, so the task must not be in the list yet.
	c.L.Unlock()
	defer c.L.Lock()

	c.lock.Lock()
	if int32(ticket-c.notify) < 0 {
		// Already signaled.
		c.lock.Unlock()
		return
	}
	t := task.Current()
	t.SetDataUint32(ticket)
	t.Next = nil
	if c.tail == nil {
		c.head = t
	} else {
		c.tail.Next = t
	}
	c.tail = t
	if t.SynctestBubble != nil {
		synctestBlock(t)
	}
	c.lock.Unlock()
	task.Pause()
}

//go:linkname scheduleTask runtime.scheduleTask
func scheduleTask(*task.Task)
