package mapbigkey

import "github.com/tinygo-org/tinygo/testdata/languagelarge/testing"

// Test maps with keys and values larger than 128 bytes, which triggers
// indirect storage in the bucket (pointers instead of inline data).
// The large stack temporaries overflow the 384 byte goroutine stack on AVR.

type BigKey [256]byte
type BigValue [256]byte

func Test(t *testing.T) {
	check := func(name string, got, want int) {
		if got != want {
			t.Error(name, "=", got, "want", want)
		}
	}

	// Large key, small value.
	m1 := make(map[BigKey]int)
	var k1 BigKey
	k1[0] = 1
	k1[255] = 42
	m1[k1] = 100

	var k1same BigKey
	k1same[0] = 1
	k1same[255] = 42

	var k1diff BigKey
	k1diff[0] = 2

	check("bigkey get", m1[k1], 100)
	check("bigkey get same", m1[k1same], 100)
	check("bigkey get diff", m1[k1diff], 0)

	// Overwrite.
	m1[k1] = 200
	check("bigkey overwrite", m1[k1], 200)

	// Small key, large value.
	m2 := make(map[int]BigValue)
	var v BigValue
	v[0] = 7
	v[255] = 99
	m2[1] = v
	got := m2[1]
	check("bigval[0]", int(got[0]), 7)
	check("bigval[255]", int(got[255]), 99)

	// Both large.
	m3 := make(map[BigKey]BigValue)
	m3[k1] = v
	got3 := m3[k1]
	check("bigboth[0]", int(got3[0]), 7)
	check("bigboth[255]", int(got3[255]), 99)

	// Delete.
	delete(m3, k1)
	got3 = m3[k1]
	check("bigboth deleted", int(got3[0]), 0)

	// Iteration.
	m1[k1diff] = 300
	count := 0
	for range m1 {
		count++
	}
	check("bigkey len", len(m1), 2)
	check("bigkey iterated", count, 2)
}
