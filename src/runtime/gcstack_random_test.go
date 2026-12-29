//go:build !baremetal && (gc.boehm || gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

// Randomized goroutines park in many ways while holding heap objects. The result
// does not depend on scheduling.

type randomNode struct {
	id      int
	next    *randomNode
	payload [6]int
}

//go:noinline
func newRandomNode(id int, next *randomNode) *randomNode {
	n := &randomNode{id: id, next: next}
	for i := range n.payload {
		n.payload[i] = id*7 + i
	}
	return n
}

func (n *randomNode) verify(what string) int {
	sum := 0
	for ; n != nil; n = n.next {
		for i, v := range n.payload {
			if v != n.id*7+i {
				panic(what + ": corrupted node")
			}
		}
		sum += n.id
	}
	return sum
}

type randomSource uint32

func (r *randomSource) next() int {
	x := uint32(*r)
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*r = randomSource(x)
	return int(x >> 1)
}

var (
	randomMu       sync.Mutex
	randomCritical int
	randomMail     = make(chan *randomNode, 8)
)

// randomDeepPark keeps a node in every frame and parks at the bottom.
//
//go:noinline
func randomDeepPark(depth int, r *randomSource) int {
	n := newRandomNode(depth+500, nil)
	switch {
	case depth > 0:
		randomDeepPark(depth-1, r)
	case r.next()%2 == 0:
		runtime.Gosched()
		collect()
	default:
		time.Sleep(50 * time.Microsecond)
		collect()
	}
	return n.verify("deep frame")
}

//go:noinline
func randomPanicRecover(depth int, keep *randomNode) {
	defer func() {
		recover()
		keep.verify("panic keep")
	}()
	randomPanicDown(depth, keep)
}

//go:noinline
func randomPanicDown(depth int, keep *randomNode) {
	local := newRandomNode(depth+900, keep)
	if depth == 0 {
		collect()
		panic("diff")
	}
	randomPanicDown(depth-1, keep)
	local.verify("panic frame")
}

func randomWorker(seed int, wg *sync.WaitGroup, total *int, tmu *sync.Mutex) {
	defer wg.Done()
	r := randomSource(uint32(seed)*2654435761 + 1)
	var list *randomNode
	for i := 0; i < 1+r.next()%5; i++ {
		list = newRandomNode(seed*100+i, list)
	}
	checksum := list.verify("initial")
	criticals := 0

	for step := 0; step < 24; step++ {
		switch r.next() % 9 {
		case 0:
			runtime.Gosched()
		case 1:
			time.Sleep(time.Duration(1+r.next()%3) * 100 * time.Microsecond)
		case 2:
			collect()
		case 3:
			randomDeepPark(r.next()%12, &r)
		case 4:
			randomPanicRecover(1+r.next()%5, list)
		case 5:
			select {
			case m := <-randomMail:
				m.verify("mail")
				runtime.Gosched()
				collect()
				m.verify("mail after park")
			default:
				select {
				case randomMail <- newRandomNode(seed*100+50+step, nil):
				default:
				}
			}
		case 6:
			randomMu.Lock()
			randomCritical++
			criticals++
			runtime.Gosched()
			randomMu.Unlock()
		case 7:
			select {
			case m := <-randomMail:
				m.verify("mail select")
			case <-time.After(200 * time.Microsecond):
			}
		case 8:
			churn()
		}
		if list.verify("step") != checksum {
			panic("list changed")
		}
	}

	tmu.Lock()
	*total += checksum + criticals
	tmu.Unlock()
}

func TestGCStackRandom(t *testing.T) {
	// The wanted values are the results with -gc=leaking.
	const workers, wantTotal, wantCritical = 60, 429877, 162
	randomCritical = 0
	var wg sync.WaitGroup
	var tmu sync.Mutex
	total := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go randomWorker(i+1, &wg, &total, &tmu)
	}
	wg.Wait()
	for len(randomMail) > 0 {
		<-randomMail
	}
	if total != wantTotal {
		t.Errorf("checksum = %d, want %d", total, wantTotal)
	}
	if randomCritical != wantCritical {
		t.Errorf("critical sections = %d, want %d", randomCritical, wantCritical)
	}
}
