package sync

// Stubs for upstream runtime-internal sync test helpers. Tests that rely on
// these are skipped in tools/stdlibtest/rules.go.
func Runtime_Semacquire(*uint32) {
	panic("sync.Runtime_Semacquire is gc-specific")
}

func Runtime_Semrelease(*uint32, bool, int) {
	panic("sync.Runtime_Semrelease is gc-specific")
}

// Stubs for the upstream Counter internals. TinyGo's Counter has no stripes.
var AllocCounters func(size int) func(yield func(*uint64) bool)

type Stripe struct{}

var NewStripe func() *Stripe

func Runtime_procPin() int { panic("sync.Runtime_procPin is gc-specific") }
func Runtime_procUnpin()   { panic("sync.Runtime_procUnpin is gc-specific") }

func (s *Stripe) Get(pID int) *uint64 { panic("sync.Stripe is gc-specific") }
func (s *Stripe) Cap() int            { panic("sync.Stripe is gc-specific") }
func (s *Stripe) Grow()               { panic("sync.Stripe is gc-specific") }
func (s *Stripe) Block() []*uint64    { panic("sync.Stripe is gc-specific") }

const CacheLineSize = 64
