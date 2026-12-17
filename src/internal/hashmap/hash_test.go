package hashmap_test

import (
	"internal/hashmap"
	"testing"
)

func TestHashDistUint64Big(t *testing.T) {
	t.Parallel()

	testDist(t, hashSeqUint64(48))
}

func TestHashDistUint64Small(t *testing.T) {
	t.Parallel()

	testDist(t, hashSeqUint64(0))
}

type hashSeqUint64 uint8

func (seq hashSeqUint64) get(i uint16) hashmap.Hash {
	return hashmap.Hash(0).Uint64(uint64(i) << seq)
}

func TestHashDistUint32Big(t *testing.T) {
	t.Parallel()

	testDist(t, hashSeqUint32(16))
}

func TestHashDistUint32Small(t *testing.T) {
	t.Parallel()

	testDist(t, hashSeqUint32(0))
}

type hashSeqUint32 uint8

func (seq hashSeqUint32) get(i uint16) hashmap.Hash {
	return hashmap.Hash(0).Uint32(uint32(i) << seq)
}

func TestHashDistSmallFloat(t *testing.T) {
	t.Parallel()

	testDist(t, hashSeqSmallFloat{})
}

type hashSeqSmallFloat struct{}

func (seq hashSeqSmallFloat) get(i uint16) hashmap.Hash {
	return hashmap.Hash(0).Float64(float64(i))
}

func testDist[S interface{ get(uint16) hashmap.Hash }](t *testing.T, seq S) {
	t.Helper()
	dt := new(distTest)
	for i := range uint16(3 << 14) {
		dt.add(seq.get(i))
	}
	dt.finish(t)
}

type distTest struct {
	d32 [2]collisionCounter
	d64 [4]collisionCounter
}

func (dt *distTest) add(h hashmap.Hash) {
	hashDist32(&dt.d32, h)
	hashDist64(&dt.d64, h)
}

func (dt *distTest) finish(t *testing.T) {
	t.Helper()
	checkCollisionCounters(t, "Finish32", dt.d32[:])
	checkCollisionCounters(t, "Finish64", dt.d64[:])
}

func hashDist32(dst *[2]collisionCounter, h hashmap.Hash) {
	v := h.Finish32()
	dst[0].add(uint16(v))
	dst[1].add(uint16(v >> 16))
}

func hashDist64(dst *[4]collisionCounter, h hashmap.Hash) {
	v := h.Finish64()
	dst[0].add(uint16(v))
	dst[1].add(uint16(v >> 16))
	dst[2].add(uint16(v >> 32))
	dst[3].add(uint16(v >> 48))
}

func checkCollisionCounters(t *testing.T, dist string, counters []collisionCounter) {
	t.Helper()

	for i := range counters {
		n := counters[i].n
		if n > 1<<14 {
			t.Errorf("too many collisions in dist %s part %d: %d", dist, i, n)
		}
	}
}

type collisionCounter struct {
	n  uint
	bm [1 << 13]uint8
}

func (cc *collisionCounter) add(idx uint16) {
	bit := uint8(1) << (idx % 8)
	if cc.bm[idx/8]&bit == 0 {
		cc.bm[idx/8] |= bit
	} else {
		cc.n++
	}
}
