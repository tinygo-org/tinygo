package sync

import (
	"internal/task"
	_ "unsafe"
)

// poolLocal is a list of pooled items with its own lock. Like the standard
// runtime it drops items after two collections, so a burst is not kept forever.
type poolLocal struct {
	lock   task.PMutex
	items  []interface{}
	victim []interface{}
	gcSeen uint32
}

//go:linkname runtime_poolGCCount runtime.poolGCCount
func runtime_poolGCCount() uint32

// age moves the items to the victim list after a collection and drops both
// after two. The caller holds p.lock.
func (p *poolLocal) age() {
	n := runtime_poolGCCount()
	if n == p.gcSeen {
		return
	}
	if n-p.gcSeen == 1 {
		p.victim = p.items
	} else {
		p.victim = nil
	}
	p.items = nil
	p.gcSeen = n
}

// get removes an item. The caller holds p.lock.
func (p *poolLocal) get() (interface{}, bool) {
	p.age()
	x, ok := pop(&p.items)
	if !ok {
		x, ok = pop(&p.victim)
	}
	return x, ok
}

func (p *poolLocal) put(x interface{}) {
	p.lock.Lock()
	p.push(x)
	p.lock.Unlock()
}

// push adds an item. The caller holds p.lock.
func (p *poolLocal) push(x interface{}) {
	p.age()
	if p.items == nil && poolFirstCap > 0 {
		p.items = make([]interface{}, 0, poolFirstCap)
	}
	p.items = append(p.items, x)
}

func pop(l *[]interface{}) (interface{}, bool) {
	s := *l
	if len(s) == 0 {
		return nil, false
	}
	x := s[len(s)-1]
	s[len(s)-1] = nil
	*l = s[:len(s)-1]
	return x, true
}
