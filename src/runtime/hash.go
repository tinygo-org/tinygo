package runtime

import "unsafe"

type hashState = uint32

// NOTE: This is impemented by internal/reflectlite.
func hashInterface(state hashState, ptr unsafe.Pointer, size uintptr) hashState

func hashStringPtr(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	return hashString(state, *(*string)(ptr))
}

func hashString(state hashState, str string) hashState {
	len := uintptr(len(str))
	state = hashUintptr(state, len)
	state = hashBytes(state, unsafe.Pointer(unsafe.StringData(str)), len)
	return state
}

func hashUintptr(state hashState, v uintptr) hashState {
	if unsafe.Sizeof(v) <= 4 {
		return hashUint32(state, uint32(v))
	} else {
		return hashUint64(state, uint64(v))
	}
}

func hashBytes(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	if size == 0 {
		return state
	}

	// Process trailing bytes until size is a multiple of 4.
	if hasFastUnaligned && unsafe.Alignof(uint32(0)) > 1 {
		if size < 4 {
			var tmp uint32
			for {
				size--
				tmp <<= 8
				tmp |= uint32(*(*byte)(unsafe.Add(ptr, size)))
				if size == 0 {
					return hashUint32(state, tmp)
				}
			}
		}

		if size%4 != 0 {
			// Use an unaligned load to hash the last 4 bytes.
			state = hashUint32(state, unalignedLoad[uint32](unsafe.Add(ptr, size-4)))

			// Round size down to a multiple of 4.
			size &^= 3
		}
	} else {
		if size%4 != 0 {
			i := size
			size &^= 3
			var tmp uint32
			for {
				i--
				tmp <<= 8
				tmp |= uint32(*(*byte)(unsafe.Add(ptr, i)))
				if i == size {
					break
				}
			}
			state = hashUint32(state, tmp)
		}
		if size == 0 {
			return state
		}
	}

	// Process the remaining batches of uint32.
	if false && preferStaticAligned && uintptr(ptr)%unsafe.Alignof(uint32(0)) == 0 {
		// NOTE: This is currently disabled because it confuses interp.
		// This has a significant performance impact on chips without unaligned load instructions.
		for {
			size -= 4
			state = hashUint32(state, *(*uint32)(unsafe.Add(ptr, size)))
			if size == 0 {
				return state
			}
		}
	}
	for {
		size -= 4
		state = hashUint32(state, unalignedLoad[uint32](unsafe.Add(ptr, size)))
		if size == 0 {
			return state
		}
	}
}

func hashFloat32(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	if f := *(*float32)(ptr); f != f {
		// NaN is never equal to itself, so give each one a random hash, as Go does.
		return fastrand()
	}
	f := *(*uint32)(ptr)
	if f == 0x80000000 {
		// convert -0 to 0 for hashing
		f = 0
	}
	return hashUint32(state, f)
}

func hashFloat64(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	if f := *(*float64)(ptr); f != f {
		// NaN is never equal to itself, so give each one a random hash, as Go does.
		return fastrand()
	}
	f := *(*uint64)(ptr)
	if f == 0x8000000000000000 {
		// convert -0 to 0 for hashing
		f = 0
	}
	return hashUint64(state, f)
}

func hashUint64(state hashState, v uint64) hashState {
	return hashUint32(hashUint32(state, uint32(v)), uint32(v>>32))
}

func hashUint32(state hashState, v uint32) hashState {
	// NOTE: This matches LevelDB's hash function's step.
	state += v
	return hashRound(state)
}

func hashNop(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	return state
}

// hashFinish64 constructs a final 64-bit hash value from the provided state.
func hashFinish64(state hashState) uint64 {
	f := uint64(hashFinish32(state))
	f |= f << 32
	return f
}

// hashFinish32 constructs a final 32-bit hash value from the provided state.
func hashFinish32(state hashState) uint32 {
	// Do one extra round of mixing.
	return hashRound(state)
}

// hashRound mixes the bits in the hash state.
func hashRound(state hashState) hashState {
	state *= 0xc6a4a793
	state ^= state >> 16
	return state
}
