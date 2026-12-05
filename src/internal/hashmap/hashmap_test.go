package hashmap_test

import (
	"maps"
	"math"
	"math/rand"
	"strconv"
	"testing"
	"unsafe"
)

func checkClone[K comparable, V comparable](t *testing.T, m map[K]V) {
	t.Helper()
	want := make(map[K]V, len(m))
	for k, v := range m {
		want[k] = v
	}
	c := maps.Clone(m)
	if len(c) != len(want) {
		t.Fatalf("len(clone) = %d, want %d", len(c), len(want))
	}
	for k, v := range want {
		cv, ok := c[k]
		if !ok {
			t.Fatalf("clone missing key %v", k)
		}
		if cv != v {
			t.Fatalf("clone[%v] = %v, want %v", k, cv, v)
		}
	}
	for k := range c {
		delete(c, k)
	}
	if len(c) != 0 {
		t.Fatalf("len(clone) = %d after deleting all keys, want 0", len(c))
	}
	if len(m) != len(want) {
		t.Fatalf("len(original) = %d after deleting from clone, want %d", len(m), len(want))
	}
	for k, v := range want {
		mv, ok := m[k]
		if !ok {
			t.Fatalf("original missing key %v after deleting from clone", k)
		}
		if mv != v {
			t.Fatalf("original[%v] = %v after deleting from clone, want %v", k, mv, v)
		}
	}
}

func TestMapCloneSizes(t *testing.T) {
	for _, n := range []int{0, 1, 7, 8, 9, 63, 64, 65, 1000, 10000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			m := make(map[int]int)
			for i := range n {
				m[i] = i * 3
			}
			checkClone(t, m)
		})
	}
}

func TestMapCloneAfterDelete(t *testing.T) {
	for _, n := range []int{8, 9, 64, 1000, 10000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			m := make(map[int]int)
			for i := range n {
				m[i] = i
			}
			for i := 0; i < n; i += 3 {
				delete(m, i)
			}
			checkClone(t, m)
		})
	}
}

func TestMapCloneSizeHint(t *testing.T) {
	// A large size hint with few entries leaves most buckets empty.
	m := make(map[int]int, 4096)
	for i := range 5 {
		m[i*1000] = i
	}
	checkClone(t, m)
}

func TestMapCloneStrings(t *testing.T) {
	m := make(map[string]string)
	for i := range 5000 {
		m["key"+strconv.Itoa(i)] = strconv.Itoa(i)
	}
	checkClone(t, m)
}

func TestMapCloneInterfaceKeys(t *testing.T) {
	m := make(map[any]int)
	for i := range 500 {
		m[i] = i
		m[strconv.Itoa(i)] = i
	}
	checkClone(t, m)
}

// bigValue is larger than hashmapMaxKeySize and hashmapMaxValueSize so keys
// and values are stored out of line.
type bigValue struct {
	a [40]int64
}

func TestMapCloneIndirect(t *testing.T) {
	m := make(map[bigValue]bigValue)
	for i := range 300 {
		var k, v bigValue
		k.a[0], k.a[39] = int64(i), int64(-i)
		v.a[5] = int64(i * 7)
		m[k] = v
	}
	checkClone(t, m)

	c := maps.Clone(m)
	for k, v := range c {
		v.a[5] = -1
		c[k] = v
	}
	if len(m) != 300 {
		t.Fatalf("len(original) = %d after writing to clone, want 300", len(m))
	}
	for i := range 300 {
		var k, want bigValue
		k.a[0], k.a[39] = int64(i), int64(-i)
		want.a[5] = int64(i * 7)
		v, ok := m[k]
		if !ok {
			t.Fatalf("original missing key %d after writing to clone", i)
		}
		if v != want {
			t.Fatalf("original[%d] = %v after writing to clone, want %v", i, v, want)
		}
	}
}

func TestMapCloneNaN(t *testing.T) {
	m := make(map[float64]int)
	for i := range 20 {
		m[math.NaN()] = i
		m[float64(i)] = i
	}
	c := maps.Clone(m)
	if len(c) != len(m) {
		t.Fatalf("len(clone) = %d, want %d", len(c), len(m))
	}
	nan := 0
	for k := range c {
		if k != k {
			nan++
		}
	}
	if nan != 20 {
		t.Fatalf("clone has %d NaN keys, want 20", nan)
	}
}

func TestMapCloneNil(t *testing.T) {
	var m map[int]int
	if c := maps.Clone(m); c != nil {
		t.Fatalf("maps.Clone(nil) = %v, want nil", c)
	}
}

func TestMapCloneGrow(t *testing.T) {
	// Inserting into a clone must grow it independently of the original.
	m := make(map[int]int)
	for i := range 100 {
		m[i] = i
	}
	c := maps.Clone(m)
	for i := 100; i < 10000; i++ {
		c[i] = i
	}
	if len(c) != 10000 {
		t.Fatalf("len(clone) = %d after growing clone, want 10000", len(c))
	}
	for i := range 10000 {
		v, ok := c[i]
		if !ok {
			t.Fatalf("clone missing key %d after growing clone", i)
		}
		if v != i {
			t.Fatalf("clone[%d] = %d after growing clone, want %d", i, v, i)
		}
	}
	if len(m) != 100 {
		t.Fatalf("len(original) = %d after growing clone, want 100", len(m))
	}
	for i := range 100 {
		v, ok := m[i]
		if !ok {
			t.Fatalf("original missing key %d after growing clone", i)
		}
		if v != i {
			t.Fatalf("original[%d] = %d after growing clone, want %d", i, v, i)
		}
	}
	checkClone(t, c)
}

var clonedMap map[int]int

func TestMapCloneAllocs(t *testing.T) {
	m := map[int]int{1: 1, 2: 2, 3: 3, 4: 4}
	allocs := testing.AllocsPerRun(100, func() {
		clonedMap = maps.Clone(m)
	})
	if allocs != 2 {
		t.Errorf("got %v allocations for maps.Clone, want 2", allocs)
	}
}

func TestMapGrow(t *testing.T) {
	m := make(map[int]int, 0)
	if got := bucketBits(m); got != 0 {
		t.Fatalf("initial MapBucketBits(m) = %d, want 0", got)
	}
	for _, tc := range []struct {
		n    int
		want uint8
	}{
		{0, 0},
		{5, 0},
		{6, 1},
		{100, 5},
		{10, 5},
		{math.MaxInt, 5},
	} {
		mapsGrow(m, tc.n)
		if got := bucketBits(m); got != tc.want {
			t.Errorf("after MapsGrow(m, %d), MapBucketBits(m) = %d, want %d", tc.n, got, tc.want)
		}
	}

	m2 := make(map[int]int)
	for i := range 50 {
		m2[i] = i * 3
	}
	mapsGrow(m2, 150)
	if got := bucketBits(m2); got != 6 {
		t.Errorf("after MapsGrow(m2, 150), MapBucketBits(m2) = %d, want 6", got)
	}
	for i := 50; i < 200; i++ {
		m2[i] = i * 3
	}
	if got := bucketBits(m2); got != 6 {
		t.Errorf("after inserting 150 entries, MapBucketBits(m2) = %d, want 6", got)
	}
	mapsGrow(m2, math.MaxInt)
	if got := bucketBits(m2); got != 6 {
		t.Errorf("after MapsGrow(m2, math.MaxInt), MapBucketBits(m2) = %d, want 6", got)
	}
	if len(m2) != 200 {
		t.Errorf("len(m2) = %d, want 200", len(m2))
	}
	for i := range 200 {
		if got, ok := m2[i]; !ok || got != i*3 {
			t.Errorf("m2[%d] = (%d, %v), want (%d, true)", i, got, ok, i*3)
		}
	}
}

func TestMapGrowNil(t *testing.T) {
	var m map[int]int
	mapsGrow(m, 0)

	defer func() {
		if recover() == nil {
			t.Fatal("MapsGrow(nil, 1) did not panic")
		}
	}()
	mapsGrow(m, 1)
}

func TestMapGrowIndirect(t *testing.T) {
	m := make(map[bigValue]bigValue)
	for i := range 10 {
		var k, v bigValue
		k.a[0], k.a[39] = int64(i), int64(-i)
		v.a[5] = int64(i * 7)
		m[k] = v
	}
	mapsGrow(m, 100)
	if got := bucketBits(m); got != 5 {
		t.Fatalf("after MapsGrow(m, 100), MapBucketBits(m) = %d, want 5", got)
	}
	for i := range 10 {
		var k, want bigValue
		k.a[0], k.a[39] = int64(i), int64(-i)
		want.a[5] = int64(i * 7)
		if got, ok := m[k]; !ok || got != want {
			t.Fatalf("m[%d] = (%v, %v), want (%v, true)", i, got, ok, want)
		}
	}
}

func TestMapGrowNaN(t *testing.T) {
	m := make(map[float64]int)
	for i := range 10 {
		m[math.NaN()] = i
		m[float64(i)] = i * 2
	}
	mapsGrow(m, 100)
	if got := bucketBits(m); got != 5 {
		t.Fatalf("after MapsGrow(m, 100), MapBucketBits(m) = %d, want 5", got)
	}
	if len(m) != 20 {
		t.Fatalf("len(m) = %d, want 20", len(m))
	}
	nans := 0
	for k := range m {
		if k != k {
			nans++
		}
	}
	if nans != 10 {
		t.Fatalf("m has %d NaN keys, want 10", nans)
	}
	for i := range 10 {
		if got, ok := m[float64(i)]; !ok || got != i*2 {
			t.Fatalf("m[%d] = (%d, %v), want (%d, true)", i, got, ok, i*2)
		}
	}
}

type bigBlob [200]byte // large enough to be stored indirectly in a bucket

func sameMap[K, V comparable](t *testing.T, what string, got, want map[K]V) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: len %d, want %d", what, len(got), len(want))
	}
	n := 0
	for k, v := range want {
		gv, ok := got[k]
		if !ok {
			t.Fatalf("%s: missing key %v", what, k)
		}
		if gv != v {
			t.Fatalf("%s: key %v = %v, want %v", what, k, gv, v)
		}
	}
	for k, v := range got {
		n++
		if wv, ok := want[k]; !ok || wv != v {
			t.Fatalf("%s: unexpected entry %v=%v", what, k, v)
		}
	}
	if n != len(want) {
		t.Fatalf("%s: iterated %d entries, want %d", what, n, len(want))
	}
}

// mapModel tracks the expected contents of a map[int]int.
type mapModel struct {
	present [4096]bool
	val     [4096]int
	n       int
}

func (md *mapModel) set(k, v int) {
	if !md.present[k] {
		md.present[k] = true
		md.n++
	}
	md.val[k] = v
}

func (md *mapModel) del(k int) {
	if md.present[k] {
		md.present[k] = false
		md.n--
	}
}

func (md *mapModel) clear() { *md = mapModel{} }

func (md *mapModel) check(t *testing.T, what string, m map[int]int) {
	t.Helper()
	if len(m) != md.n {
		t.Fatalf("%s: len %d, want %d", what, len(m), md.n)
	}
	seen := 0
	for k, v := range m {
		seen++
		if k < 0 || k >= len(md.present) || !md.present[k] || md.val[k] != v {
			t.Fatalf("%s: unexpected entry %d=%d", what, k, v)
		}
	}
	if seen != md.n {
		t.Fatalf("%s: iterated %d entries, want %d", what, seen, md.n)
	}
	for k := range md.present {
		if md.present[k] {
			if v, ok := m[k]; !ok || v != md.val[k] {
				t.Fatalf("%s: key %d = %d,%v want %d", what, k, v, ok, md.val[k])
			}
		}
	}
}

// Insert enough keys during iteration to grow the map repeatedly while the
// iterator still holds the old buckets, cloning after every step.
func TestMapCloneDuringIterationGrow(t *testing.T) {
	m := map[int]int{}
	var md mapModel
	for i := 0; i < 4; i++ {
		m[i] = i
		md.set(i, i)
	}
	next := 100
	steps := 0
	for range m {
		if next < 2000 {
			for j := 0; j < 8; j++ {
				m[next] = next * 2
				md.set(next, next*2)
				next++
			}
		}
		c := maps.Clone(m)
		md.check(t, "clone", c)
		md.check(t, "orig", m)
		steps++
		if steps > 5000 {
			break
		}
	}
}

// Delete during iteration (some of it ahead of the iterator), cloning every step.
func TestMapCloneDuringIterationDelete(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	m := map[int]int{}
	var md mapModel
	for i := 0; i < 1000; i++ {
		m[i] = i + 1
		md.set(i, i+1)
	}
	for k := range m {
		for j := 0; j < 3; j++ {
			d := r.Intn(1000)
			delete(m, d)
			md.del(d)
		}
		delete(m, k)
		md.del(k)
		c := maps.Clone(m)
		md.check(t, "clone", c)
	}
}

// Clear the map mid-iteration (hits the count==0 early return on a second
// clear), clone, refill, and make sure stale buckets don't leak back.
func TestMapCloneAfterClearDuringIteration(t *testing.T) {
	m := map[int]int{}
	var md mapModel
	for i := 0; i < 500; i++ {
		m[i] = i
		md.set(i, i)
	}
	first := true
	for k := range m {
		if first {
			first = false
			clear(m)
			md.clear()
			clear(m) // empty, early return
			sameMap(t, "empty clone", maps.Clone(m), map[int]int{})
			for i := 10000 % 4096; i < 10000%4096+300; i++ {
				m[i] = -i
				md.set(i, -i)
			}
			md.check(t, "refilled clone", maps.Clone(m))
			continue
		}
		if k < 500 {
			t.Fatalf("iterator yielded cleared key %d", k)
		}
		md.check(t, "clone", maps.Clone(m))
	}
}

// Delete every entry one by one, then clear (count==0), and make sure the
// buckets are really empty by cloning and refilling.
func TestMapCloneEmptiedMap(t *testing.T) {
	m := map[int]*int{}
	for round := 0; round < 20; round++ {
		for i := 0; i < 200; i++ {
			v := i
			m[i] = &v
		}
		for i := 0; i < 200; i++ {
			delete(m, i)
		}
		clear(m)
		c := maps.Clone(m)
		if len(c) != 0 {
			t.Fatalf("clone of emptied map has %d entries", len(c))
		}
		for range c {
			t.Fatal("clone of emptied map yields entries")
		}
	}
}

// Two iterators; one causes growth while the other continues over old buckets.
// Entries present throughout must be seen exactly once with the current value.
func TestMapIteratorsAcrossGrowAndClone(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		r := rand.New(rand.NewSource(seed))
		m := map[int]int{}
		var md mapModel
		n := 1 + r.Intn(60)
		for i := 0; i < n; i++ {
			m[i] = i
			md.set(i, i)
		}
		stable := map[int]bool{}
		for i := 0; i < n; i++ {
			stable[i] = true
		}
		seen := map[int]int{}
		next := 1000
		for k, v := range m {
			seen[k]++
			if seen[k] > 1 {
				t.Fatalf("seed %d: key %d seen twice", seed, k)
			}
			if md.present[k] && md.val[k] != v {
				t.Fatalf("seed %d: key %d = %d, want %d", seed, k, v, md.val[k])
			}
			switch r.Intn(4) {
			case 0: // grow
				for range 1 + r.Intn(100) {
					m[next] = next
					md.set(next, next)
					next++
				}
			case 1: // overwrite
				d := r.Intn(n)
				m[d] = -d - 1
				md.set(d, -d-1)
			case 2: // delete something not yet seen or already seen
				d := r.Intn(n)
				delete(m, d)
				md.del(d)
				delete(stable, d)
				delete(seen, d)
			case 3: // nested iteration + clone
				c := maps.Clone(m)
				md.check(t, "clone", c)
				cnt := 0
				for range m {
					cnt++
				}
				if cnt != md.n {
					t.Fatalf("seed %d: nested iter %d, want %d", seed, cnt, md.n)
				}
			}
		}
		for k := range stable {
			if seen[k] != 1 {
				t.Fatalf("seed %d: stable key %d seen %d times", seed, k, seen[k])
			}
		}
		md.check(t, "final", m)
		md.check(t, "final clone", maps.Clone(m))
	}
}

// Random operation mix against the mapModel, cloning often and mutating the clone
// to check the clone doesn't share state with the original.
func TestMapCloneRandomOps(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	m := map[int]int{}
	var md mapModel
	for step := 0; step < 20000; step++ {
		switch op := r.Intn(100); {
		case op < 55:
			k := r.Intn(len(md.present))
			v := r.Int()
			m[k] = v
			md.set(k, v)
		case op < 85:
			k := r.Intn(len(md.present))
			delete(m, k)
			md.del(k)
		case op < 87:
			clear(m)
			md.clear()
		default:
			c := maps.Clone(m)
			md.check(t, "clone", c)
			// Mutating the clone must not affect m.
			for i := 0; i < 50; i++ {
				c[r.Intn(len(md.present))] = -1
			}
			clear(c)
			if step%200 == 0 {
				md.check(t, "orig after clone mutation", m)
			}
		}
	}
	md.check(t, "final", m)
}

// Growth of a clone: a clone is sized like the original and must grow on its
// own, and growing the original must not touch the clone.
func TestMapCloneThenGrowBoth(t *testing.T) {
	m := map[int]int{}
	var md mapModel
	for i := 0; i < 40; i++ {
		m[i] = i
		md.set(i, i)
	}
	c := maps.Clone(m)
	cd := md
	for i := 40; i < 3000; i++ {
		m[i%4096] = i
		md.set(i%4096, i)
		if i%3 == 0 {
			c[(i*7)%4096] = -i
			cd.set((i*7)%4096, -i)
		}
		if i%250 == 0 {
			md.check(t, "orig", m)
			cd.check(t, "clone", c)
			md.check(t, "clone of orig", maps.Clone(m))
			cd.check(t, "clone of clone", maps.Clone(c))
		}
	}
}

// Large keys and values are stored indirectly in buckets. Make sure a clone
// gets its own backing storage and that grow keeps them intact.
func TestMapCloneIndirectMixed(t *testing.T) {
	mk := func(i int) bigBlob {
		var b bigBlob
		for j := range b {
			b[j] = byte(i + j)
		}
		return b
	}
	m := map[bigBlob]bigBlob{}
	for i := 0; i < 300; i++ {
		m[mk(i)] = mk(i * 3)
	}
	c := maps.Clone(m)
	sameMap(t, "indirect clone", c, m)
	for i := 0; i < 300; i += 2 {
		m[mk(i)] = mk(-i) // overwrite in place
	}
	for i := 1; i < 300; i += 4 {
		delete(m, mk(i))
	}
	for i := 300; i < 900; i++ { // force growth
		m[mk(i)] = mk(i)
	}
	for i := 0; i < 300; i++ {
		if got := c[mk(i)]; got != mk(i*3) {
			t.Fatalf("clone entry %d changed after mutating original", i)
		}
	}
	sameMap(t, "indirect clone of mutated", maps.Clone(m), m)

	// Mixed: direct key, indirect value, and vice versa.
	m2 := map[int]bigBlob{}
	m3 := map[bigBlob]int{}
	for i := 0; i < 500; i++ {
		m2[i] = mk(i)
		m3[mk(i)] = i
		if i%7 == 0 {
			sameMap(t, "m2", maps.Clone(m2), m2)
			sameMap(t, "m3", maps.Clone(m3), m3)
		}
	}
	for range m2 {
		for j := 0; j < 5; j++ {
			m2[500+len(m2)] = mk(j)
		}
		sameMap(t, "m2 mid-iter", maps.Clone(m2), m2)
		if len(m2) > 3000 {
			break
		}
	}
}

// String keys use a different hash algorithm.
func TestMapCloneStringKeysDuringIteration(t *testing.T) {
	m := map[string]int{}
	keys := make([]string, 0, 2000)
	for i := 0; i < 2000; i++ {
		keys = append(keys, string(rune('a'+i%26))+string(rune('A'+i%17))+strconv.Itoa(i))
	}
	for i, k := range keys {
		m[k] = i
		if i%97 == 0 {
			sameMap(t, "string clone", maps.Clone(m), m)
		}
	}
	for _, k := range keys[:1000] {
		delete(m, k)
	}
	i := 0
	for range m {
		m[keys[i%len(keys)]+"x"] = i
		i++
		if i%50 == 0 {
			sameMap(t, "string clone mid-iter", maps.Clone(m), m)
		}
		if i > 3000 {
			break
		}
	}
}
func TestMapCloneZeroSized(t *testing.T) {
	m := map[int]struct{}{}
	for i := 0; i < 1000; i++ {
		m[i] = struct{}{}
		if i%111 == 0 {
			sameMap(t, "set clone", maps.Clone(m), m)
		}
	}
	e := map[struct{}]int{}
	e[struct{}{}] = 5
	sameMap(t, "zero key clone", maps.Clone(e), e)
}

// Cloning pointer-holding maps under allocation pressure, so a missing GC
// root in the copy would show up as corrupted contents.
func TestMapCloneGC(t *testing.T) {
	m := map[int]*[16]int{}
	for i := 0; i < 400; i++ {
		p := new([16]int)
		for j := range p {
			p[j] = i
		}
		m[i] = p
	}
	var keep []map[int]*[16]int
	for round := 0; round < 100; round++ {
		c := maps.Clone(m)
		keep = append(keep, c)
		if len(keep) > 5 {
			keep = keep[1:]
		}
		garbage := make([][]byte, 0, 64)
		for i := 0; i < 64; i++ {
			garbage = append(garbage, make([]byte, 1024))
		}
		_ = garbage
		for k, p := range c {
			for _, v := range p {
				if v != k {
					t.Fatalf("round %d: key %d has corrupted value %d", round, k, v)
				}
			}
		}
	}
}

func bucketBits[K comparable, V any, M ~map[K]V](m M) uint8 {
	return getBucketBits(*(*unsafe.Pointer)(unsafe.Pointer(&m)))
}

//go:linkname getBucketBits internal/hashmap.getBucketBits
func getBucketBits(m unsafe.Pointer) uint8

//go:linkname mapsGrow maps.grow
func mapsGrow(itf any, n int)
