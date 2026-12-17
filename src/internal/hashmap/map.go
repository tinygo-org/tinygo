package hashmap

import "unsafe"

const (
	// BucketSlots is the maximum number of values in a hash bucket.
	// This must be a multiple of the platform's max alignment.
	BucketSlots = 8
	// MaxInlineKeySize is the maximum size of a key to store directly in a bucket.
	// Keys over this size will be placed in a separate allocation referenced by the bucket.
	MaxInlineKeySize = 128
	// MaxInlineValueSize is the maximum size of a value to store directly in a bucket.
	// Values over this size will be placed in a separate allocation referenced by the bucket.
	MaxInlineValueSize = 128
)

// bucketLoadLimit is the average items/bucket at which the map should grow.
const bucketLoadLimit = (3 * BucketSlots) / 4

// Make a new map object on the heap.
// The map can hold at least sizeHint elements before a grow().
//
//go:nobounds
func (l *Layout) Make(sizeHint uintptr) *Map {
	bucketBits := l.bitsFromHint(sizeHint)
	m := new(Map)
	m.make(l, bucketBits)
	return m
}

//go:nobounds
func (l *Layout) bitsFromHint(hint uintptr) uint8 {
	var bucketBits uint8
	bucketArrSize := l.BucketSize
	for hint >= bucketLoadLimit {
		if bucketArrSize > ^uintptr(0)>>1 {
			// The size would overflow.
			// Ignore the hint as Go does.
			return 0
		}
		bucketBits++
		hint >>= 1
		bucketArrSize <<= 1
	}
	return bucketBits
}

type Map struct {
	buckets    unsafe.Pointer
	seed       Hash
	count      uintptr
	bucketBits uint8
}

func (m *Map) Len() int {
	if m == nil {
		return 0
	}
	return int(m.count)
}

type Iterator struct {
	// buckets is a pointer to the map's initial bucket array.
	buckets unsafe.Pointer
	// currentBucket is the bucket containing the current position.
	currentBucket *BucketHeader
	// currentIndex is the current index in the bucket array.
	currentIndex uintptr
	// bucketCount is the number of buckets in the map's initial bucket array.
	bucketCount uintptr
	// startIndex is the starting index in the bucket array.
	startIndex uintptr
	// currentSlot is the index of the current slot in the bucket.
	currentSlot uint8
	// startSlot holds the index of the starting slot in startBucket.
	// The top bit is set until we wrap back to startBucket.
	startSlot uint8
}

func (it *Iterator) Started() bool {
	return it.buckets != nil
}

// Next returns a pointer to the next key-value pair in the map.
// It returns a pair of nil pointers to signal the end of iteration.
//
//go:nobounds
func (m *Map) Next(l *Layout, it *Iterator) (key, value unsafe.Pointer) {
	if m == nil {
		// From the spec: If the map is nil, the number of iterations is 0.
		return nil, nil
	}

	if it.buckets == nil {
		// Initialize the iterator.

		// Copy the bucket array params.
		it.buckets = m.buckets
		it.bucketCount = uintptr(1) << m.bucketBits

		// Select a random position to start at.
		// NOTE: This will never start in an overflow bucket.
		r := randUintptr()
		it.startIndex = (r / BucketSlots) & (it.bucketCount - 1)
		slot := uint8(r % BucketSlots)
		it.startSlot = slot ^ 0x80

		// Move to the selected slot.
		it.currentIndex = it.startIndex
		it.currentSlot = slot
		it.currentBucket = it.bucket(l, it.currentIndex)
	}

	for {
		if it.currentSlot >= BucketSlots {
			// We have reached the end of this bucket.
			// Move to the next overflow bucket.
			it.currentSlot = 0
			it.currentBucket = it.currentBucket.next
			if it.currentBucket == nil {
				// Move to the next bucket in the array.

				// Update the bucket array index.
				it.currentIndex++
				if it.currentIndex >= it.bucketCount {
					// Wrap around.
					it.currentIndex = 0
				}
				if it.currentIndex == it.startIndex {
					// We have wrapped around to the start bucket.
					// Clear the tag bit from startSlot.
					it.startSlot ^= 0x80
				}

				// Select the bucket by index.
				it.currentBucket = it.bucket(l, it.currentIndex)
			}
		}

		if it.currentSlot == it.startSlot {
			// We have wrapped around to our starting position.
			return nil, nil
		}

		// Select the current slot.
		slot := it.currentSlot
		it.currentSlot++
		if it.currentBucket.topHash[slot] == 0 {
			// The slot is empty.
			continue
		}

		// Get the key pointer.
		key := it.currentBucket.keyData(l, slot)

		if m.buckets != it.buckets {
			// The map has grown.
			// Look the key up in the new table.
			if value := m.Get(l, key); value != nil {
				return key, value
			}

			// The key was deleted after the map grew.
			continue
		}

		// Get the value pointer.
		return key, it.currentBucket.valueData(l, slot)
	}
}

func (it *Iterator) bucket(l *Layout, i uintptr) *BucketHeader {
	return bucketPtr(it.buckets, l, i)
}

// Clear deletes all keys from the map.
//
//go:nobounds
func (m *Map) Clear(l *Layout) {
	if m == nil {
		return
	}
	m.count = 0
	for i := range uintptr(1) << m.bucketBits {
		// Clear topHash in overflow buckets.
		// They may still be referenced by an Iterator.
		b := m.bucket(l, i)
		for {
			b = b.next
			if b == nil {
				break
			}
			clear(b.topHash[:])
		}
	}
	// NOTE: This will discard all overflow buckets.
	memzero(m.buckets, l.BucketSize<<m.bucketBits)
}

// Clone copies the contents of m to a new map.
func (m *Map) Clone(l *Layout) *Map {
	if m == nil {
		return nil
	}
	n := new(Map)
	n.make(l, m.bucketBits)
	n.copy(l, m)
	return n
}

// GrowToFit resizes the map to fit n additional elements.
func (m *Map) GrowToFit(l *Layout, n int) {
	if n < 0 {
		panic("cannot grow by negative amount")
	}
	if n == 0 {
		return
	}
	if m == nil {
		nilMapPanic()
	}
	newTotalSize := uint64(n) + uint64(m.count)
	if newTotalSize >= uint64(^uintptr(0)) {
		return
	}
	bucketBits := l.bitsFromHint(uintptr(newTotalSize))
	if bucketBits > m.bucketBits {
		m.resize(l, bucketBits)
	}
}

// Set finds or creates an entry in the map, returning a pointer to the value buffer.
// The returned pointer is valid until the map is modified.
func (m *Map) Set(l *Layout, key unsafe.Pointer) unsafe.Pointer {
	if m == nil {
		nilMapPanic()
	}

	if m.count>>m.bucketBits >= bucketLoadLimit {
		m.grow(l)
	}

	return m.set(l, key)
}

// grow doubles the size of the bucket array.
func (m *Map) grow(l *Layout) {
	if uint(^uintptr(0)) < ^uint(0) && l.BucketSize<<m.bucketBits >= ^uintptr(0)>>1 {
		// The new size would overflow.
		// This is only possible on AVR chips with > 32 KiB RAM.
		runtimeFatal("out of memory")
	}
	m.resize(l, m.bucketBits+1)
}

func (m *Map) resize(l *Layout, bucketBits uint8) {
	old := *m
	m.make(l, bucketBits)
	m.copy(l, &old)
}

// make initializes m as an empty map.
//
//go:nobounds
func (m *Map) make(l *Layout, bucketBits uint8) {
	*m = Map{
		buckets:    alloc(l.BucketSize<<bucketBits, l.BucketLayout),
		seed:       NewSeed(),
		bucketBits: bucketBits,
	}
}

// copy all entries from src to m.
// This does not grow the map.
//
//go:nobounds
func (m *Map) copy(l *Layout, src *Map) {
	for i := range uintptr(1) << src.bucketBits {
		b := src.bucket(l, i)
		for {
			for j := range uint8(BucketSlots) {
				if b.topHash[j] != 0 {
					memcpy(m.set(l, b.keyData(l, j)), b.valueData(l, j), l.ValueSize)
				}
			}
			b = b.next
			if b == nil {
				break
			}
		}
	}
}

// set finds or creates an entry in the map, returning a pointer to the value buffer.
// The returned pointer is valid until the map is modified.
// This function does not grow the map.
//
//go:nobounds
func (m *Map) set(l *Layout, key unsafe.Pointer) unsafe.Pointer {
	// Hash the key.
	hash := m.hash(l, key)
	top := topHash(hash)

	// Search the corresponding bucket chain.
	b := m.bucketByHash(l, hash)
	var emptySlotBucket *BucketHeader
	var emptyIdx uint8
	for {
		for i := range uint8(BucketSlots) {
			switch b.topHash[i] {
			case top:
				if l.equal(key, b.keyData(l, i)) {
					// Overwrite the existing value.
					return b.valueData(l, i)
				}

			case 0:
				if emptySlotBucket == nil {
					emptySlotBucket = b
					emptyIdx = i
				}
			}
		}
		next := b.next
		if next == nil {
			break
		}
		b = next
	}
	if emptySlotBucket == nil {
		// Create a new bucket for the key.
		emptySlotBucket = (*BucketHeader)(alloc(l.BucketSize, l.BucketLayout))
		b.next = emptySlotBucket
		emptyIdx = 0
	}

	// Insert the key.
	emptySlotBucket.topHash[emptyIdx] = top
	keyDst := emptySlotBucket.keySlot(l, emptyIdx)
	keySize := l.KeySize
	if keySize > MaxInlineKeySize {
		// Allocate a key buffer on the heap.
		slot := (*unsafe.Pointer)(keyDst)
		keyDst = alloc(keySize, l.KeyLayout)
		*slot = keyDst
	}
	memcpy(keyDst, key, keySize)
	m.count++

	// Get a pointer to the value to initialize.
	valueDst := emptySlotBucket.valueSlot(l, emptyIdx)
	valueSize := l.ValueSize
	if valueSize > MaxInlineValueSize {
		// Allocate a value buffer on the heap.
		slot := (*unsafe.Pointer)(valueDst)
		valueDst = alloc(valueSize, l.ValueLayout)
		*slot = valueDst
	}
	return valueDst
}

// Delete the key from the map.
// This is a no-op if m == nil.
func (m *Map) Delete(l *Layout, key unsafe.Pointer) {
	if m == nil {
		return
	}

	// Hash the key.
	hash := m.hash(l, key)
	top := topHash(hash)

	// Search the corresponding bucket chain.
	b := m.bucketByHash(l, hash)
	for {
		for i := range uint8(BucketSlots) {
			if b.topHash[i] != top {
				continue
			}

			if keySlot := b.keySlot(l, i); l.equal(key, l.keyData(keySlot)) {
				// Mark the slot as empty.
				b.topHash[i] = 0

				// Clear the slot to release GC references.
				memzero(keySlot, l.KeySlotSize)
				memzero(b.valueSlot(l, i), l.ValueSlotSize)

				// Remove the key from len(m).
				m.count--

				return
			}
		}
		b = b.next
		if b == nil {
			break
		}
	}
}

// Get a pointer to the value associated with the provided key.
// This returns nil iff m == nil or the key is absent.
// The returned pointer is valid until the map is modified.
//
//go:nobounds
func (m *Map) Get(l *Layout, key unsafe.Pointer) unsafe.Pointer {
	if m == nil {
		return nil
	}

	// Hash the key.
	hash := m.hash(l, key)
	top := topHash(hash)

	// Search the corresponding bucket chain.
	b := m.bucketByHash(l, hash)
	for {
		for i := range uint8(BucketSlots) {
			if b.topHash[i] == top && l.equal(key, b.keyData(l, i)) {
				return b.valueData(l, i)
			}
		}
		b = b.next
		if b == nil {
			break
		}
	}

	return nil
}

// getBucketBits is linknamed for testing.
func getBucketBits(m *Map) uint8 {
	return m.bucketBits
}

// topHash returns the top 8 bits of h, clamped to the range [1, 255].
func topHash(h uint32) uint8 {
	return max(uint8(h>>24), 1)
}

func (m *Map) bucketByHash(l *Layout, hash uint32) *BucketHeader {
	return m.bucket(l, uintptr(hash)&(1<<m.bucketBits-1))
}

func (m *Map) bucket(l *Layout, i uintptr) *BucketHeader {
	return bucketPtr(m.buckets, l, i)
}

func bucketPtr(buckets unsafe.Pointer, l *Layout, i uintptr) *BucketHeader {
	return (*BucketHeader)(unsafe.Add(buckets, i*l.BucketSize))
}

//go:nobounds
func (m *Map) hash(l *Layout, key unsafe.Pointer) uint32 {
	return l.Hash(m.seed, key, l.KeySize).Finish32()
}

type BucketHeader struct {
	// Inherit the alignment of a uint64.
	_ [0]uint64

	// topHash contains the topHash() value for each slot in the bucket.
	// Empty slots are marked with a value of 0.
	topHash [BucketSlots]uint8

	// next holds a pointer to the next overflow bucket.
	next *BucketHeader
}

const BucketHeaderSize = unsafe.Sizeof(BucketHeader{})

// keyData returns a pointer to the key at the specified index.
func (b *BucketHeader) keyData(l *Layout, i uint8) unsafe.Pointer {
	return l.keyData(b.keySlot(l, i))
}

// keySlot returns a pointer to the key slot at the specified index.
func (b *BucketHeader) keySlot(l *Layout, i uint8) unsafe.Pointer {
	offset := unsafe.Sizeof(BucketHeader{})
	offset += l.KeySlotSize * uintptr(i)
	return unsafe.Add(unsafe.Pointer(b), offset)
}

// valueData returns a pointer to the value at the specified index.
func (b *BucketHeader) valueData(l *Layout, i uint8) unsafe.Pointer {
	return l.valueData(b.valueSlot(l, i))
}

// valueSlot returns a pointer to the value slot at the specified index.
func (b *BucketHeader) valueSlot(l *Layout, i uint8) unsafe.Pointer {
	offset := unsafe.Sizeof(BucketHeader{})
	offset += BucketSlots * l.KeySlotSize
	offset += uintptr(i) * l.ValueSlotSize
	return unsafe.Add(unsafe.Pointer(b), offset)
}

// Layout holds metadata for the map type.
// NOTE: This must be kept in sync with compiler/map.go.
type Layout struct {
	// BucketLayout holds the GC layout bitmap for a bucket.
	BucketLayout unsafe.Pointer
	// KeyLayout holds the GC layout bitmap for the key type.
	KeyLayout unsafe.Pointer
	// ValueLayout holds the GC layout bitmap for the value type.
	ValueLayout unsafe.Pointer
	// BucketSize holds the size of a bucket.
	BucketSize uintptr
	// KeySlotSize holds the size of a key slot in bytes.
	// This will always be <= MaxInlineKeySize.
	KeySlotSize uintptr
	// ValueSlotSize holds the size of a value slot in bytes.
	// This will always be <= MaxInlineValueSize.
	ValueSlotSize uintptr
	// KeySize holds the size of the key type in bytes.
	// This will differ from the slot size when > MaxInlineKeySize.
	KeySize uintptr
	// ValueSize holds the size of the value type in bytes.
	// This will differ from the slot size when > MaxInlineValueSize.
	ValueSize uintptr
	// Hash function for the key type.
	Hash HashFunc
	// Equal function for the key type.
	Equal EqualFunc
}

type EqualFunc = func(x, y unsafe.Pointer, size uintptr) bool

//go:nobounds
func (l *Layout) equal(x, y unsafe.Pointer) bool {
	return l.Equal(x, y, l.KeySize)
}

func (l *Layout) keyData(keySlot unsafe.Pointer) unsafe.Pointer {
	if l.KeySize > MaxInlineKeySize {
		return *(*unsafe.Pointer)(keySlot)
	}
	return keySlot
}

func (l *Layout) valueData(valueSlot unsafe.Pointer) unsafe.Pointer {
	if l.ValueSize > MaxInlineValueSize {
		return *(*unsafe.Pointer)(valueSlot)
	}
	return valueSlot
}

//go:linkname nilMapPanic runtime.nilMapPanic
func nilMapPanic()

//go:linkname runtimeFatal runtime.runtimeFatal
func runtimeFatal(msg string)

//go:linkname alloc runtime.alloc
func alloc(size uintptr, layout unsafe.Pointer) unsafe.Pointer

//go:linkname memzero runtime.memzero
func memzero(ptr unsafe.Pointer, size uintptr)

//go:linkname memcpy runtime.memcpy
func memcpy(dst, src unsafe.Pointer, size uintptr)
