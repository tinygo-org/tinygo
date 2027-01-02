//go:build gc.leaking

package runtime

import "testing"

// TestGCLeakingCaps checks that leakingCapsAvailable agrees with the regions:
// caps 0 must be served, and any other caps only by a matching region.
func TestGCLeakingCaps(t *testing.T) {
	for _, caps := range []uint32{heapCapDMA, heapCapRetained, heapCapFast, heapCapExternal} {
		want := heapCapsMatch(heapCapGeneral|primaryHeapCaps, caps)
		for i := range leakingRegions {
			if heapCapsMatch(leakingRegions[i].caps, caps) {
				want = true
			}
		}
		if got := leakingCapsAvailable(caps); got != want {
			t.Errorf("leakingCapsAvailable(%#x) is %v, want %v", caps, got, want)
		}
	}
	if !leakingCapsAvailable(0) {
		t.Error("caps 0 rejected")
	}
}
