package reflectlite

import (
	"internal/gclayout"
	"internal/hashmap"
	"internal/itoa"
	"sync/atomic"
	"unicode"
	"unsafe"
)

// Flags stored in the first byte of the struct field byte array. Must be kept
// up to date with compiler/interface.go.
const (
	structFieldFlagAnonymous = 1 << iota
	structFieldFlagHasTag
	structFieldFlagIsExported
	structFieldFlagIsEmbedded
)

type Kind uint8

// Copied from reflect/type.go
// https://golang.org/src/reflect/type.go?s=8302:8316#L217
// These constants must match basicTypes and the typeKind* constants in
// compiler/interface.go
const (
	Invalid Kind = iota
	Bool
	Int
	Int8
	Int16
	Int32
	Int64
	Uint
	Uint8
	Uint16
	Uint32
	Uint64
	Uintptr
	Float32
	Float64
	Complex64
	Complex128
	String
	UnsafePointer
	Chan
	Interface
	Pointer
	Slice
	Array
	Func
	Map
	Struct
)

// Ptr is the old name for the Pointer kind.
const Ptr = Pointer

func (k Kind) String() string {
	switch k {
	case Invalid:
		return "invalid"
	case Bool:
		return "bool"
	case Int:
		return "int"
	case Int8:
		return "int8"
	case Int16:
		return "int16"
	case Int32:
		return "int32"
	case Int64:
		return "int64"
	case Uint:
		return "uint"
	case Uint8:
		return "uint8"
	case Uint16:
		return "uint16"
	case Uint32:
		return "uint32"
	case Uint64:
		return "uint64"
	case Uintptr:
		return "uintptr"
	case Float32:
		return "float32"
	case Float64:
		return "float64"
	case Complex64:
		return "complex64"
	case Complex128:
		return "complex128"
	case String:
		return "string"
	case UnsafePointer:
		return "unsafe.Pointer"
	case Chan:
		return "chan"
	case Interface:
		return "interface"
	case Pointer:
		return "ptr"
	case Slice:
		return "slice"
	case Array:
		return "array"
	case Func:
		return "func"
	case Map:
		return "map"
	case Struct:
		return "struct"
	default:
		return "kind" + itoa.Itoa(int(int8(k)))
	}
}

// Copied from reflect/type.go
// https://go.dev/src/reflect/type.go?#L348

// ChanDir represents a channel type's direction.
type ChanDir int

const (
	RecvDir ChanDir             = 1 << iota // <-chan
	SendDir                                 // chan<-
	BothDir = RecvDir | SendDir             // chan
)

func (d ChanDir) String() string {
	switch d {
	case SendDir:
		return "chan<-"
	case RecvDir:
		return "<-chan"
	case BothDir:
		return "chan"
	}
	return "ChanDir" + itoa.Itoa(int(d))
}

// Type represents the minimal interface for a Go type.
type Type interface {
	// These should match the reflectlite.Type implementation in Go.
	AssignableTo(u Type) bool
	Comparable() bool
	Elem() Type
	Implements(u Type) bool
	Kind() Kind
	Name() string
	PkgPath() string
	Size() uintptr
	String() string

	// Additional methods shared with reflect.Type.
	Align() int
	Field(i int) StructField
	Key() Type
	Len() int
	NumField() int
	NumMethod() int
}

// Constants for the 'meta' byte.
const (
	kindMask       = 31  // mask to apply to the meta byte to get the Kind value
	flagNamed      = 32  // flag that is set if this is a named type
	flagComparable = 64  // flag that is set if this type is comparable
	flagIsBinary   = 128 // flag that is set if this type uses the hashmap binary algorithm
)

// Flag in the numMethod field (uint16) of Pointer and Struct type descriptors,
// indicating that an inline method set is present in the type descriptor.
const numMethodHasMethodSet = 0x8000

// The base type struct. All type structs start with this.
type RawType struct {
	meta uint8 // metadata byte, contains kind and flags (see constants above)
}

type cacheKey struct {
	kind  Kind
	t1    *RawType
	t2    *RawType
	extra uintptr
}

type cacheEntry struct {
	key  cacheKey
	typ  *RawType
	next *cacheEntry
}

var lookupCache atomic.Pointer[cacheEntry]

func loadCachedType(key cacheKey) *RawType {
	for entry := lookupCache.Load(); entry != nil; entry = entry.next {
		if entry.key == key {
			return entry.typ
		}
	}
	return nil
}

func loadOrStoreCachedType(key cacheKey, typ *RawType) *RawType {
	entry := &cacheEntry{key: key, typ: typ}
	for {
		head := lookupCache.Load()
		for existing := head; existing != nil; existing = existing.next {
			if existing.key == key {
				return existing.typ
			}
		}
		entry.next = head
		if lookupCache.CompareAndSwap(head, entry) {
			return typ
		}
	}
}

type basicType struct {
	RawType
	ptrTo *RawType
}

// Go allows interior targets whose types could fit its tiny allocator.
// See runtime.SetFinalizer in https://go.dev/src/runtime/mfinal.go.
func FinalizerAllowsInterior(t *RawType) bool {
	elem := t.elem()
	return elem.Size() < 16 && elem.gcLayout() == gclayout.NoPtrs.AsPtr()
}

// All types that have an element type: named, chan, slice, array, map (but not
// pointer because it doesn't have ptrTo).
type elemType struct {
	RawType
	typeID    typeIDField
	numMethod uint16
	ptrTo     *RawType
	elem      *RawType
}

//go:extern internal/reflectlite.chanTypeLinks
var chanTypeLinks **RawType

//go:extern internal/reflectlite.chanTypeLinksLen
var chanTypeLinksLen uintptr

// ptrType is the type descriptor for pointer types.
// The numMethod field stores the number of exported methods in the lower bits,
// with bit 15 (numMethodHasMethodSet) indicating whether the methods field is
// present. When the flag is clear, the methods field does not exist in the
// actual type descriptor and must not be accessed.
type ptrType struct {
	RawType
	typeID    typeIDField
	numMethod uint16
	elem      *RawType
	methods   methodSet // only present when numMethod & numMethodHasMethodSet != 0
}

//go:extern internal/reflectlite.pointerTypeLinks
var pointerTypeLinks **RawType

//go:extern internal/reflectlite.pointerTypeLinksLen
var pointerTypeLinksLen uintptr

type interfaceType struct {
	RawType
	ptrTo   *RawType
	methods methodSet
}

type arrayType struct {
	RawType
	typeID    typeIDField
	numMethod uint16
	ptrTo     *RawType
	elem      *RawType
	arrayLen  uintptr
	slicePtr  *RawType
	layout    unsafe.Pointer
}

//go:extern internal/reflectlite.arrayTypeLinks
var arrayTypeLinks **RawType

//go:extern internal/reflectlite.arrayTypeLinksLen
var arrayTypeLinksLen uintptr

type mapType struct {
	RawType
	typeID    typeIDField
	numMethod uint16
	ptrTo     *RawType
	elem      *RawType
	key       *RawType
	layout    *hashmap.Layout
}

//go:extern internal/reflectlite.mapTypeLinks
var mapTypeLinks **RawType

//go:extern internal/reflectlite.mapTypeLinksLen
var mapTypeLinksLen uintptr

// namedType is the type descriptor for named types. The numMethod field uses
// bit 15 (numMethodHasMethodSet) to indicate whether an inline method set is
// present after pkg. When the flag is set, a methodSet follows at
// unsafe.Sizeof(namedType{}), and the name string follows after the method
// set's entries. When clear, the name string starts directly at that offset.
type namedType struct {
	RawType
	typeID    typeIDField
	numMethod uint16
	ptrTo     *RawType
	elem      *RawType
	pkg       *byte
	// if numMethod & numMethodHasMethodSet != 0: methodSet follows here
	// name (null-terminated "pkg.Name\0") follows after the method set (or directly here)
}

// Type for struct types. The numField value is intentionally put before ptrTo
// for better struct packing on 32-bit and 64-bit architectures. On these
// architectures, the ptrTo field still has the same offset as in all the other
// type structs.
// The fields array isn't necessarily 1 structField long, instead it is as long
// as numFields. The array is given a length of 1 to satisfy the Go type
// checker.
// The numMethod field stores the number of exported methods in the lower bits,
// with bit 15 (numMethodHasMethodSet) indicating whether an inline method set
// follows the fields array. When the flag is clear, no method set is present
// and the type descriptor ends after the last structField entry.
type structType struct {
	RawType
	typeID    typeIDField
	numMethod uint16
	ptrTo     *RawType
	pkgpath   *byte
	size      uint32
	numField  uint16
	layout    unsafe.Pointer
	fields    [1]structField // the remaining fields are all of type structField
	// methods methodSet follows after fields, only when numMethod & numMethodHasMethodSet != 0
}

type dynamicStructType struct {
	structType
	dynamicFields  []structField
	dynamicMethods []dynamicMethod
	fieldData      []string
	pkgpathData    string
	layoutData     []byte
}

type dynamicMethod struct {
	source      methodEntry
	fieldIndex  int
	isInterface bool
}

//go:linkname memhash runtime.memhash
func memhash(p unsafe.Pointer, seed, s uintptr) uintptr

// HashCache caches dynamic types indexed by hash.
// Package reflect installs sync.Map-backed caches here.
type HashCache interface {
	Load(hash uintptr, match func(any) bool) (any, bool)
	LoadOrStore(hash uintptr, match func(any) bool, val any) any
}

var structLookupCache atomic.Pointer[HashCache]

func SetStructLookupCache(c HashCache) {
	structLookupCache.CompareAndSwap(nil, &c)
}

func loadHashCache(cache *atomic.Pointer[HashCache], hash uintptr, match func(any) bool) (any, bool) {
	if ptr := cache.Load(); ptr != nil {
		return (*ptr).Load(hash, match)
	}
	return nil, false
}

func loadOrStoreHashCache(cache *atomic.Pointer[HashCache], hash uintptr, match func(any) bool, val any) any {
	if ptr := cache.Load(); ptr != nil {
		return (*ptr).LoadOrStore(hash, match, val)
	}
	return val
}

//go:extern internal/reflectlite.structTypeLinks
var structTypeLinks **RawType

//go:extern internal/reflectlite.structTypeLinksLen
var structTypeLinksLen uintptr

type structField struct {
	fieldType *RawType
	// Field data contains flags, a varint offset, a NUL-terminated name, and
	// optional varint tag length and tag bytes. See compiler/interface.go.
	data unsafe.Pointer
}

// funcType is the type descriptor for function types. The high bit of numOut
// marks a variadic function. The remaining bits hold the result count.
// Parameter types are followed by result types in inOut.
type funcType struct {
	RawType
	numIn  uint8
	numOut uint16
	ptrTo  *RawType
	inOut  [0]*RawType
}

const funcTypeVariadic = 0x8000

type funcCacheEntry struct {
	typ     *RawType
	in      []*RawType
	out     []*RawType
	storage []byte
}

var funcLookupCache atomic.Pointer[HashCache]

func SetFuncLookupCache(c HashCache) {
	funcLookupCache.CompareAndSwap(nil, &c)
}

//go:extern internal/reflectlite.funcTypeLinks
var funcTypeLinks **RawType

//go:extern internal/reflectlite.funcTypeLinksLen
var funcTypeLinksLen uintptr

type methodEntry struct {
	signature unsafe.Pointer
	name      *byte
	typ       *RawType
	fn        uintptr
	value     Value
}

// Method set, as emitted by the compiler.
type methodSet struct {
	length     uintptr
	signatures [0]unsafe.Pointer
}

// Equivalent to (go/types.Type).Underlying(): if this is a named type return
// the underlying type, else just return the type itself.
func (t *RawType) underlying() *RawType {
	if t.isNamed() {
		return (*elemType)(unsafe.Pointer(t)).elem
	}
	return t
}

func (t *RawType) ptrtag() uintptr {
	return uintptr(unsafe.Pointer(t)) & 0b11
}

func (t *RawType) isNamed() bool {
	if tag := t.ptrtag(); tag != 0 {
		return false
	}
	return t.meta&flagNamed != 0
}

func (t *RawType) isNamedForAssign() bool {
	if t.isNamed() {
		return true
	}
	kind := t.Kind()
	return kind >= Bool && kind <= String || kind == UnsafePointer
}

func TypeOf(i interface{}) Type {
	if i == nil {
		return nil
	}
	typecode, _ := decomposeInterface(i)
	return (*RawType)(typecode)
}

func PtrTo(t Type) Type { return PointerTo(t) }

func PointerTo(t Type) Type {
	return pointerTo(t.(*RawType))
}

//go:extern internal/reflectlite.sliceTypeLinks
var sliceTypeLinks **RawType

//go:extern internal/reflectlite.sliceTypeLinksLen
var sliceTypeLinksLen uintptr

func SliceOf(t Type) Type {
	elem := t.(*RawType)
	key := cacheKey{kind: Slice, t1: elem}
	if typ := loadCachedType(key); typ != nil {
		return typ
	}

	for _, typ := range unsafe.Slice(sliceTypeLinks, sliceTypeLinksLen) {
		if (*elemType)(unsafe.Pointer(typ)).elem == elem {
			return loadOrStoreCachedType(key, typ)
		}
	}

	typ := &elemType{
		RawType: RawType{meta: uint8(Slice)},
		elem:    elem,
	}
	typ.ptrTo = (*RawType)(unsafe.Add(unsafe.Pointer(&typ.RawType), 1))
	return loadOrStoreCachedType(key, &typ.RawType)
}

func loadLinkedPointerType(elem *RawType) *RawType {
	for _, typ := range unsafe.Slice(pointerTypeLinks, pointerTypeLinksLen) {
		if (*ptrType)(unsafe.Pointer(typ)).elem == elem {
			return typ
		}
	}
	return nil
}

func isLinkedPointerType(typ *RawType) bool {
	for _, linked := range unsafe.Slice(pointerTypeLinks, pointerTypeLinksLen) {
		if linked == typ {
			return true
		}
	}
	return false
}

func isDynamicPointerType(typ *RawType) bool {
	for entry := lookupCache.Load(); entry != nil; entry = entry.next {
		if entry.key.kind == Pointer && entry.typ == typ {
			return true
		}
	}
	return false
}

func pointerTo(t *RawType) *RawType {
	if t.isNamed() {
		return (*elemType)(unsafe.Pointer(t)).ptrTo
	}

	switch t.Kind() {
	case Bool, Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Uintptr, Complex64, Complex128, Float32, Float64, String, UnsafePointer:
		return (*basicType)(unsafe.Pointer(t)).ptrTo
	case Pointer:
		key := cacheKey{kind: Pointer, t1: t}
		if typ := loadCachedType(key); typ != nil {
			return typ
		}

		if typ := loadLinkedPointerType(t); typ != nil {
			return loadOrStoreCachedType(key, typ)
		}

		// Tag n marks n+1 levels of pointers. compileopts.MaxTypePointerDepth levels
		// and deeper use a full descriptor, see getTypeCode in compiler/interface.go.
		if tag := t.ptrtag(); tag < 3 &&
			(tag != 0 || (!isDynamicPointerType(t) && !isLinkedPointerType(t))) {
			return (*RawType)(unsafe.Add(unsafe.Pointer(t), 1))
		}

		typ := &ptrType{
			RawType: RawType{meta: uint8(Pointer) | flagComparable | flagIsBinary},
			elem:    t,
		}
		return loadOrStoreCachedType(key, &typ.RawType)
	case Interface:
		return (*interfaceType)(unsafe.Pointer(t)).ptrTo
	case Func:
		return (*funcType)(unsafe.Pointer(t)).ptrTo
	case Struct:
		typ := (*structType)(unsafe.Pointer(t))
		if isDynamicStructType(typ) {
			key := cacheKey{kind: Pointer, t1: t}
			if pointer := loadCachedType(key); pointer != nil {
				return pointer
			}
			ptr := &ptrType{
				RawType: RawType{meta: uint8(Pointer) | flagComparable | flagIsBinary},
				elem:    t,
			}
			methods := (*dynamicStructType)(unsafe.Pointer(t)).dynamicMethods
			if len(methods) != 0 {
				ptr.numMethod = uint16(len(methods)) | numMethodHasMethodSet
			}
			return loadOrStoreCachedType(key, &ptr.RawType)
		}
		return typ.ptrTo
	default:
		return (*elemType)(unsafe.Pointer(t)).ptrTo
	}
}

func (t *RawType) String() string {
	if t.isNamed() {
		s := t.name()
		if s[0] == '.' {
			return s[1:]
		}
		return s
	}
	switch t.Kind() {
	case Chan:
		elem := t.elem().String()
		switch t.ChanDir() {
		case SendDir:
			return "chan<- " + elem
		case RecvDir:
			return "<-chan " + elem
		case BothDir:
			if elem[0] == '<' {
				// typ is recv chan, need parentheses as "<-" associates with leftmost
				// chan possible, see:
				// * https://golang.org/ref/spec#Channel_types
				// * https://github.com/golang/go/issues/39897
				return "chan (" + elem + ")"
			}
			return "chan " + elem
		}

	case Pointer:
		return "*" + t.elem().String()
	case Slice:
		return "[]" + t.elem().String()
	case Array:
		return "[" + itoa.Itoa(t.Len()) + "]" + t.elem().String()
	case Map:
		return "map[" + t.key().String() + "]" + t.elem().String()
	case Struct:
		numField := t.NumField()
		if numField == 0 {
			return "struct {}"
		}
		s := "struct {"
		for i := 0; i < numField; i++ {
			f := t.rawField(i)
			s += " "
			if !f.Anonymous {
				s += f.Name + " "
			}
			s += f.Type.String()
			if f.Tag != "" {
				s += " " + quote(string(f.Tag))
			}
			// every field except the last needs a semicolon
			if i < numField-1 {
				s += ";"
			}
		}
		s += " }"
		return s
	case Interface:
		methods := &(*interfaceType)(unsafe.Pointer(t)).methods
		if methods.length == 0 {
			return "interface {}"
		}
		s := "interface { "
		for i := 0; i < int(methods.length); i++ {
			if i != 0 {
				s += "; "
			}
			entry := methodSetEntry(methods, i)
			name, _, pkgName := methodName(entry)
			if pkgName != "" {
				s += pkgName + "."
			}
			s += name + entry.typ.String()[4:]
		}
		return s + " }"
	case Func:
		ft := t.funcDescriptor()
		numIn := int(ft.numIn)
		numOut := int(ft.numOut &^ funcTypeVariadic)
		variadic := ft.numOut&funcTypeVariadic != 0
		inOut := unsafe.Slice((**RawType)(unsafe.Pointer(&ft.inOut)), numIn+numOut)
		s := "func("
		for i := 0; i < numIn; i++ {
			if i > 0 {
				s += ", "
			}
			if variadic && i == numIn-1 {
				s += "..." + inOut[i].elem().String()
			} else {
				s += inOut[i].String()
			}
		}
		s += ")"
		switch numOut {
		case 0:
		case 1:
			s += " " + inOut[numIn].String()
		default:
			s += " ("
			for i := 0; i < numOut; i++ {
				if i > 0 {
					s += ", "
				}
				s += inOut[numIn+i].String()
			}
			s += ")"
		}
		return s
	default:
		return t.Kind().String()
	}

	return t.Kind().String()
}

func (t *RawType) Kind() Kind {
	if t == nil {
		return Invalid
	}

	if tag := t.ptrtag(); tag != 0 {
		return Pointer
	}

	return Kind(t.meta & kindMask)
}

var (
	errTypeElem         = &TypeError{"Elem"}
	errTypeKey          = &TypeError{"Key"}
	errTypeField        = &TypeError{"Field"}
	errTypeBits         = &TypeError{"Bits"}
	errTypeLen          = &TypeError{"Len"}
	errTypeNumField     = &TypeError{"NumField"}
	errTypeChanDir      = &TypeError{"ChanDir"}
	errTypeFieldByName  = &TypeError{"FieldByName"}
	errTypeFieldByIndex = &TypeError{"FieldByIndex"}
)

// Elem returns the element type for channel, slice and array types, the
// pointed-to value for pointer types, and the key type for map types.
func (t *RawType) Elem() Type {
	return t.elem()
}

func (t *RawType) elem() *RawType {
	if tag := t.ptrtag(); tag != 0 {
		return (*RawType)(unsafe.Add(unsafe.Pointer(t), -1))
	}

	underlying := t.underlying()
	if underlying.ptrtag() != 0 {
		return underlying.elem()
	}
	switch underlying.Kind() {
	case Pointer:
		return (*ptrType)(unsafe.Pointer(underlying)).elem
	case Chan, Slice, Array, Map:
		return (*elemType)(unsafe.Pointer(underlying)).elem
	default:
		panic(errTypeElem)
	}
}

func (t *RawType) key() *RawType {
	underlying := t.underlying()
	if underlying.Kind() != Map {
		panic(errTypeKey)
	}
	return (*mapType)(unsafe.Pointer(underlying)).key
}

// Field returns the type of the i'th field of this struct type. It panics if t
// is not a struct type.
func (t *RawType) Field(i int) StructField {
	descriptor, field := t.rawFieldDescriptor(i)
	index := []int{i}
	flagsByte, name, offset := field.decode()
	return StructField{
		Name:      name,
		PkgPath:   structFieldPkgPath(descriptor, flagsByte),
		Type:      field.fieldType,
		Tag:       structFieldTag(name, flagsByte),
		Anonymous: flagsByte&structFieldFlagAnonymous != 0,
		Offset:    uintptr(offset),
		Index:     index,
	}
}

// StructFieldName returns the name of field i of struct type t.
func StructFieldName(t *RawType, i int) string {
	_, field := t.rawFieldDescriptor(i)
	_, name, _ := field.decode()
	return name
}

// structFieldTag reads the tag that follows the NUL after name.
func structFieldTag(name string, flagsByte uint8) StructTag {
	if flagsByte&structFieldFlagHasTag != 0 {
		data := unsafe.Add(unsafe.Pointer(unsafe.StringData(name)), len(name)+1)
		tagLen, prefixLen := readUvarint(data)
		data = unsafe.Add(data, prefixLen)
		return StructTag(unsafe.String((*byte)(data), tagLen))
	}
	return ""
}

func structFieldPkgPath(descriptor *structType, flagsByte uint8) string {
	if flagsByte&structFieldFlagIsExported == 0 {
		return readStringZ(unsafe.Pointer(descriptor.pkgpath))
	}
	return ""
}

func rawStructFieldOf(descriptor *structType, field *structField) rawStructField {
	flagsByte, name, offset := field.decode()
	return rawStructField{
		Name:      name,
		PkgPath:   structFieldPkgPath(descriptor, flagsByte),
		Type:      field.fieldType,
		Tag:       structFieldTag(name, flagsByte),
		Anonymous: flagsByte&structFieldFlagAnonymous != 0,
		Offset:    uintptr(offset),
	}
}

// rawField returns nearly the same value as Field but without converting the
// Type member to an interface.
//
// For internal use only.
func (t *RawType) rawField(n int) rawStructField {
	return rawStructFieldOf(t.rawFieldDescriptor(n))
}

func (t *RawType) rawFieldDescriptor(n int) (*structType, *structField) {
	if t.Kind() != Struct {
		panic(errTypeField)
	}
	descriptor := (*structType)(unsafe.Pointer(t.underlying()))
	if uint(n) >= uint(descriptor.numField) {
		panic("reflect: field index out of range")
	}

	field := structFieldAt(descriptor, n)
	return descriptor, field
}

func (field *structField) decode() (flagsByte uint8, name string, offset uint32) {
	data := unsafe.Add(field.data, 1)
	offset, lenOffs := uvarint32(unsafe.Slice((*byte)(data), maxVarintLen32))
	return *(*uint8)(field.data), readStringZ(unsafe.Add(data, lenOffs)), offset
}

func structFieldAt(descriptor *structType, n int) *structField {
	if descriptor.ptrTo == (*RawType)(unsafe.Add(unsafe.Pointer(&descriptor.RawType), 1)) {
		return &(*dynamicStructType)(unsafe.Pointer(descriptor)).dynamicFields[n]
	}
	return (*structField)(unsafe.Add(unsafe.Pointer(&descriptor.fields[0]), uintptr(n)*unsafe.Sizeof(structField{})))
}

// rawFieldByNameFunc returns nearly the same value as FieldByNameFunc but without converting the
// Type member to an interface.
//
// For internal use only.
func (t *RawType) rawFieldByNameFunc(match func(string) bool) (rawStructField, []int, bool) {
	if t.Kind() != Struct {
		panic(errTypeField)
	}

	type fieldWalker struct {
		t     *RawType
		index []int
	}

	current := make([]fieldWalker, 0, 4)
	next := []fieldWalker{{t: t}}
	var nextCount map[*RawType]int
	visited := make(map[*RawType]bool)

	for len(next) > 0 {
		current, next = next, current[:0]
		count := nextCount
		nextCount = nil
		var result rawStructField
		var resultIndex []int
		found := false

		for _, scan := range current {
			if visited[scan.t] {
				continue
			}
			visited[scan.t] = true
			descriptor := (*structType)(unsafe.Pointer(scan.t.underlying()))

			for i := uint16(0); i < descriptor.numField; i++ {
				field := structFieldAt(descriptor, int(i))
				flagsByte, name, _ := field.decode()
				if match(name) {
					if count[scan.t] > 1 || found {
						return rawStructField{}, nil, false
					}
					result = rawStructFieldOf(descriptor, field)
					resultIndex = append(scan.index[:len(scan.index):len(scan.index)], int(i))
					found = true
					continue
				}

				structOrPtrToStruct := field.fieldType.Kind() == Struct || (field.fieldType.Kind() == Pointer && field.fieldType.elem().Kind() == Struct)
				if found || flagsByte&structFieldFlagIsEmbedded == 0 || !structOrPtrToStruct {
					continue
				}
				embedded := field.fieldType
				if embedded.Kind() == Pointer {
					embedded = embedded.elem()
				}
				if nextCount[embedded] > 0 {
					nextCount[embedded] = 2
					continue
				}
				if nextCount == nil {
					nextCount = make(map[*RawType]int)
				}
				nextCount[embedded] = 1
				if count[scan.t] > 1 {
					nextCount[embedded] = 2
				}
				next = append(next, fieldWalker{
					t:     embedded,
					index: append(scan.index[:len(scan.index):len(scan.index)], int(i)),
				})
			}
		}

		if found {
			return result, resultIndex, true
		}
	}

	// didn't find it
	return rawStructField{}, nil, false
}

// Bits returns the number of bits that this type uses. It is only valid for
// arithmetic types (integers, floats, and complex numbers). For other types, it
// will panic.
func (t *RawType) Bits() int {
	kind := t.Kind()
	if kind >= Int && kind <= Complex128 {
		return int(t.Size()) * 8
	}
	panic(errTypeBits)
}

// Len returns the number of elements in this array. It panics of the type kind
// is not Array.
func (t *RawType) Len() int {
	if t.Kind() != Array {
		panic(errTypeLen)
	}

	return int((*arrayType)(unsafe.Pointer(t.underlying())).arrayLen)
}

// NumField returns the number of fields of a struct type. It panics for other
// type kinds.
func (t *RawType) NumField() int {
	if t.Kind() != Struct {
		panic(errTypeNumField)
	}
	return int((*structType)(unsafe.Pointer(t.underlying())).numField)
}

// Size returns the size in bytes of a given type. It is similar to
// unsafe.Sizeof.
func (t *RawType) Size() uintptr {
	switch t.Kind() {
	case Bool, Int8, Uint8:
		return 1
	case Int16, Uint16:
		return 2
	case Int32, Uint32:
		return 4
	case Int64, Uint64:
		return 8
	case Int, Uint:
		return unsafe.Sizeof(int(0))
	case Uintptr:
		return unsafe.Sizeof(uintptr(0))
	case Float32:
		return 4
	case Float64:
		return 8
	case Complex64:
		return 8
	case Complex128:
		return 16
	case String:
		return unsafe.Sizeof("")
	case UnsafePointer, Chan, Map, Pointer:
		return unsafe.Sizeof(uintptr(0))
	case Slice:
		return unsafe.Sizeof([]int{})
	case Interface:
		return unsafe.Sizeof(interface{}(nil))
	case Func:
		var f func()
		return unsafe.Sizeof(f)
	case Array:
		return t.elem().Size() * uintptr(t.Len())
	case Struct:
		u := t.underlying()
		return uintptr((*structType)(unsafe.Pointer(u)).size)
	default:
		panic("unimplemented: size of type")
	}
}

// Align returns the alignment of this type. It is similar to calling
// unsafe.Alignof.
func (t *RawType) Align() int {
	switch t.Kind() {
	case Bool, Int8, Uint8:
		return int(unsafe.Alignof(int8(0)))
	case Int16, Uint16:
		return int(unsafe.Alignof(int16(0)))
	case Int32, Uint32:
		return int(unsafe.Alignof(int32(0)))
	case Int64, Uint64:
		return int(unsafe.Alignof(int64(0)))
	case Int, Uint:
		return int(unsafe.Alignof(int(0)))
	case Uintptr:
		return int(unsafe.Alignof(uintptr(0)))
	case Float32:
		return int(unsafe.Alignof(float32(0)))
	case Float64:
		return int(unsafe.Alignof(float64(0)))
	case Complex64:
		return int(unsafe.Alignof(complex64(0)))
	case Complex128:
		return int(unsafe.Alignof(complex128(0)))
	case String:
		return int(unsafe.Alignof(""))
	case UnsafePointer, Chan, Map, Pointer:
		return int(unsafe.Alignof(uintptr(0)))
	case Slice:
		return int(unsafe.Alignof([]int(nil)))
	case Interface:
		return int(unsafe.Alignof(interface{}(nil)))
	case Func:
		var f func()
		return int(unsafe.Alignof(f))
	case Struct:
		numField := t.NumField()
		alignment := 1
		for i := 0; i < numField; i++ {
			fieldAlignment := t.rawField(i).Type.Align()
			if fieldAlignment > alignment {
				alignment = fieldAlignment
			}
		}
		return alignment
	case Array:
		return t.elem().Align()
	default:
		panic("unimplemented: alignment of type")
	}
}

func (r *RawType) gcLayout() unsafe.Pointer {
	r = r.underlying()
	kind := r.Kind()

	if kind < String {
		return gclayout.NoPtrs.AsPtr()
	}

	switch kind {
	case String:
		return gclayout.String.AsPtr()
	case UnsafePointer, Chan, Pointer, Map:
		return gclayout.Pointer.AsPtr()
	case Interface, Func:
		return gclayout.PointerPair.AsPtr()
	case Slice:
		return gclayout.Slice.AsPtr()
	case Array:
		return (*arrayType)(unsafe.Pointer(r)).layout
	case Struct:
		return (*structType)(unsafe.Pointer(r)).layout
	default:
		panic("reflect: invalid GC layout kind")
	}
}

// FieldAlign returns the alignment if this type is used in a struct field. It
// is currently an alias for Align() but this might change in the future.
func (t *RawType) FieldAlign() int {
	return t.Align()
}

// ConvertibleTo returns whether a value of type t can be converted to a variable of type u
func (r *RawType) ConvertibleTo(u *RawType) bool {
	switch r.Kind() {
	case Int, Int8, Int16, Int32, Int64:
		switch u.Kind() {
		case Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
			return true
		case Float32, Float64:
			return true
		case String:
			return true
		}

	case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
		switch u.Kind() {
		case Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
			return true
		case Float32, Float64:
			return true
		case String:
			return true
		}

	case Float32, Float64:
		switch u.Kind() {
		case Int, Int8, Int16, Int32, Int64:
			return true
		case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
			return true
		case Float32, Float64:
			return true
		}

	case Complex64, Complex128:
		switch u.Kind() {
		case Complex64, Complex128:
			return true
		}

	case Slice:
		switch u.Kind() {
		case Array:
			// This may fail at runtime if there isn't room
			if r.elem() == u.elem() {
				return true
			}

		case Pointer:
			// This may fail at runtime if there isn't room
			if u.elem().Kind() == Array && r.elem() == u.elem().elem() {
				return true
			}

		case String:
			// bytes or runes
			if r.elem().Kind() == Uint8 || r.elem().Kind() == Int32 {
				return true
			}

		}

	case String:
		// bytes or runes
		if u.Kind() == Slice && (u.elem().Kind() == Uint8 || u.elem().Kind() == Int32) {
			return true
		}

	case Pointer:
		if !r.isNamed() && u.Kind() == Pointer && !u.isNamed() &&
			haveIdenticalUnderlyingType(r.elem(), u.elem(), false) {
			return true
		}

	case Chan:
		if u.Kind() == Chan && r.underlying().ChanDir() == BothDir &&
			(!r.isNamed() || !u.isNamed()) && r.elem() == u.elem() {
			return true
		}
	}

	if haveIdenticalUnderlyingType(r, u, false) {
		return true
	}

	if u.Kind() == Interface && r.Implements(u) {
		return true
	}

	return false

}

func haveIdenticalType(t, u *RawType, compareTags bool) bool {
	if t == u {
		return true
	}
	// Named types use declaration and argument identity, not display names.
	// https://go.dev/ref/spec#Type_identity
	if t.Kind() != u.Kind() || t.isNamed() || u.isNamed() {
		return false
	}
	return haveIdenticalUnderlyingType(t, u, compareTags)
}

func haveIdenticalUnderlyingType(t, u *RawType, compareTags bool) bool {
	t = t.underlying()
	u = u.underlying()
	if t == u {
		return true
	}
	if t.Kind() != u.Kind() {
		return false
	}

	switch t.Kind() {
	case Bool, Int, Int8, Int16, Int32, Int64,
		Uint, Uint8, Uint16, Uint32, Uint64, Uintptr,
		Float32, Float64, Complex64, Complex128, String, UnsafePointer:
		return true
	case Array:
		return t.Len() == u.Len() && haveIdenticalType(t.elem(), u.elem(), compareTags)
	case Chan:
		return t.ChanDir() == u.ChanDir() && haveIdenticalType(t.elem(), u.elem(), compareTags)
	case Interface:
		return (*interfaceType)(unsafe.Pointer(t)).methods.length == 0 &&
			(*interfaceType)(unsafe.Pointer(u)).methods.length == 0
	case Map:
		return haveIdenticalType(t.key(), u.key(), compareTags) &&
			haveIdenticalType(t.elem(), u.elem(), compareTags)
	case Pointer, Slice:
		return haveIdenticalType(t.elem(), u.elem(), compareTags)
	case Struct:
		if t.NumField() != u.NumField() {
			return false
		}
		for i := 0; i < t.NumField(); i++ {
			tf := t.rawField(i)
			uf := u.rawField(i)
			if tf.Name != uf.Name ||
				tf.PkgPath != uf.PkgPath ||
				!haveIdenticalType(tf.Type, uf.Type, compareTags) ||
				compareTags && tf.Tag != uf.Tag ||
				tf.Offset != uf.Offset ||
				tf.Anonymous != uf.Anonymous {
				return false
			}
		}
		return true
	}

	return false
}

// AssignableTo returns whether a value of type t can be assigned to a variable
// of type u.
func (t *RawType) AssignableTo(u Type) bool {
	u_raw := u.(*RawType)
	if t == u_raw {
		return true
	}

	if u.Kind() == Interface {
		// T is an interface type and x implements T.
		u_itf := (*interfaceType)(unsafe.Pointer(u_raw.underlying()))
		return typeImplementsMethodSet(unsafe.Pointer(t), unsafe.Pointer(&u_itf.methods))
	}

	t_named := t.isNamedForAssign()
	u_named := u_raw.isNamedForAssign()
	if t_named && u_named {
		return false
	}
	if t.underlying() == u_raw.underlying() {
		return true
	}

	if t.Kind() == Chan && u_raw.Kind() == Chan {
		t_chan := (*elemType)(unsafe.Pointer(t.underlying()))
		u_chan := (*elemType)(unsafe.Pointer(u_raw.underlying()))
		if t_chan.elem != u_chan.elem {
			return false
		}
		if t_chan.ChanDir() != BothDir {
			return false
		}
		return true
	}

	return false
}

func (t *RawType) Implements(u Type) bool {
	if u.Kind() != Interface {
		panic("reflect: non-interface type passed to Type.Implements")
	}
	u_itf := (*interfaceType)(unsafe.Pointer(u.(*RawType).underlying()))
	return typeImplementsMethodSet(unsafe.Pointer(t), unsafe.Pointer(&u_itf.methods))
}

// typeImplementsMethodSet checks whether the concrete type (identified by its
// typecode pointer) implements the given method set. Both method sets are
// sorted by signature, so comparison is O(n+m).
//
//go:linkname typeImplementsMethodSet runtime.typeImplementsMethodSet
func typeImplementsMethodSet(concreteType, assertedMethodSet unsafe.Pointer) bool {
	if concreteType == nil {
		return false
	}

	itfNumMethod := *(*uintptr)(assertedMethodSet)
	if itfNumMethod == 0 {
		return true
	}
	if (*RawType)(concreteType).ptrtag() != 0 {
		// Tagged pointer types have no methods, and the byte they point to is
		// not a meta byte.
		return false
	}

	// Pull the method set out of the concrete type.
	var methods *methodSet
	metaByte := *(*uint8)(concreteType)
	if metaByte&flagNamed != 0 {
		ct := (*namedType)(concreteType)
		if ct.numMethod&numMethodHasMethodSet == 0 {
			return false
		}
		methods = (*methodSet)(unsafe.Add(unsafe.Pointer(ct), unsafe.Sizeof(*ct)))
	} else if metaByte&kindMask == uint8(Interface) {
		ct := (*interfaceType)(concreteType)
		methods = &ct.methods
	} else if metaByte&kindMask == uint8(Pointer) {
		ct := (*ptrType)(concreteType)
		if ct.numMethod&numMethodHasMethodSet == 0 {
			return false
		}
		if dynamicMethods := dynamicPointerMethods((*RawType)(concreteType)); dynamicMethods != nil {
			return dynamicMethodsImplementMethodSet(dynamicMethods, assertedMethodSet, itfNumMethod)
		}
		methods = &ct.methods
	} else if metaByte&kindMask == uint8(Struct) {
		ct := (*structType)(concreteType)
		if ct.numMethod&numMethodHasMethodSet == 0 {
			return false
		}
		if isDynamicStructType(ct) {
			return dynamicMethodsImplementMethodSet((*dynamicStructType)(concreteType).dynamicMethods, assertedMethodSet, itfNumMethod)
		}
		// For struct types, the method set follows after the variable-length
		// fields array. We need to compute its offset dynamically.
		fieldSize := unsafe.Sizeof(structField{})
		methodsPtr := unsafe.Add(unsafe.Pointer(&ct.fields[0]), uintptr(ct.numField)*fieldSize)
		methods = (*methodSet)(methodsPtr)
	} else {
		return false
	}

	concreteTypePtr := unsafe.Pointer(&methods.signatures)
	concreteTypeEnd := unsafe.Add(concreteTypePtr, uintptr(methods.length)*unsafe.Sizeof(unsafe.Pointer(nil)))

	// Iterate over each method in the interface method set, and check whether
	// the method exists in the method set of the concrete type.
	// Both method sets are sorted, so we can use a linear scan.
	assertedTypePtr := unsafe.Add(assertedMethodSet, unsafe.Sizeof(uintptr(0)))
	assertedTypeEnd := unsafe.Add(assertedTypePtr, itfNumMethod*unsafe.Sizeof(unsafe.Pointer(nil)))
	for assertedTypePtr != assertedTypeEnd {
		assertedMethod := *(*unsafe.Pointer)(assertedTypePtr)

		for {
			if concreteTypePtr == concreteTypeEnd {
				return false
			}
			concreteMethod := *(*unsafe.Pointer)(concreteTypePtr)
			concreteTypePtr = unsafe.Add(concreteTypePtr, unsafe.Sizeof(unsafe.Pointer(nil)))
			if concreteMethod == assertedMethod {
				break
			}
		}

		assertedTypePtr = unsafe.Add(assertedTypePtr, unsafe.Sizeof(unsafe.Pointer(nil)))
	}

	return true
}

// Comparable returns whether values of this type can be compared to each other.
func (t *RawType) Comparable() bool {
	if t.ptrtag() != 0 {
		// Tagged pointer types are pointers, which are always comparable.
		return true
	}
	return (t.meta & flagComparable) == flagComparable
}

// isBinary returns if the hashmapAlgorithmBinary functions can be used on this type
func (t *RawType) isBinary() bool {
	if t.ptrtag() != 0 {
		// Tagged pointer types are pointers, which are always binary.
		return true
	}
	return (t.meta & flagIsBinary) == flagIsBinary
}

func (t *RawType) ChanDir() ChanDir {
	if t.Kind() != Chan {
		panic(errTypeChanDir)
	}

	dir := int((*elemType)(unsafe.Pointer(t.underlying())).numMethod)

	// nummethod is overloaded for channel to store channel direction
	return ChanDir(dir)
}

func (t *RawType) funcDescriptor() *funcType {
	return (*funcType)(unsafe.Pointer(t.underlying()))
}

func (t *RawType) NumIn() int {
	if t.Kind() != Func {
		panic(TypeError{"NumIn"})
	}
	return int(t.funcDescriptor().numIn)
}

func (t *RawType) NumOut() int {
	if t.Kind() != Func {
		panic(TypeError{"NumOut"})
	}
	return int(t.funcDescriptor().numOut &^ funcTypeVariadic)
}

func (t *RawType) IsVariadic() bool {
	if t.Kind() != Func {
		panic(TypeError{"IsVariadic"})
	}
	return t.funcDescriptor().numOut&funcTypeVariadic != 0
}

func (t *RawType) In(i int) Type {
	if t.Kind() != Func {
		panic(TypeError{"In"})
	}
	ft := t.funcDescriptor()
	numIn := int(ft.numIn)
	if i < 0 || i >= numIn {
		panic("reflect: Type.In: index out of range")
	}
	inOut := unsafe.Slice((**RawType)(unsafe.Pointer(&ft.inOut)), numIn)
	return inOut[i]
}

func (t *RawType) Out(i int) Type {
	if t.Kind() != Func {
		panic(TypeError{"Out"})
	}
	ft := t.funcDescriptor()
	numIn := int(ft.numIn)
	numOut := int(ft.numOut &^ funcTypeVariadic)
	if i < 0 || i >= numOut {
		panic("reflect: Type.Out: index out of range")
	}
	out := unsafe.Add(unsafe.Pointer(&ft.inOut), uintptr(numIn)*unsafe.Sizeof(ft.ptrTo))
	return unsafe.Slice((**RawType)(out), numOut)[i]
}

func (t *RawType) NumMethod() int {
	if t.isNamed() {
		return int((*namedType)(unsafe.Pointer(t)).numMethod & ^uint16(numMethodHasMethodSet))
	}
	if t.ptrtag() != 0 {
		return 0
	}
	switch t.Kind() {
	case Pointer:
		return int((*ptrType)(unsafe.Pointer(t)).numMethod & ^uint16(numMethodHasMethodSet))
	case Struct:
		return int((*structType)(unsafe.Pointer(t)).numMethod & ^uint16(numMethodHasMethodSet))
	case Interface:
		return int((*interfaceType)(unsafe.Pointer(t.underlying())).methods.length)
	}

	// Other types have no methods attached.  Note we don't panic here.
	return 0
}

func (t *RawType) getMethodSet() *methodSet {
	if t.isNamed() {
		typ := (*namedType)(unsafe.Pointer(t))
		if typ.numMethod&numMethodHasMethodSet == 0 {
			return nil
		}
		return (*methodSet)(unsafe.Add(unsafe.Pointer(typ), unsafe.Sizeof(*typ)))
	}
	if t.ptrtag() != 0 {
		return nil
	}
	switch t.Kind() {
	case Interface:
		return &(*interfaceType)(unsafe.Pointer(t.underlying())).methods
	case Pointer:
		typ := (*ptrType)(unsafe.Pointer(t))
		if typ.numMethod&numMethodHasMethodSet == 0 {
			return nil
		}
		if dynamicPointerMethods(t) != nil {
			return nil
		}
		return &typ.methods
	case Struct:
		typ := (*structType)(unsafe.Pointer(t))
		if typ.numMethod&numMethodHasMethodSet == 0 {
			return nil
		}
		if isDynamicStructType(typ) {
			return nil
		}
		fieldSize := unsafe.Sizeof(structField{})
		return (*methodSet)(unsafe.Add(unsafe.Pointer(&typ.fields[0]), uintptr(typ.numField)*fieldSize))
	default:
		return nil
	}
}

func methodSetEntry(methods *methodSet, i int) methodEntry {
	ptrSize := unsafe.Sizeof(unsafe.Pointer(nil))
	signatures := unsafe.Pointer(&methods.signatures)
	count := uintptr(methods.length)
	return methodEntry{
		signature: *(*unsafe.Pointer)(unsafe.Add(signatures, uintptr(i)*ptrSize)),
		name:      *(**byte)(unsafe.Add(signatures, (count+uintptr(i))*ptrSize)),
		typ:       *(**RawType)(unsafe.Add(signatures, (2*count+uintptr(i))*ptrSize)),
		fn:        *(*uintptr)(unsafe.Add(signatures, (3*count+uintptr(i))*ptrSize)),
	}
}

func dynamicMethodsImplementMethodSet(methods []dynamicMethod, assertedMethodSet unsafe.Pointer, itfNumMethod uintptr) bool {
	assertedTypePtr := unsafe.Add(assertedMethodSet, unsafe.Sizeof(uintptr(0)))
	assertedTypeEnd := unsafe.Add(assertedTypePtr, itfNumMethod*unsafe.Sizeof(unsafe.Pointer(nil)))
	for assertedTypePtr != assertedTypeEnd {
		assertedMethod := *(*unsafe.Pointer)(assertedTypePtr)
		found := false
		for _, method := range methods {
			if method.source.signature == assertedMethod {
				found = true
				break
			}
		}
		if !found {
			return false
		}
		assertedTypePtr = unsafe.Add(assertedTypePtr, unsafe.Sizeof(unsafe.Pointer(nil)))
	}
	return true
}

func isDynamicStructType(typ *structType) bool {
	return typ.ptrTo == (*RawType)(unsafe.Add(unsafe.Pointer(&typ.RawType), 1))
}

func (t *RawType) dynamicMethods() []dynamicMethod {
	if t.ptrtag() != 0 || t.isNamed() {
		return nil
	}
	switch t.Kind() {
	case Struct:
		if typ := (*structType)(unsafe.Pointer(t)); isDynamicStructType(typ) {
			return (*dynamicStructType)(unsafe.Pointer(t)).dynamicMethods
		}
	case Pointer:
		return dynamicPointerMethods(t)
	}
	return nil
}

func dynamicPointerMethods(typ *RawType) []dynamicMethod {
	if typ.ptrtag() != 0 || typ.isNamed() {
		return nil
	}
	elem := (*ptrType)(unsafe.Pointer(typ)).elem
	if elem == nil || elem.ptrtag() != 0 || elem.isNamed() || elem.Kind() != Struct {
		return nil
	}
	if st := (*structType)(unsafe.Pointer(elem)); isDynamicStructType(st) {
		return (*dynamicStructType)(unsafe.Pointer(elem)).dynamicMethods
	}
	return nil
}

func methodName(entry methodEntry) (name, pkgPath, pkgName string) {
	if entry.name == nil {
		return "", "", ""
	}
	ptr := unsafe.Pointer(entry.name)
	pkgPath = readStringZ(ptr)
	ptr = unsafe.Add(ptr, uintptr(len(pkgPath)+1))
	pkgName = readStringZ(ptr)
	ptr = unsafe.Add(ptr, uintptr(len(pkgName)+1))
	return readStringZ(ptr), pkgPath, pkgName
}

func isExportedMethod(entry methodEntry) bool {
	name, pkgPath, _ := methodName(entry)
	return name != "" && pkgPath == ""
}

func (t *RawType) Method(i int) MethodInfo {
	if i < 0 || i >= t.NumMethod() {
		if t.Kind() == Interface {
			return MethodInfo{}
		}
		panic("reflect: Method index out of range")
	}
	if methods := t.dynamicMethods(); methods != nil {
		return methods[i].info(t, i)
	}
	methods := t.getMethodSet()
	if methods == nil {
		panic("reflect: method metadata is unavailable")
	}
	isInterface := t.Kind() == Interface
	index := 0
	for j := 0; j < int(methods.length); j++ {
		entry := methodSetEntry(methods, j)
		if !isInterface && !isExportedMethod(entry) {
			continue
		}
		if index == i {
			name, pkgPath, _ := methodName(entry)
			return MethodInfo{
				Name:    name,
				PkgPath: pkgPath,
				Type:    entry.typ,
				Func:    methodFunc(entry),
				Index:   i,
			}
		}
		index++
	}
	return MethodInfo{Index: i}
}

func (t *RawType) MethodByName(name string) (MethodInfo, bool) {
	if methods := t.dynamicMethods(); methods != nil {
		for i, method := range methods {
			entryName, _, _ := methodName(method.source)
			if entryName == name {
				return method.info(t, i), true
			}
		}
		return MethodInfo{}, false
	}
	methods := t.getMethodSet()
	if methods == nil {
		if t.NumMethod() != 0 {
			panic("reflect: method metadata is unavailable")
		}
		return MethodInfo{}, false
	}
	isInterface := t.Kind() == Interface
	index := 0
	for j := 0; j < int(methods.length); j++ {
		entry := methodSetEntry(methods, j)
		if !isInterface && !isExportedMethod(entry) {
			continue
		}
		entryName, pkgPath, _ := methodName(entry)
		if entryName == name {
			return MethodInfo{
				Name:    entryName,
				PkgPath: pkgPath,
				Type:    entry.typ,
				Func:    methodFunc(entry),
				Index:   index,
			}, true
		}
		index++
	}
	return MethodInfo{}, false
}

type MethodInfo struct {
	Name    string
	PkgPath string
	Type    *RawType
	Func    Value
	Index   int
}

func methodFunc(entry methodEntry) Value {
	if entry.value.IsValid() {
		return entry.value
	}
	if entry.fn == 0 {
		return Value{}
	}
	header := &funcHeader{Code: unsafe.Pointer(entry.fn)}
	return Value{
		typecode: entry.typ,
		value:    unsafe.Pointer(header),
		flags:    valueFlagExported,
	}
}

// Read and return a null terminated string starting from data.
func readStringZ(data unsafe.Pointer) string {
	start := data
	var len uintptr
	for *(*byte)(data) != 0 {
		len++
		data = unsafe.Add(data, 1) // C: data++
	}

	return unsafe.String((*byte)(start), len)
}

func (t *RawType) name() string {
	ntype := (*namedType)(unsafe.Pointer(t))
	// The name follows after the fixed fields (and optionally the method set).
	ptr := unsafe.Add(unsafe.Pointer(ntype), unsafe.Sizeof(*ntype))
	if ntype.numMethod&numMethodHasMethodSet != 0 {
		ms := (*methodSet)(ptr)
		// Skip past the length field and method entries.
		ptr = unsafe.Add(ptr, unsafe.Sizeof(uintptr(0))+4*uintptr(ms.length)*unsafe.Sizeof(unsafe.Pointer(nil)))
	}
	return readStringZ(ptr)
}

func (t *RawType) Name() string {
	if t.isNamed() {
		name := t.name()
		for i := 0; i < len(name); i++ {
			if name[i] == '.' {
				return name[i+1:]
			}
		}
		panic("corrupt name data")
	}

	if kind := t.Kind(); kind < UnsafePointer {
		return t.Kind().String()
	} else if kind == UnsafePointer {
		return "Pointer"
	}

	return ""
}

func (t *RawType) Key() Type {
	return t.key()
}

// OverflowComplex reports whether the complex128 x cannot be represented by type t.
// It panics if t's Kind is not Complex64 or Complex128.
func (t RawType) OverflowComplex(x complex128) bool {
	k := t.Kind()
	switch k {
	case Complex64:
		return overflowFloat32(real(x)) || overflowFloat32(imag(x))
	case Complex128:
		return false
	}
	panic("reflect: OverflowComplex of non-complex type")
}

// OverflowFloat reports whether the float64 x cannot be represented by type t.
// It panics if t's Kind is not Float32 or Float64.
func (t RawType) OverflowFloat(x float64) bool {
	k := t.Kind()
	switch k {
	case Float32:
		return overflowFloat32(x)
	case Float64:
		return false
	}
	panic("reflect: OverflowFloat of non-float type")
}

// OverflowInt reports whether the int64 x cannot be represented by type t.
// It panics if t's Kind is not Int, Int8, Int16, Int32, or Int64.
func (t RawType) OverflowInt(x int64) bool {
	k := t.Kind()
	switch k {
	case Int, Int8, Int16, Int32, Int64:
		bitSize := t.Size() * 8
		trunc := (x << (64 - bitSize)) >> (64 - bitSize)
		return x != trunc
	}
	panic("reflect: OverflowInt of non-int type")
}

// OverflowUint reports whether the uint64 x cannot be represented by type t.
// It panics if t's Kind is not Uint, Uintptr, Uint8, Uint16, Uint32, or Uint64.
func (t RawType) OverflowUint(x uint64) bool {
	k := t.Kind()
	switch k {
	case Uint, Uintptr, Uint8, Uint16, Uint32, Uint64:
		bitSize := t.Size() * 8
		trunc := (x << (64 - bitSize)) >> (64 - bitSize)
		return x != trunc
	}
	panic("reflect: OverflowUint of non-uint type")
}

func (t *RawType) PkgPath() string {
	if t.isNamed() {
		ntype := (*namedType)(unsafe.Pointer(t))
		return readStringZ(unsafe.Pointer(ntype.pkg))
	}

	return ""
}

func (t *RawType) FieldByName(name string) (StructField, bool) {
	if t.Kind() != Struct {
		panic(errTypeFieldByName)
	}

	field, index, ok := t.rawFieldByNameFunc(func(n string) bool { return n == name })
	if !ok {
		return StructField{}, false
	}

	return StructField{
		Name:      field.Name,
		PkgPath:   field.PkgPath,
		Type:      field.Type, // note: converts RawType to Type
		Tag:       field.Tag,
		Anonymous: field.Anonymous,
		Offset:    field.Offset,
		Index:     index,
	}, true
}

func (t *RawType) FieldByNameFunc(match func(string) bool) (StructField, bool) {
	if t.Kind() != Struct {
		panic(TypeError{"FieldByNameFunc"})
	}

	field, index, ok := t.rawFieldByNameFunc(match)
	if !ok {
		return StructField{}, false
	}

	return StructField{
		Name:      field.Name,
		PkgPath:   field.PkgPath,
		Type:      field.Type, // note: converts RawType to Type
		Tag:       field.Tag,
		Anonymous: field.Anonymous,
		Offset:    field.Offset,
		Index:     index,
	}, true
}

func (t *RawType) FieldByIndex(index []int) StructField {
	if t.Kind() != Struct {
		panic(errTypeFieldByIndex)
	}
	if len(index) == 0 {
		return StructField{Type: t}
	}

	ftype := t
	var field rawStructField

	for _, n := range index {
		structOrPtrToStruct := ftype.Kind() == Struct || (ftype.Kind() == Pointer && ftype.elem().Kind() == Struct)
		if !structOrPtrToStruct {
			panic(errTypeFieldByIndex)
		}

		if ftype.Kind() == Pointer {
			ftype = ftype.elem()
		}

		field = ftype.rawField(n)
		ftype = field.Type
	}

	return StructField{
		Name:      field.Name,
		PkgPath:   field.PkgPath,
		Type:      field.Type, // note: converts RawType to Type
		Tag:       field.Tag,
		Anonymous: field.Anonymous,
		Offset:    field.Offset,
		Index:     index,
	}
}

// A StructField describes a single field in a struct.
// This must be kept in sync with [reflect.StructField].
type StructField struct {
	// Name indicates the field name.
	Name string

	// PkgPath is the package path where the struct containing this field is
	// declared for unexported fields, or the empty string for exported fields.
	PkgPath string

	Type      Type
	Tag       StructTag // field tag string
	Offset    uintptr
	Index     []int // index sequence for Type.FieldByIndex
	Anonymous bool
}

// IsExported reports whether the field is exported.
func (f StructField) IsExported() bool {
	return f.PkgPath == ""
}

// rawStructField is the same as StructField but with the Type member replaced
// with RawType. For internal use only. Avoiding this conversion to the Type
// interface improves code size in many cases.
type rawStructField struct {
	Name      string
	PkgPath   string
	Type      *RawType
	Tag       StructTag
	Offset    uintptr
	Anonymous bool
}

// A StructTag is the tag string in a struct field.
type StructTag string

// TODO: it would be feasible to do the key/value splitting at compile time,
// avoiding the code size cost of doing it at runtime

// Get returns the value associated with key in the tag string.
func (tag StructTag) Get(key string) string {
	v, _ := tag.Lookup(key)
	return v
}

// Lookup returns the value associated with key in the tag string.
func (tag StructTag) Lookup(key string) (value string, ok bool) {
	for tag != "" {
		// Skip leading space.
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}

		// Scan to colon. A space, a quote or a control character is a syntax error.
		// Strictly speaking, control chars include the range [0x7f, 0x9f], not just
		// [0x00, 0x1f], but in practice, we ignore the multi-byte control characters
		// as it is simpler to inspect the tag's bytes than the tag's runes.
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := string(tag[:i])
		tag = tag[i+1:]

		// Scan quoted string to find value.
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		qvalue := string(tag[:i+1])
		tag = tag[i+1:]

		if key == name {
			value, err := unquote(qvalue)
			if err != nil {
				break
			}
			return value, true
		}
	}
	return "", false
}

// TypeError is the error that is used in a panic when invoking a method on a
// type that is not applicable to that type.
type TypeError struct {
	Method string
}

func (e *TypeError) Error() string {
	return "reflect: call of reflect.Type." + e.Method + " on invalid type"
}

func align(offset uintptr, alignment uintptr) uintptr {
	return (offset + alignment - 1) &^ (alignment - 1)
}

func ChanOf(dir ChanDir, t Type) Type {
	elem := t.(*RawType)
	lookupKey := cacheKey{kind: Chan, t1: elem, extra: uintptr(dir)}
	if typ := loadCachedType(lookupKey); typ != nil {
		return typ
	}

	if uint64(elem.Size()) >= 1<<16 {
		panic("reflect.ChanOf: element size too large")
	}
	switch dir {
	case RecvDir, SendDir, BothDir:
	default:
		panic("reflect.ChanOf: invalid dir")
	}

	for _, typ := range unsafe.Slice(chanTypeLinks, chanTypeLinksLen) {
		candidate := (*elemType)(unsafe.Pointer(typ))
		if candidate.elem == elem && ChanDir(candidate.numMethod) == dir {
			return loadOrStoreCachedType(lookupKey, typ)
		}
	}

	typ := &elemType{
		RawType:   RawType{meta: uint8(Chan) | flagComparable | flagIsBinary},
		numMethod: uint16(dir),
		elem:      elem,
	}
	typ.ptrTo = (*RawType)(unsafe.Add(unsafe.Pointer(&typ.RawType), 1))
	return loadOrStoreCachedType(lookupKey, &typ.RawType)
}

func ArrayOf(n int, t Type) Type {
	if n < 0 {
		panic("reflect: negative length passed to ArrayOf")
	}

	elemType := t.(*RawType)
	elemSize := elemType.Size()
	if elemSize != 0 && uintptr(n) > ^uintptr(0)/elemSize {
		panic("reflect.ArrayOf: array size would exceed virtual address space")
	}

	lookupKey := cacheKey{kind: Array, t1: elemType, extra: uintptr(n)}
	if typ := loadCachedType(lookupKey); typ != nil {
		return typ
	}

	for _, typ := range unsafe.Slice(arrayTypeLinks, arrayTypeLinksLen) {
		candidate := (*arrayType)(unsafe.Pointer(typ))
		if candidate.elem == elemType && candidate.arrayLen == uintptr(n) {
			return loadOrStoreCachedType(lookupKey, typ)
		}
	}

	meta := uint8(Array)
	if elemType.Comparable() {
		meta |= flagComparable
	}
	if elemType.isBinary() {
		meta |= flagIsBinary
	}
	typ := &arrayType{
		RawType:  RawType{meta: meta},
		elem:     elemType,
		arrayLen: uintptr(n),
		slicePtr: SliceOf(elemType).(*RawType),
		layout:   elemType.gcLayout(),
	}
	typ.ptrTo = (*RawType)(unsafe.Add(unsafe.Pointer(&typ.RawType), 1))
	return loadOrStoreCachedType(lookupKey, &typ.RawType)
}

func StructOf(fields []StructField) Type {
	if uint(len(fields)) > uint(^uint16(0)) {
		panic("reflect.StructOf: too many fields")
	}

	rawFields := make([]rawStructField, len(fields))
	fieldNames := make(map[string]struct{}, len(fields))
	var size uintptr
	var alignment uintptr = 1
	var pkgpath string
	pkgpathSet := false
	hasUnexported := false
	comparable := true
	for i, field := range fields {
		if field.Name == "" {
			panic("reflect.StructOf: field " + itoa.Itoa(i) + " has no name")
		}
		if !isValidFieldName(field.Name) {
			panic("reflect.StructOf: field " + itoa.Itoa(i) + " has invalid name")
		}
		if field.Type == nil {
			panic("reflect.StructOf: field " + itoa.Itoa(i) + " has no type")
		}
		if field.Anonymous && field.PkgPath != "" {
			panic("reflect.StructOf: field \"" + field.Name + "\" is anonymous but has PkgPath set")
		}
		if field.PkgPath == "" && (field.Name[0] == '_' || 'a' <= field.Name[0] && field.Name[0] <= 'z') {
			panic("reflect.StructOf: field \"" + field.Name + "\" is unexported but missing PkgPath")
		}
		if _, ok := fieldNames[field.Name]; ok && field.Name != "_" {
			panic("reflect.StructOf: duplicate field " + field.Name)
		}
		fieldNames[field.Name] = struct{}{}

		fieldType := field.Type.(*RawType)
		if field.Anonymous {
			if fieldType.Kind() == Pointer {
				elemKind := fieldType.elem().Kind()
				if elemKind == Pointer || elemKind == Interface {
					panic("reflect.StructOf: illegal embedded field type " + fieldType.String())
				}
			}
		}

		if field.PkgPath != "" {
			hasUnexported = true
			if !pkgpathSet {
				pkgpath = field.PkgPath
				pkgpathSet = true
			} else if pkgpath != field.PkgPath {
				panic("reflect.StructOf: fields with different PkgPath " + pkgpath + " and " + field.PkgPath)
			}
		}

		fieldAlignment := uintptr(fieldType.Align())
		offset := align(size, fieldAlignment)
		if offset < size {
			panic("reflect.StructOf: struct size would exceed virtual address space")
		}
		size = offset + fieldType.Size()
		if size < offset || uint64(size) > uint64(^uint32(0)) {
			panic("reflect.StructOf: struct size would exceed virtual address space")
		}
		if fieldAlignment > alignment {
			alignment = fieldAlignment
		}
		comparable = comparable && fieldType.Comparable()
		rawFields[i] = rawStructField{
			Name:      field.Name,
			PkgPath:   field.PkgPath,
			Type:      fieldType,
			Tag:       field.Tag,
			Offset:    offset,
			Anonymous: field.Anonymous,
		}
	}

	alignedSize := align(size, alignment)
	if alignedSize < size || uint64(alignedSize) > uint64(^uint32(0)) {
		panic("reflect.StructOf: struct size would exceed virtual address space")
	}
	size = alignedSize

	hash := hashStructFields(rawFields)
	match := func(entry any) bool { return structTypeMatches(entry.(*RawType), rawFields) }
	if typ, ok := loadHashCache(&structLookupCache, hash, match); ok {
		return typ.(*RawType)
	}
	for _, typ := range unsafe.Slice(structTypeLinks, structTypeLinksLen) {
		if structTypeMatches(typ, rawFields) {
			return loadOrStoreHashCache(&structLookupCache, hash, match, typ).(*RawType)
		}
	}

	dynamic := &dynamicStructType{
		structType: structType{
			RawType:  RawType{meta: uint8(Struct)},
			size:     uint32(size),
			numField: uint16(len(rawFields)),
		},
		dynamicFields: make([]structField, len(rawFields)),
		fieldData:     make([]string, len(rawFields)),
	}
	concreteMethods := false
	for i, field := range rawFields {
		if !field.Anonymous {
			continue
		}
		sourceIsInterface := field.Type.Kind() == Interface
		hasMethods := embeddedTypeHasMethods(field.Type)
		hasPointerMethods := !sourceIsInterface && field.Type.Kind() != Pointer && pointerTo(field.Type) != nil && pointerTo(field.Type).NumMethod() != 0
		if !hasMethods && !hasPointerMethods {
			continue
		}
		if !sourceIsInterface {
			if hasMethods && i != 0 {
				panic("reflect: embedded type with methods not implemented if type is not first field")
			}
			if hasMethods && len(rawFields) > 1 && field.Type.Kind() == Pointer {
				panic("reflect: embedded type with methods not implemented if there is more than one field")
			}
			if len(rawFields) > 1 && isDirectIface(field.Type) {
				panic("reflect: embedded type with methods not implemented for non-pointer type")
			}
			if !hasMethods {
				continue
			}
			concreteMethods = true
		} else if concreteMethods {
			panic("reflect.StructOf: embedded type with methods not implemented")
		}
		for methodIndex := 0; methodIndex < field.Type.NumMethod(); methodIndex++ {
			sourceEntry := field.Type.methodEntry(methodIndex)
			if !isExportedMethod(sourceEntry) {
				panic("reflect: embedded interface with unexported method(s) not implemented")
			}
			dynamic.dynamicMethods = append(dynamic.dynamicMethods, dynamicMethod{
				source:      sourceEntry,
				fieldIndex:  i,
				isInterface: sourceIsInterface,
			})
		}
	}
	if len(dynamic.dynamicMethods) != 0 {
		if len(dynamic.dynamicMethods) >= numMethodHasMethodSet {
			panic("reflect.StructOf: too many methods")
		}
		for i, method := range dynamic.dynamicMethods {
			name, _, _ := methodName(method.source)
			j := i
			for j > 0 {
				previous, _, _ := methodName(dynamic.dynamicMethods[j-1].source)
				if previous == name {
					panic("reflect.StructOf: embedded types with overlapping methods not implemented")
				}
				if previous < name {
					break
				}
				dynamic.dynamicMethods[j] = dynamic.dynamicMethods[j-1]
				j--
			}
			dynamic.dynamicMethods[j] = method
		}
		dynamic.numMethod = uint16(len(dynamic.dynamicMethods)) | numMethodHasMethodSet
	}
	if comparable {
		dynamic.meta |= flagComparable
	}
	if hasUnexported {
		dynamic.pkgpathData = pkgpath + "\x00"
		dynamic.pkgpath = unsafe.StringData(dynamic.pkgpathData)
	}
	for i, field := range rawFields {
		var flags byte
		if field.Anonymous {
			flags |= structFieldFlagAnonymous | structFieldFlagIsEmbedded
		}
		if field.Tag != "" {
			flags |= structFieldFlagHasTag
		}
		if field.PkgPath == "" {
			flags |= structFieldFlagIsExported
		}
		data := []byte{flags}
		data = appendUvarint(data, field.Offset)
		data = append(data, field.Name...)
		data = append(data, 0)
		if field.Tag != "" {
			data = appendUvarint(data, uintptr(len(field.Tag)))
			data = append(data, field.Tag...)
		}
		dynamic.fieldData[i] = string(data)
		dynamic.dynamicFields[i] = structField{
			fieldType: field.Type,
			data:      unsafe.Pointer(unsafe.StringData(dynamic.fieldData[i])),
		}
	}
	dynamic.layout, dynamic.layoutData = makeStructGCLayout(rawFields, size)
	dynamic.ptrTo = (*RawType)(unsafe.Add(unsafe.Pointer(&dynamic.RawType), 1))
	return loadOrStoreHashCache(&structLookupCache, hash, match, &dynamic.RawType).(*RawType)
}

func isValidFieldName(name string) bool {
	for i, r := range name {
		if i == 0 && !(r == '_' || unicode.IsLetter(r)) {
			return false
		}
		if !(r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return name != ""
}

func appendUvarint(buf []byte, value uintptr) []byte {
	for value >= 0x80 {
		buf = append(buf, byte(value)|0x80)
		value >>= 7
	}
	return append(buf, byte(value))
}

func embeddedTypeHasMethods(typ *RawType) bool {
	if typ.NumMethod() != 0 {
		return true
	}
	return typ.Kind() == Pointer && typ.elem().NumMethod() != 0
}

func (t *RawType) methodEntry(i int) methodEntry {
	if methods := t.dynamicMethods(); methods != nil {
		info := methods[i].info(t, i)
		return methodEntry{signature: methods[i].source.signature, name: methods[i].source.name, typ: info.Type, value: info.Func}
	}
	methods := t.getMethodSet()
	if methods == nil {
		panic("reflect: method metadata is unavailable")
	}

	index := 0
	for j := 0; j < int(methods.length); j++ {
		entry := methodSetEntry(methods, j)
		if t.Kind() != Interface && !isExportedMethod(entry) {
			continue
		}
		if index == i {
			return entry
		}
		index++
	}
	panic("reflect: Method index out of range")
}

func (m dynamicMethod) funcType(receiver *RawType) *RawType {
	ft := m.source.typ.funcDescriptor()
	numIn, numOut := int(ft.numIn), int(ft.numOut&^funcTypeVariadic)
	inOut := unsafe.Slice((**RawType)(unsafe.Pointer(&ft.inOut)), numIn+numOut)
	in := inOut[:numIn]
	if !m.isInterface {
		in = in[1:]
	}
	if receiver != nil {
		if len(in) == int(^uint8(0)) {
			panic("reflect: too many inputs for method type")
		}
		in = append([]*RawType{receiver}, in...)
	}
	return funcOf(in, inOut[numIn:], ft.numOut&funcTypeVariadic != 0)
}

func (m dynamicMethod) info(receiver *RawType, index int) MethodInfo {
	typ := m.funcType(receiver)
	callback := func(args []Value) []Value { return m.call(args[0], args[1:]) }
	header := (*funcHeader)(unsafe.Pointer(&callback))
	name, pkgPath, _ := methodName(m.source)
	return MethodInfo{
		Name:    name,
		PkgPath: pkgPath,
		Type:    typ,
		Func:    MakeFunc(typ, header.Context, header.Code),
		Index:   index,
	}
}

func isDirectIface(typ *RawType) bool {
	switch typ.Kind() {
	case Pointer, Chan, Map, Func, UnsafePointer:
		return true
	case Array:
		return typ.Len() == 1 && isDirectIface(typ.elem())
	case Struct:
		return typ.NumField() == 1 && isDirectIface(typ.rawField(0).Type)
	default:
		return false
	}
}

func (m dynamicMethod) call(receiver Value, args []Value) []Value {
	if m.isInterface {
		panic("reflect: StructOf does not support methods of embedded interfaces")
	}
	if receiver.Kind() == Pointer {
		receiver = receiver.Elem()
	}
	field := receiver.Field(m.fieldIndex)
	function := methodFunc(m.source)
	args = append([]Value{field}, args...)
	if m.source.typ.IsVariadic() {
		return function.CallSlice(args)
	}
	return function.Call(args)
}

func structTypeMatches(typ *RawType, fields []rawStructField) bool {
	if typ.Kind() != Struct || typ.NumField() != len(fields) {
		return false
	}
	for i, field := range fields {
		candidate := typ.rawField(i)
		if candidate.Name != field.Name ||
			candidate.PkgPath != field.PkgPath ||
			candidate.Type != field.Type ||
			candidate.Tag != field.Tag ||
			candidate.Anonymous != field.Anonymous {
			return false
		}
	}
	return true
}

func hashString(seed uintptr, s string) uintptr {
	return memhash(unsafe.Pointer(unsafe.StringData(s)), seed, uintptr(len(s)))
}

func hashStructFields(fields []rawStructField) uintptr {
	h := uintptr(len(fields))
	for _, field := range fields {
		h = hashString(h, field.Name)
		h = hashString(h, field.PkgPath)
		h = memhash(unsafe.Pointer(&field.Type), h, unsafe.Sizeof(field.Type))
		h = hashString(h, string(field.Tag))
		if field.Anonymous {
			h ^= 1
		}
	}
	return h
}

func makeStructGCLayout(fields []rawStructField, size uintptr) (unsafe.Pointer, []byte) {
	hasPointers := false
	for _, field := range fields {
		if field.Type.gcLayout() != gclayout.NoPtrs.AsPtr() {
			hasPointers = true
			break
		}
	}
	if !hasPointers {
		return gclayout.NoPtrs.AsPtr(), nil
	}

	pointerAlign := unsafe.Alignof(uintptr(0))
	bitmapLen := size / pointerAlign
	bitmap := make([]byte, (bitmapLen+7)/8)
	for _, field := range fields {
		addTypeToGCBitmap(bitmap, field.Offset, field.Type)
	}

	hasPointers = false
	for _, bits := range bitmap {
		hasPointers = hasPointers || bits != 0
	}
	if !hasPointers {
		return gclayout.NoPtrs.AsPtr(), nil
	}

	layoutAlign := pointerAlign
	if layoutAlign < 2 {
		layoutAlign = 2
	}
	headerSize := unsafe.Sizeof(uintptr(0))
	storage := make([]byte, layoutAlign-1+headerSize+uintptr(len(bitmap)))
	base := uintptr(unsafe.Pointer(unsafe.SliceData(storage)))
	layoutAddr := align(base, layoutAlign)
	layout := unsafe.Pointer(layoutAddr)
	*(*uintptr)(layout) = bitmapLen
	copy(unsafe.Slice((*byte)(unsafe.Add(layout, headerSize)), len(bitmap)), bitmap)
	return layout, storage
}

func addTypeToGCBitmap(bitmap []byte, offset uintptr, typ *RawType) {
	if typ.gcLayout() == gclayout.NoPtrs.AsPtr() {
		return
	}
	typ = typ.underlying()
	switch typ.Kind() {
	case String, UnsafePointer, Chan, Pointer, Map, Slice:
		setGCBitmapBit(bitmap, offset)
	case Interface, Func:
		setGCBitmapBit(bitmap, offset)
		setGCBitmapBit(bitmap, offset+unsafe.Sizeof(uintptr(0)))
	case Array:
		elem := typ.elem()
		elemSize := elem.Size()
		for i := 0; i < typ.Len(); i++ {
			addTypeToGCBitmap(bitmap, offset+uintptr(i)*elemSize, elem)
		}
	case Struct:
		for i := 0; i < typ.NumField(); i++ {
			field := typ.rawField(i)
			addTypeToGCBitmap(bitmap, offset+field.Offset, field.Type)
		}
	}
}

func setGCBitmapBit(bitmap []byte, offset uintptr) {
	bit := offset / unsafe.Alignof(uintptr(0))
	bitmap[bit/8] |= 1 << (bit % 8)
}

func MapOf(key, value Type) Type {
	keyType := key.(*RawType)
	if !keyType.Comparable() {
		panic("reflect.MapOf: invalid key type " + keyType.String())
	}
	valueType := value.(*RawType)
	lookupKey := cacheKey{kind: Map, t1: keyType, t2: valueType}
	if typ := loadCachedType(lookupKey); typ != nil {
		return typ
	}

	for _, typ := range unsafe.Slice(mapTypeLinks, mapTypeLinksLen) {
		candidate := (*mapType)(unsafe.Pointer(typ))
		if candidate.key == keyType && candidate.elem == valueType {
			return loadOrStoreCachedType(lookupKey, typ)
		}
	}

	keySize := keyType.Size()
	valueSize := valueType.Size()
	keySlotSize := keySize
	if keySize > hashmap.MaxInlineKeySize {
		keySlotSize = unsafe.Sizeof(unsafe.Pointer(nil))
	}
	valueSlotSize := valueSize
	if valueSize > hashmap.MaxInlineValueSize {
		valueSlotSize = unsafe.Sizeof(unsafe.Pointer(nil))
	}
	typ := &mapType{
		RawType: RawType{meta: uint8(Map)},
		elem:    valueType,
		key:     keyType,
		layout: &hashmap.Layout{
			// TODO: precise bucket layout
			BucketLayout: gclayout.Conservative.AsPtr(),
			KeyLayout:    keyType.gcLayout(),
			ValueLayout:  valueType.gcLayout(),
			BucketSize: hashmap.BucketHeaderSize +
				hashmap.BucketSlots*keySlotSize +
				hashmap.BucketSlots*valueSlotSize,
			KeySlotSize:   keySlotSize,
			ValueSlotSize: valueSlotSize,
			KeySize:       keySize,
			ValueSize:     valueSize,
			Hash:          keyType.hashFunc(),
			Equal:         keyType.equalFunc(),
		},
	}
	typ.ptrTo = (*RawType)(unsafe.Add(unsafe.Pointer(&typ.RawType), 1))
	return loadOrStoreCachedType(lookupKey, &typ.RawType)
}

func FuncOf(in, out []Type, variadic bool) Type {
	if variadic && (len(in) == 0 || in[len(in)-1].Kind() != Slice) {
		panic("reflect.FuncOf: last arg of variadic func must be slice")
	}
	if len(in)+len(out) > 128 {
		panic("reflect.FuncOf: too many arguments")
	}

	rawIn := make([]*RawType, len(in))
	for i, typ := range in {
		rawIn[i] = typ.(*RawType)
	}
	rawOut := make([]*RawType, len(out))
	for i, typ := range out {
		rawOut[i] = typ.(*RawType)
	}
	return funcOf(rawIn, rawOut, variadic)
}

func funcOf(rawIn, rawOut []*RawType, variadic bool) *RawType {
	hash := hashFuncType(rawIn, rawOut, variadic)
	match := func(entry any) bool { return funcTypeMatches(entry.(*funcCacheEntry).typ, rawIn, rawOut, variadic) }
	if entry, ok := loadHashCache(&funcLookupCache, hash, match); ok {
		return entry.(*funcCacheEntry).typ
	}
	for _, typ := range unsafe.Slice(funcTypeLinks, funcTypeLinksLen) {
		if funcTypeMatches(typ, rawIn, rawOut, variadic) {
			return loadOrStoreHashCache(&funcLookupCache, hash, match, &funcCacheEntry{typ: typ}).(*funcCacheEntry).typ
		}
	}

	size := unsafe.Sizeof(funcType{}) + uintptr(len(rawIn)+len(rawOut))*unsafe.Sizeof(unsafe.Pointer(nil))
	storage := make([]byte, size+3)
	addr := align(uintptr(unsafe.Pointer(unsafe.SliceData(storage))), 4)
	typ := (*funcType)(unsafe.Pointer(addr))
	typ.meta = uint8(Func)
	typ.numIn = uint8(len(rawIn))
	typ.numOut = uint16(len(rawOut))
	if variadic {
		typ.numOut |= funcTypeVariadic
	}
	typ.ptrTo = (*RawType)(unsafe.Add(unsafe.Pointer(&typ.RawType), 1))
	inOut := unsafe.Slice((**RawType)(unsafe.Pointer(&typ.inOut)), len(rawIn)+len(rawOut))
	copy(inOut, rawIn)
	copy(inOut[len(rawIn):], rawOut)
	return loadOrStoreHashCache(&funcLookupCache, hash, match, &funcCacheEntry{
		typ:     &typ.RawType,
		in:      rawIn,
		out:     rawOut,
		storage: storage,
	}).(*funcCacheEntry).typ
}

func funcTypeMatches(typ *RawType, in, out []*RawType, variadic bool) bool {
	if typ.Kind() != Func {
		return false
	}
	ft := (*funcType)(unsafe.Pointer(typ.underlying()))
	if int(ft.numIn) != len(in) ||
		int(ft.numOut&^funcTypeVariadic) != len(out) ||
		(ft.numOut&funcTypeVariadic != 0) != variadic {
		return false
	}
	inOut := unsafe.Slice((**RawType)(unsafe.Pointer(&ft.inOut)), len(in)+len(out))
	for i, typ := range in {
		if inOut[i] != typ {
			return false
		}
	}
	for i, typ := range out {
		if inOut[len(in)+i] != typ {
			return false
		}
	}
	return true
}

func hashFuncType(in, out []*RawType, variadic bool) uintptr {
	h := uintptr(len(in))*31 ^ uintptr(len(out))
	if variadic {
		h = h*31 + 1
	}
	elemSize := unsafe.Sizeof((*RawType)(nil))
	if len(in) > 0 {
		h = memhash(unsafe.Pointer(unsafe.SliceData(in)), h, uintptr(len(in))*elemSize)
	}
	if len(out) > 0 {
		h = memhash(unsafe.Pointer(unsafe.SliceData(out)), h, uintptr(len(out))*elemSize)
	}
	return h
}

const maxVarintLen32 = 5

func readUvarint(data unsafe.Pointer) (uintptr, int) {
	var value uintptr
	for i := 0; ; i++ {
		b := *(*byte)(unsafe.Add(data, i))
		value |= uintptr(b&0x7f) << (uint(i) * 7)
		if b < 0x80 {
			return value, i + 1
		}
	}
}

// encoding/binary.Uvarint, specialized for uint32
func uvarint32(buf []byte) (uint32, int) {
	var x uint32
	var s uint
	for i, b := range buf {
		if b < 0x80 {
			return x | uint32(b)<<s, i + 1
		}
		x |= uint32(b&0x7f) << s
		s += 7
	}
	return 0, 0
}

// TypeFor returns the [Type] that represents the type argument T.
func TypeFor[T any]() Type {
	// This function was copied from the Go 1.22 source tree.
	return TypeOf((*T)(nil)).Elem()
}
