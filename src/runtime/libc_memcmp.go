//go:build !tinygo.libc.external

package runtime

import "unsafe"

//export memcmp
func memcmpImpl(x, y unsafe.Pointer, size uintptr) cint {
	if size == 0 {
		// A zero-length comparison is equal.
		return 0
	}
	if x == y {
		// We are comparing two pointers to the same memory.
		return 0
	}

	var i uintptr
	var xv, yv cmpBatch
	var xb, yb byte
	switch {
	case !preferBatchCmp:
		// This is a platform where the batch comparison is inefficient (AVR).

	case size < cmpBatchSize:
		// This is too small for batch comparison.

	case hasFastUnaligned:
		batchEnd := size - cmpBatchSize

		if preferStaticAligned || preferDynamicAligned {
			// Check the leading batch.
			xv = unalignedLoad[cmpBatch](x)
			yv = unalignedLoad[cmpBatch](y)
			if xv != yv {
				goto finishBatchNE
			}
			i = cmpBatchSize

			if size <= 2*cmpBatchSize {
				// The leading + trailing batch include the whole size.
				goto trail
			}

			// Check the pointer alignment bits.
			xmis := uintptr(x) % cmpBatchAlign
			ymis := uintptr(y) % cmpBatchAlign
			if preferStaticAligned && xmis == ymis {
				// Choose the next aligned index.
				i = cmpBatchSize - xmis

				// Use aligned batch comparisons.
				for {
					xv = *(*cmpBatch)(unsafe.Add(x, i))
					yv = *(*cmpBatch)(unsafe.Add(y, i))
					if xv != yv {
						goto finishBatchNE
					}
					i += cmpBatchSize
					if i >= batchEnd {
						goto trail
					}
				}
			} else if preferDynamicAligned {
				// Choose the greatest index <= cmpBatchSize where one of the pointers is aligned.
				i = cmpBatchSize - min(xmis, ymis)
			}
		}

		// Use unaligned batch comparisons.
		for {
			xv = unalignedLoad[cmpBatch](unsafe.Add(x, i))
			yv = unalignedLoad[cmpBatch](unsafe.Add(y, i))
			if xv != yv {
				goto finishBatchNE
			}
			i += cmpBatchSize
			if i >= batchEnd {
				break
			}
		}

	trail:
		// Use an unaligned batch comparison on the trailing bytes of the buffers.
		// This may overlap the previous comparisons.
		xv = unalignedLoad[cmpBatch](unsafe.Add(x, batchEnd))
		yv = unalignedLoad[cmpBatch](unsafe.Add(y, batchEnd))
		if xv != yv {
			goto finishBatchNE
		}
		return 0

	case uintptr(x)%cmpBatchAlign != 0 || uintptr(y)%cmpBatchAlign != 0:
		// At least one of the pointers is not aligned.

		// Rename the pointers so we can safely modify them.
		a, b := x, y

		// Compute the number of bytes we would need to advance to reach alignment on each pointer.
		aSkip := (-uintptr(a)) % cmpBatchAlign
		bSkip := (-uintptr(b)) % cmpBatchAlign

		// Swap such that a is the pointer closest to alignment.
		swapped := aSkip > bSkip
		if swapped {
			a, b = b, a
			aSkip, bSkip = bSkip, aSkip
		}

		if bSkip+cmpBatchSize > size {
			// The remaining size after alignment would be less than a batch.
			break
		}

		if aSkip > 0 {
			// Process bytes individually until a+i is aligned.
			for {
				xb = *(*byte)(unsafe.Add(x, i))
				yb = *(*byte)(unsafe.Add(y, i))
				if xb != yb {
					goto finishSingle
				}
				i++
				if i == aSkip {
					break
				}
			}
		}

		if aSkip != bSkip {
			// a+i is aligned but b+i is not.
			// We need to handle this specially.

			if isBigEndian {
				// The following code is written for little endian.
				// We could make a big-endian version, but no platform would currently use it.
				// If we somehow get here just fall back to the scalar path.
				break
			}

			if memcmpNoShift {
				// This path is inefficient on the selected hardware.
				break
			}

			// Read bytes from b in little endian until it is aligned.
			var prevB cmpBatch
			for j := bSkip; ; {
				j--
				prevB <<= 8
				prevB |= cmpBatch(*(*byte)(unsafe.Add(b, j)))
				if j == aSkip {
					break
				}
			}
			buffered := bSkip - aSkip
			b = unsafe.Add(b, buffered)

			// Now both a+i and b+i are aligned.
			// We will need to use shifts to merge the buffered bytes.
			batchEnd := size - (buffered + cmpBatchSize)
			mergeShift := 8 * buffered
			carryShift := 8*cmpBatchSize - mergeShift
			// LLVM cannot tell that the shifts are safe.
			// Manually override them.
			assume(mergeShift < 8*cmpBatchSize)
			for {
				av := *(*cmpBatch)(unsafe.Add(a, i))
				moreB := *(*cmpBatch)(unsafe.Add(b, i))
				bv := prevB | (moreB << mergeShift)
				if av != bv {
					if swapped {
						xv, yv = bv, av
					} else {
						xv, yv = av, bv
					}
					goto finishBatchNE
				}
				prevB = moreB >> carryShift
				i += cmpBatchSize
				if i > batchEnd {
					break
				}
			}

			// Use the scalar path to handle the rest.
			break
		}
		fallthrough
	default:
		// Use aligned comparisons.
		batchEnd := size - cmpBatchSize
		for {
			xv = *(*cmpBatch)(unsafe.Add(x, i))
			yv = *(*cmpBatch)(unsafe.Add(y, i))
			if xv != yv {
				goto finishBatchNE
			}
			i += cmpBatchSize
			if i > batchEnd {
				break
			}
		}
		if i == size {
			return 0
		}
	}

scalarCmp:
	for {
		xb = *(*byte)(unsafe.Add(x, i))
		yb = *(*byte)(unsafe.Add(y, i))
		if xb != yb {
			break
		}
		i++
		if i == size {
			break
		}
	}
finishSingle:
	return cint(xb) - cint(yb)

finishBatchNE:
	if !isBigEndian {
		if !hasFastReverseBytes {
			// The byte swaps would be extremely slow.
			// Use the scalar path to find the provoking byte.
			goto scalarCmp
		}
		xv = reverseBatchBytes(xv)
		yv = reverseBatchBytes(yv)
	}
	if xv < yv {
		return -1
	} else {
		return 1
	}
}

//export llvm.assume
func assume(cond bool)
