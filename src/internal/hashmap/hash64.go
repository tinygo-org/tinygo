//go:build amd64 || arm64 || tinygo.riscv64

package hashmap

import _ "unsafe"

// NewSeed generates a random hash seed.
func NewSeed() Hash {
	return Hash(rand64())
}

type Hash uint64

// Bytes hashes the contents of data.
// It returns the updated state.
func (h Hash) Bytes(data string) Hash {
	if len(data) == 0 {
		// There is nothing to hash.
		return h
	}

	// TODO: Check riscv64 unaligned loads?

	if len(data) < 8 {
		// The data is shorter than a batch.
		if len(data) >= 4 {
			// Use two overlapping 4-byte loads.
			// TODO: Combining the halves would break LLVM's pattern match for load combining on the upper half.
			return h.Uint32(uint32(data[0]) |
				uint32(data[1])<<8 |
				uint32(data[2])<<16 |
				uint32(data[3])<<24,
			).Uint32(uint32(data[len(data)-4]) |
				uint32(data[len(data)-3])<<8 |
				uint32(data[len(data)-2])<<16 |
				uint32(data[len(data)-1])<<24)
		}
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

	// TODO: SIMD?

	// Hash in batches of 8 bytes.
	// Use the last 8 bytes as the first batch without removing them.
	// Then loop forwards until there are at most 8 bytes left.
	// This handles awkward lengths efficiently by overlapping.
	// For example a 9-byte value would be hashed as data[1:9] and data[0:8].
	batch := data[len(data)-8:]
	for {
		h = h.Uint64(uint64(batch[0]) |
			uint64(batch[1])<<8 |
			uint64(batch[2])<<16 |
			uint64(batch[3])<<24 |
			uint64(batch[4])<<32 |
			uint64(batch[5])<<40 |
			uint64(batch[6])<<48 |
			uint64(batch[7])<<56)
		if len(data) <= 8 {
			return h
		}
		batch = data[:8]
		data = data[8:]
	}
}

// Uint32 hashes a 32-bit integer and returns the updated state.
func (h Hash) Uint32(v uint32) Hash {
	return h.Uint64(uint64(v))
}

// Uint64 hashes a 64-bit integer and returns the updated state.
func (h Hash) Uint64(v uint64) Hash {
	// TODO: This was the first thing that came to mind.
	// I have not actually tested this at all.

	// xor the value in.
	h ^= Hash(v)

	// Use a fibonacci hash to mix the bits.
	h *= 0x9E3779B97F4A7C15

	// xor the upper half into the lower half.
	h ^= h >> 32

	return h
}

// Finish32 generates a final 32-bit result from the hash.
func (h Hash) Finish32() uint32 {
	// Prefer the lower half because the upper half was xor'd in.
	return uint32(h)
}

// Finish64 generates a final 64-bit result from the hash.
func (h Hash) Finish64() uint64 {
	return uint64(h)
}

// HashRand generates a random hash value.
// This is used mainly for NaN floats.
func HashRand() Hash {
	return Hash(rand64())
}
