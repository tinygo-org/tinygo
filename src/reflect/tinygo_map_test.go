package reflect_test

import (
	"maps"
	"math/rand"
	"reflect"
	"strconv"
	"testing"
)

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

// Mix reflect's map operations with clone, growth, and live iteration.
func TestMapWithClone(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	m := map[int]int{}
	var md mapModel
	rv := reflect.ValueOf(m)
	for i := 0; i < 20; i++ {
		rv.SetMapIndex(reflect.ValueOf(i), reflect.ValueOf(i))
		md.set(i, i)
	}

	// Grow through reflect while a reflect MapIter is live, cloning each step.
	it := rv.MapRange()
	next := 100
	seen := map[int]bool{}
	for it.Next() {
		k := int(it.Key().Int())
		if seen[k] {
			t.Fatalf("MapIter yielded %d twice", k)
		}
		seen[k] = true
		if md.present[k] && int(it.Value().Int()) != md.val[k] {
			t.Fatalf("MapIter key %d = %d, want %d", k, it.Value().Int(), md.val[k])
		}
		for j := 0; j < 6 && next < 3000; j++ {
			rv.SetMapIndex(reflect.ValueOf(next), reflect.ValueOf(-next))
			md.set(next, -next)
			next++
		}
		c := maps.Clone(m)
		md.check(t, "clone", c)
		cv := reflect.ValueOf(c)
		if cv.Len() != md.n {
			t.Fatalf("reflect Len %d, want %d", cv.Len(), md.n)
		}
	}
	for k := 0; k < 20; k++ {
		if !seen[k] {
			t.Fatalf("MapIter missed stable key %d", k)
		}
	}

	// MapKeys / MapIndex on a clone must match the live map.
	for step := 0; step < 200; step++ {
		switch r.Intn(3) {
		case 0:
			k := r.Intn(len(md.present))
			rv.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(step))
			md.set(k, step)
		case 1:
			k := r.Intn(len(md.present))
			rv.SetMapIndex(reflect.ValueOf(k), reflect.Value{}) // delete
			md.del(k)
		case 2:
			c := maps.Clone(m)
			cv := reflect.ValueOf(c)
			keys := cv.MapKeys()
			if len(keys) != md.n {
				t.Fatalf("MapKeys %d, want %d", len(keys), md.n)
			}
			for _, kv := range keys {
				k := int(kv.Int())
				got := cv.MapIndex(kv)
				if !md.present[k] || !got.IsValid() || int(got.Int()) != md.val[k] {
					t.Fatalf("MapIndex(%d) mismatch", k)
				}
				if ov := rv.MapIndex(kv); !ov.IsValid() || ov.Int() != got.Int() {
					t.Fatalf("clone and orig disagree on %d", k)
				}
			}
			// Delete via reflect on the clone must not touch the original.
			for i, kv := range keys {
				if i%2 == 0 {
					cv.SetMapIndex(kv, reflect.Value{})
				}
			}
			md.check(t, "orig after reflect delete on clone", m)
		}
		md.check(t, "orig", m)
	}

	// Clear via reflect, then clone and refill.
	rv.Clear()
	md.clear()
	md.check(t, "after reflect Clear", m)
	rv.Clear() // empty
	sameMap(t, "clone of cleared", maps.Clone(m), map[int]int{})
	for i := 0; i < 100; i++ {
		rv.SetMapIndex(reflect.ValueOf(i), reflect.ValueOf(i*i))
		md.set(i, i*i)
	}
	md.check(t, "refilled", maps.Clone(m))

	// reflect.MakeMap and cloning the result.
	mv := reflect.MakeMapWithSize(reflect.TypeFor[map[string]int](), 4)
	for i := 0; i < 500; i++ {
		mv.SetMapIndex(reflect.ValueOf(strconv.Itoa(i)), reflect.ValueOf(i))
	}
	sm := mv.Interface().(map[string]int)
	if len(sm) != 500 {
		t.Fatalf("MakeMap len %d", len(sm))
	}
	sameMap(t, "reflect-made clone", maps.Clone(sm), sm)

	// reflect.Value.SetIterKey/SetIterValue with grow in between.
	it2 := reflect.ValueOf(sm).MapRange()
	nk := reflect.New(reflect.TypeFor[string]()).Elem()
	nv := reflect.New(reflect.TypeFor[int]()).Elem()
	n := 0
	for it2.Next() {
		nk.SetIterKey(it2)
		nv.SetIterValue(it2)
		if sm[nk.String()] != int(nv.Int()) {
			t.Fatalf("SetIter key %q value %d, map has %d", nk.String(), nv.Int(), sm[nk.String()])
		}
		if n < 300 {
			sm["g"+strconv.Itoa(n)] = n
			sameMap(t, "clone mid reflect iter", maps.Clone(sm), sm)
		}
		n++
	}
}
