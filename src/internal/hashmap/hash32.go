//go:build !(amd64 || arm64 || tinygo.riscv64)

package hashmap

import _ "unsafe"

// NewSeed generates a random hash seed.
func NewSeed() Hash {
	return Hash(rand32())
}

type Hash uint32

// Bytes hashes the contents of data.
// It returns the updated state.
func (h Hash) Bytes(data string) Hash {
	if len(data) == 0 {
		// There is nothing to hash.
		return h
	}

	// TODO: Optimize for archs without unaligned loads.

	if len(data) < 4 {
		// The data is shorter than a batch.
		var tmp uint32
		switch len(data) {
		case 3:
			tmp = uint32(data[2]) << 16
			fallthrough
		case 2:
			tmp |= uint32(data[1]) << 8
			fallthrough
		case 1:
			tmp |= uint32(data[0])
		}
		return h.Uint32(tmp)
	}

	// Hash in batches of 4 bytes.
	// Use the last 4 bytes as the first batch without removing them.
	// Then loop forwards until there are at most 4 bytes left.
	// This handles awkward lengths efficiently by overlapping.
	// For example a 7-byte value would be hashed as data[3:7] and data[0:4].
	batch := data[len(data)-4:]
	for {
		h = h.Uint32(uint32(batch[0]) |
			uint32(batch[1])<<8 |
			uint32(batch[2])<<16 |
			uint32(batch[3])<<24)
		if len(data) <= 4 {
			return h
		}
		batch = data[:4]
		data = data[4:]
	}
}

// Uint32 hashes a 32-bit integer and returns the updated state.
func (h Hash) Uint32(v uint32) Hash {
	// TODO: Specialize for devices without hardware mul?
	// This is identical to LevelDB's hash.
	h += Hash(v)
	h *= 0xc6a4a793
	h ^= h >> 16
	return h
}

// Uint64 hashes a 64-bit integer and returns the updated state.
func (h Hash) Uint64(v uint64) Hash {
	return h.Uint32(uint32(v)).Uint32(uint32(v >> 32))
}

// Finish32 generates a final 32-bit result from the hash.
func (h Hash) Finish32() uint32 {
	return uint32(h)
}

// Finish64 generates a final 64-bit result from the hash.
func (h Hash) Finish64() uint64 {
	// Use a fibonacci hash to fill the whole word.
	// This should usually be good enough.
	// TODO: Specialize for devices without hardware mul?
	return uint64(h) * 0x9E3779B97F4A7C15
}

// HashRand generates a random hash value.
// This is used mainly for NaN floats.
func HashRand() Hash {
	return Hash(rand32())
}
