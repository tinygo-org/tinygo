package interp

// This file implements memory as used by interp in a reversible way.
// Each new function call creates a new layer which is merged in the parent on
// successful return and is thrown away when the function couldn't complete (in
// which case the function call is done at runtime).
// Memory is not typed, except that there is a difference between pointer and
// non-pointer data. A pointer always points to an object. This implies:
//   * Nil pointers are zero, and are not considered a pointer.
//   * Pointers for memory-mapped I/O point to numeric pointer values, and are
//     thus not considered pointers but regular values. Dereferencing them cannot be
//     done in interp and results in a revert.
//
// Right now the memory is assumed to be little endian. This will need an update
// for big endian architectures, if TinyGo ever adds support for one.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// An object is a memory buffer that may be an already existing global or a
// global created with runtime.alloc or the alloca instruction. If llvmGlobal is
// set, that's the global for this object, otherwise it needs to be created (if
// it is still reachable when the package initializer returns). The
// llvmLayoutType is not necessarily a complete type: it may need to be
// repeated (for example, for a slice value).
//
// Objects are copied in a memory view when they are stored to, to provide the
// ability to roll back interpreting a function.
type object struct {
	llvmGlobal     llvm.Value
	llvmType       llvm.Type // must match llvmGlobal.GlobalValueType() if both are set, may be unset if llvmGlobal is set
	llvmLayoutType llvm.Type // LLVM type based on runtime.alloc layout parameter, if available
	buffer         value     // buffer with value as given by interp, nil if external
	globalName     string    // name, if not yet created (not guaranteed to be the final name)
	align          int       // alignment of the object (may be 0 if unknown)
	size           uint32    // must match buffer.len(), if available
	flags          objectFlags
}

// objectFlags holds the properties and external marks of an object.
type objectFlags uint8

const (
	objectConstant      objectFlags = 1 << iota // constant global
	objectNoStore                               // the linker may keep a different definition
	objectExternalLoad                          // runtime code may read the object
	objectExternalStore                         // runtime code may write the object
)

// clone() returns a cloned version of this object, for when an object needs to
// be written to for example.
func (obj object) clone() object {
	if obj.buffer != nil {
		obj.buffer = obj.buffer.clone()
	}
	return obj
}

// A memoryView is bound to a function activation. Loads are done from this view
// or a parent view (up to the *runner if it isn't included in a view). Stores
// copy the object to the current view.
//
// For details, see the README in the package.
type memoryView struct {
	r          *runner
	parent     *memoryView
	objects    map[uint32]object
	attributes llvmutil.FunctionUsageAttributes

	// These instructions were added to runtime.initAll while interpreting a
	// function. They are stored here in a list so they can be removed if the
	// execution of the function needs to be rolled back.
	instructions []llvm.Value

	// undo holds the old contents of ranges that this view wrote in place in
	// objects of a parent view. revert restores them in reverse order.
	undo []undoEntry
}

// undoEntry is the old contents of a range of an object that a parent view
// owns.
type undoEntry struct {
	owner  *memoryView
	index  uint32
	offset uint32
	old    rawValue
}

// extend integrates the changes done by the sub-memoryView into this memory
// view. This happens when a function is successfully interpreted and returns to
// the parent, in which case all changed objects should be included in this
// memory view.
func (mv *memoryView) extend(sub *memoryView) {
	if len(sub.objects) > len(mv.objects) {
		// Keep the larger map. Objects in sub are newer than those in mv.
		for index, obj := range mv.objects {
			if _, ok := sub.objects[index]; !ok {
				sub.objects[index] = obj
			}
		}
		mv.objects = sub.objects
	} else {
		maps.Copy(mv.objects, sub.objects)
	}
	mv.instructions = append(mv.instructions, sub.instructions...)
	mv.attributes = mv.attributes.Merge(sub.attributes)
	for _, e := range sub.undo {
		// revert drops the objects of sub and mv, so only parent entries matter.
		if e.owner != sub && e.owner != mv {
			mv.undo = append(mv.undo, e)
		}
	}
}

// revert undoes changes done in this memory view: it removes all instructions
// created in this memoryView. Do not reuse this memoryView.
func (mv *memoryView) revert() {
	for _, e := range slices.Backward(mv.undo) {
		obj := e.owner.objects[e.index]
		buf := obj.buffer.asRawValue(mv.r)
		buf.write(mv.r, e.offset, e.old)
		obj.buffer = buf
		e.owner.objects[e.index] = obj
	}
	// Erase instructions in reverse order.
	for _, llvmInst := range slices.Backward(mv.instructions) {

		if llvmInst.IsAInstruction().IsNil() {
			// The IR builder will try to create constant versions of
			// instructions whenever possible. If it does this, it's not an
			// instruction and thus shouldn't be removed.
			continue
		}
		llvmInst.EraseFromParentAsInstruction()
	}
}

// markExternalLoad marks the given LLVM value as having an external read. That
// means that the interpreter can still read from it, but cannot write to it as
// that would mean the external read (done at runtime) reads from a state that
// would not exist had the whole initialization been done at runtime.
func (mv *memoryView) markExternalLoad(llvmValue llvm.Value) error {
	return mv.markExternal(llvmValue, objectExternalLoad)
}

// markExternalStore marks the given LLVM value as having an external write.
// This means that the interpreter can no longer read from it or write to it, as
// that would happen in a different order than if all initialization were
// happening at runtime.
func (mv *memoryView) markExternalStore(llvmValue llvm.Value) error {
	return mv.markExternal(llvmValue, objectExternalLoad|objectExternalStore)
}

// markExternal is a helper for markExternalLoad and markExternalStore, and
// should not be called directly.
func (mv *memoryView) markExternal(llvmValue llvm.Value, mark objectFlags) error {
	switch kind := llvmValue.ValueKind(); kind {
	case llvm.UndefValueValueKind, llvm.PoisonValueValueKind, llvm.ConstantPointerNullValueKind, llvm.ConstantAggregateZeroValueKind, llvm.ConstantIntValueKind:
		// These definitely don't contain (valid) pointers.
	case llvm.InstructionValueKind, llvm.ArgumentValueKind:
		// These are considered external by default, there is nothing to mark.
	case llvm.GlobalAliasValueKind:
		return mv.markExternal(llvmValue.Operand(0), mark)
	case llvm.FunctionValueKind, llvm.GlobalIFuncValueKind, llvm.GlobalVariableValueKind:
		objectIndex := mv.r.getValue(llvmValue).(pointerValue).index()
		obj := mv.get(objectIndex)
		if obj.flags&mark != mark {
			obj = obj.clone()
			obj.flags |= mark
			if mv.objects == nil {
				mv.objects = make(map[uint32]object)
			}
			mv.objects[objectIndex] = obj
			if kind == llvm.GlobalVariableValueKind {
				// Mark read and write access, because a pointer loaded from
				// an object that is only read can be written through.
				if obj.buffer != nil {
					// The LLVM initializer is only updated after interp has
					// finished, so walk the current value of the object.
					err := mv.markExternalPointers(obj.buffer)
					if err != nil {
						return err
					}
				} else if initializer := llvmValue.Initializer(); !initializer.IsNil() {
					err := mv.markExternal(initializer, objectExternalLoad|objectExternalStore)
					if err != nil {
						return err
					}
				}
			} else {
				// This is a function. Go through all instructions and mark all
				// objects in there.
				for bb := range llvmutil.BasicBlocks(llvmValue) {
					for inst := range llvmutil.Instructions(bb) {
						opcode := inst.InstructionOpcode()
						if opcode == llvm.Call {
							calledValue := inst.CalledValue()
							if !calledValue.IsAFunction().IsNil() {
								functionName := calledValue.Name()
								if functionName == "llvm.dbg.value" || functionName == "llvm.assume" || strings.HasPrefix(functionName, "llvm.lifetime.") {
									continue
								}
							}
						}
						if isBranch(inst) || opcode == llvm.Switch {
							// These don't affect memory. Skipped here because
							// they also have a label as operand.
							continue
						}
						numOperands := inst.OperandsCount()
						for i := range numOperands {
							// Mark read and write access, because this might
							// be a store instruction.
							err := mv.markExternal(inst.Operand(i), objectExternalLoad|objectExternalStore)
							if err != nil {
								return err
							}
						}
					}
				}
			}
		}
	case llvm.ConstantExprValueKind:
		switch llvmValue.Opcode() {
		case llvm.IntToPtr, llvm.PtrToInt, llvmutil.PtrToAddr, llvm.Trunc, llvm.BitCast, llvm.GetElementPtr:
			err := mv.markExternal(llvmValue.Operand(0), mark)
			if err != nil {
				return err
			}
		case llvm.Add, llvm.Sub, llvm.Mul, llvm.UDiv, llvm.SDiv, llvm.URem, llvm.SRem, llvm.Shl, llvm.LShr, llvm.AShr, llvm.And, llvm.Or, llvm.Xor:
			// Integer binary operators. Mark both operands.
			err := mv.markExternal(llvmValue.Operand(0), mark)
			if err != nil {
				return err
			}
			err = mv.markExternal(llvmValue.Operand(1), mark)
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("interp: unknown constant expression '%s'", instructionNameMap[llvmValue.Opcode()])
		}
	case llvm.InlineAsmValueKind:
		// Inline assembly can modify globals but only exported globals. Let's
		// hope the author knows what they're doing.
	default:
		if llvmValue.IsNull() {
			return nil
		}
		llvmType := llvmValue.Type()
		switch llvmType.TypeKind() {
		case llvm.IntegerTypeKind, llvm.FloatTypeKind, llvm.DoubleTypeKind:
			// Nothing to do here. Integers and floats aren't pointers so don't
			// need any marking.
		case llvm.StructTypeKind:
			numElements := llvmType.StructElementTypesCount()
			for i := range numElements {
				element := llvmValue.AggregateElement(i)
				err := mv.markExternal(element, mark)
				if err != nil {
					return err
				}
			}
		case llvm.ArrayTypeKind:
			if llvmValue.IsAConstantDataSequential() {
				// Constant data arrays hold only integers or floats.
				return nil
			}
			numElements := llvmType.ArrayLength()
			for i := range numElements {
				element := llvmValue.AggregateElement(i)
				err := mv.markExternal(element, mark)
				if err != nil {
					return err
				}
			}
		default:
			return errors.New("interp: unknown type kind in markExternalValue")
		}
	}
	return nil
}

// markExternalPointers marks every object that the given value points to as
// having an external load and store.
func (mv *memoryView) markExternalPointers(v value) error {
	for _, p := range v.asRawValue(mv.r).pointers {
		err := mv.markExternalObject(p.value.index())
		if err != nil {
			return err
		}
	}
	return nil
}

// markExternalObject marks the object with the given index, and the objects it
// points to, as having an external load and store.
func (mv *memoryView) markExternalObject(index uint32) error {
	obj := mv.get(index)
	if !obj.llvmGlobal.IsNil() {
		return mv.markExternal(obj.llvmGlobal, objectExternalLoad|objectExternalStore)
	}
	if obj.flags&objectExternalStore != 0 {
		return nil
	}
	// This is a heap object that does not have an LLVM global yet.
	obj = obj.clone()
	obj.flags |= objectExternalLoad | objectExternalStore
	if mv.objects == nil {
		mv.objects = make(map[uint32]object)
	}
	mv.objects[index] = obj
	if obj.buffer == nil {
		return nil
	}
	return mv.markExternalPointers(obj.buffer)
}

// noStoreAllowed returns true if the interpreter cannot store to this object.
// This is the case after an external load or store, or if the linker may keep
// a definition of the object without the store.
func (mv *memoryView) noStoreAllowed(v pointerValue) bool {
	obj := mv.get(v.index())
	return obj.flags&(objectExternalLoad|objectExternalStore|objectNoStore) != 0
}

// hasExternalStore returns true if this object has an external store. If this
// is true, stores to this object are no longer allowed by the interpreter.
// It returns false if it only has an external load, in which case it is still
// possible for the interpreter to read from the object.
func (mv *memoryView) hasExternalStore(v pointerValue) bool {
	obj := mv.get(v.index())
	return obj.flags&(objectExternalStore|objectConstant) == objectExternalStore
}

// get returns an object that can only be read from, as it may return an object
// of a parent view.
func (mv *memoryView) get(index uint32) object {
	if obj, ok := mv.objects[index]; ok {
		return obj
	}
	if mv.parent != nil {
		return mv.parent.get(index)
	}
	return mv.r.objects[index]
}

// Replace the object (indicated with index) with the given object. This put is
// only done at the current memory view, so that if this memory view is reverted
// the object is not changed.
func (mv *memoryView) put(index uint32, obj object) {
	if mv.objects == nil {
		mv.objects = make(map[uint32]object)
	}
	if checks && mv.get(index).buffer == nil {
		panic("writing to external object")
	}
	if checks && mv.get(index).buffer.len(mv.r) != obj.buffer.len(mv.r) {
		panic("put() with a differently-sized object")
	}
	if checks && obj.flags&objectConstant != 0 {
		panic("interp: store to a constant")
	}
	mv.objects[index] = obj
}

// Load the value behind the given pointer. Returns nil if the pointer points to
// an external global or if the load is out of bounds of the object (in which
// case the caller defers the load to runtime).
func (mv *memoryView) load(p pointerValue, size uint32) value {
	if checks && mv.hasExternalStore(p) {
		panic("interp: load from object with external store")
	}
	obj := mv.get(p.index())
	if obj.buffer == nil {
		// External global, return nil.
		return nil
	}
	if p.offset() == 0 && size == obj.size {
		return obj.buffer.clone()
	}
	if p.offset()+size > obj.size {
		// The load is out of bounds of the object. This can happen for valid
		// Go programs, for example when dereferencing the pointer returned by
		// unsafe.SliceData on a zero-capacity slice (which points to a
		// zero-sized object). Return nil so the caller defers this load to
		// runtime instead of crashing the compiler.
		return nil
	}
	loaded, ok := obj.buffer.asRawValue(mv.r).slice(mv.r, p.offset(), p.offset()+size)
	if !ok {
		// The load reads some but not all bytes of a pointer.
		return nil
	}
	if mv.owned(p.index()) {
		// A store in an owning view may change the buffer in place, so copy
		// the slice to keep the loaded value independent of it.
		loaded.buf = slices.Clone(loaded.buf)
	}
	return loaded
}

// owned reports whether this view or a parent view holds the object, so that a
// store may change its buffer in place.
func (mv *memoryView) owned(index uint32) bool {
	return mv.owner(index) != nil
}

// owner returns the nearest view that holds the object, or nil if no view
// holds it.
func (mv *memoryView) owner(index uint32) *memoryView {
	for v := mv; v != nil; v = v.parent {
		if _, ok := v.objects[index]; ok {
			return v
		}
	}
	return nil
}

// writeRaw writes src at offset into the object. It changes an object that a
// view already holds in place, and records the old range if a parent view
// holds it. It returns false and changes nothing if the write splits a pointer.
func (mv *memoryView) writeRaw(index, offset uint32, src rawValue) bool {
	owner := mv.owner(index)
	if owner == nil {
		obj := mv.get(index).clone()
		buf := obj.buffer.asRawValue(mv.r)
		if !buf.write(mv.r, offset, src) {
			return false
		}
		obj.buffer = buf
		mv.put(index, obj)
		return true
	}
	obj := owner.objects[index]
	buf := obj.buffer.asRawValue(mv.r)
	if owner != mv {
		old, ok := buf.slice(mv.r, offset, offset+uint32(len(src.buf)))
		if !ok {
			return false
		}
		old.buf = slices.Clone(old.buf)
		mv.undo = append(mv.undo, undoEntry{owner, index, offset, old})
	}
	if !buf.write(mv.r, offset, src) {
		if owner != mv {
			mv.undo = mv.undo[:len(mv.undo)-1]
		}
		return false
	}
	obj.buffer = buf
	owner.put(index, obj)
	return true
}

// Store to the value behind the given pointer. This overwrites the value in the
// memory view, so that the changed value is discarded when the memory view is
// reverted. Returns true on success, false if the object to store to is
// external.
func (mv *memoryView) store(v value, p pointerValue) bool {
	if checks && mv.noStoreAllowed(p) {
		panic("interp: store to object that does not allow stores")
	}
	index := p.index()
	obj := mv.get(index)
	if obj.buffer == nil {
		// External global, return false (for a failure).
		return false
	}
	valueLen := v.len(mv.r)
	if checks && p.offset()+valueLen > obj.size {
		panic("interp: store out of bounds")
	}
	if _, ok := v.(literalValue); !ok && !mv.r.pointersFit(obj, p.offset(), v.asRawValue(mv.r)) {
		// The write-back type of the object cannot hold a pointer in v.
		return false
	}
	if p.offset() == 0 && valueLen == obj.buffer.len(mv.r) {
		obj.buffer = v.clone()
		mv.put(index, obj)
		return true
	}
	// A false result means the store writes some but not all bytes of a
	// pointer.
	return mv.writeRaw(index, p.offset(), v.asRawValue(mv.r))
}

// value is some sort of value, comparable to a LLVM constant. It can be
// implemented in various ways for efficiency, but the fallback value (that all
// implementations can be converted to except for localValue) is rawValue.
type value interface {
	// len returns the length in bytes.
	len(r *runner) uint32
	clone() value
	asPointer(*runner) (pointerValue, error)
	asRawValue(*runner) rawValue
	Uint(*runner) (uint64, error)
	Int(*runner) (int64, error)
	toLLVMValue(llvm.Type, *memoryView) (llvm.Value, error)
	String() string
}

// literalValue contains simple integer values that don't need to be stored in a
// buffer.
type literalValue struct {
	value any
}

// Make a literalValue given the number of bits.
func makeLiteralInt(value uint64, bits int) literalValue {
	switch bits {
	case 128:
		return literalValue{uint128{lo: value}}
	case 64:
		return literalValue{value}
	case 32:
		return literalValue{uint32(value)}
	case 16:
		return literalValue{uint16(value)}
	case 8:
		return literalValue{uint8(value)}
	case 1:
		// i1 values are stored as a uint8 of 0 or 1, like icmp results.
		return literalValue{uint8(value & 1)}
	default:
		panic("unknown integer size")
	}
}

func (v literalValue) len(r *runner) uint32 {
	switch v.value.(type) {
	case uint128:
		return 16
	case uint64:
		return 8
	case uint32:
		return 4
	case uint16:
		return 2
	case uint8:
		return 1
	default:
		panic("unknown value type")
	}
}

func (v literalValue) String() string {
	if n, ok := v.value.(uint128); ok {
		return n.String()
	}
	// Note: passing a nil *runner to v.Int because we know it won't use it.
	n, _ := v.Int(nil)
	return strconv.FormatInt(n, 10)
}

func (v literalValue) clone() value {
	return v
}

func (v literalValue) asPointer(r *runner) (pointerValue, error) {
	return pointerValue{}, errIntegerAsPointer
}

func (v literalValue) asRawValue(r *runner) rawValue {
	var buf []byte
	switch value := v.value.(type) {
	case uint128:
		raw := newRawValue(16)
		value.putBytes(r, raw.buf)
		return raw
	case uint64:
		buf = make([]byte, 8)
		r.byteOrder.PutUint64(buf, value)
	case uint32:
		buf = make([]byte, 4)
		r.byteOrder.PutUint32(buf, value)
	case uint16:
		buf = make([]byte, 2)
		r.byteOrder.PutUint16(buf, value)
	case uint8:
		buf = []byte{value}
	default:
		panic("unknown value type")
	}
	raw := newRawValue(uint32(len(buf)))
	copy(raw.buf, buf)
	return raw
}

func (v literalValue) Uint(r *runner) (uint64, error) {
	switch value := v.value.(type) {
	case uint128:
		// The low 64 bits, as used by trunc.
		return value.lo, nil
	case uint64:
		return value, nil
	case uint32:
		return uint64(value), nil
	case uint16:
		return uint64(value), nil
	case uint8:
		return uint64(value), nil
	default:
		panic("inpterp: unknown literal type")
	}
}

func (v literalValue) Int(r *runner) (int64, error) {
	switch value := v.value.(type) {
	case uint128:
		return int64(value.lo), nil
	case uint64:
		return int64(value), nil
	case uint32:
		return int64(int32(value)), nil
	case uint16:
		return int64(int16(value)), nil
	case uint8:
		return int64(int8(value)), nil
	default:
		panic("inpterp: unknown literal type")
	}
}

func (v literalValue) toLLVMValue(llvmType llvm.Type, mem *memoryView) (llvm.Value, error) {
	switch llvmType.TypeKind() {
	case llvm.IntegerTypeKind:
		switch value := v.value.(type) {
		case uint128:
			return value.toLLVMValue(llvmType), nil
		case uint64:
			return llvm.ConstInt(llvmType, value, false), nil
		case uint32:
			return llvm.ConstInt(llvmType, uint64(value), false), nil
		case uint16:
			return llvm.ConstInt(llvmType, uint64(value), false), nil
		case uint8:
			return llvm.ConstInt(llvmType, uint64(value), false), nil
		default:
			return llvm.Value{}, errors.New("interp: unknown literal type")
		}
	case llvm.DoubleTypeKind:
		return llvm.ConstFloat(llvmType, math.Float64frombits(v.value.(uint64))), nil
	case llvm.FloatTypeKind:
		return llvm.ConstFloat(llvmType, float64(math.Float32frombits(v.value.(uint32)))), nil
	default:
		return v.asRawValue(mem.r).toLLVMValue(llvmType, mem)
	}
}

// pointerValue contains a single pointer, with an offset into the underlying
// object.
type pointerValue struct {
	pointer uint64 // low 32 bits are offset, high 32 bits are index
}

func newPointerValue(r *runner, index, offset int) pointerValue {
	return pointerValue{
		pointer: uint64(index)<<32 | uint64(offset),
	}
}

func (v pointerValue) index() uint32 {
	return uint32(v.pointer >> 32)
}

func (v pointerValue) offset() uint32 {
	return uint32(v.pointer)
}

// addOffset essentially does a GEP operation (pointer arithmetic): it adds the
// offset to the pointer. It also checks that the offset doesn't overflow the
// maximum offset size (which is 4GB).
func (v pointerValue) addOffset(offset int64) (pointerValue, error) {
	result := pointerValue{v.pointer + uint64(offset)}
	if checks && v.index() != result.index() {
		return result, fmt.Errorf("interp: offset %d out of range for object %v", offset, v)
	}
	return result, nil
}

func (v pointerValue) len(r *runner) uint32 {
	return r.pointerSize
}

func (v pointerValue) String() string {
	name := strconv.Itoa(int(v.index()))
	if v.offset() == 0 {
		return "<" + name + ">"
	}
	return "<" + name + "+" + strconv.Itoa(int(v.offset())) + ">"
}

func (v pointerValue) clone() value {
	return v
}

func (v pointerValue) asPointer(r *runner) (pointerValue, error) {
	return v, nil
}

func (v pointerValue) asRawValue(r *runner) rawValue {
	return rawPointerValue(r, v)
}

func (v pointerValue) Uint(r *runner) (uint64, error) {
	return 0, errUnsupportedInst
}

func (v pointerValue) Int(r *runner) (int64, error) {
	return 0, errUnsupportedInst
}

func (v pointerValue) equal(rhs pointerValue) bool {
	return v.pointer == rhs.pointer
}

func (v pointerValue) llvmValue(mem *memoryView) llvm.Value {
	return mem.get(v.index()).llvmGlobal
}

// toLLVMValue returns the LLVM value for this pointer, which may be a GEP or
// bitcast. The llvm.Type parameter is optional, if omitted the pointer type may
// be different than expected.
func (v pointerValue) toLLVMValue(llvmType llvm.Type, mem *memoryView) (llvm.Value, error) {
	// If a particular LLVM type is requested, cast to it.
	if !llvmType.IsNil() && llvmType.TypeKind() != llvm.PointerTypeKind {
		// The LLVM value has (or should have) the same bytes once compiled, but
		// does not have the right LLVM type. This can happen for example when
		// storing to a struct with a single pointer field: this pointer may
		// then become the value even though the pointer should be wrapped in a
		// struct.
		// This can be worked around by simply converting to a raw value,
		// rawValue knows how to create such structs.
		return v.asRawValue(mem.r).toLLVMValue(llvmType, mem)
	}

	// Obtain the llvmValue, creating it if it doesn't exist yet.
	llvmValue := v.llvmValue(mem)
	if llvmValue.IsNil() {
		// The global does not yet exist. Probably this is the result of a
		// runtime.alloc.
		// First allocate a new global for this object.
		obj := mem.get(v.index())
		alignment := obj.align
		if alignment == 0 {
			// Unknown alignment, perhaps from a direct call to runtime.alloc in
			// the runtime. Use a conservative default instead.
			alignment = mem.r.maxAlign
		}
		if obj.llvmType.IsNil() && obj.llvmLayoutType.IsNil() {
			// Create an initializer without knowing the global type.
			// This is probably the result of a runtime.alloc call.
			initializer, err := obj.buffer.asRawValue(mem.r).rawLLVMValue(mem)
			if err != nil {
				return llvm.Value{}, err
			}
			globalType := initializer.Type()
			llvmValue = llvm.AddGlobal(mem.r.mod, globalType, obj.globalName)
			llvmValue.SetInitializer(initializer)
			llvmValue.SetAlignment(alignment)
			obj.llvmGlobal = llvmValue
			mem.put(v.index(), obj)
		} else {
			// The global type is known, or at least its structure.
			var globalType llvm.Type
			if !obj.llvmType.IsNil() {
				// The exact type is known.
				globalType = obj.llvmType
			} else { // !obj.llvmLayoutType.IsNil()
				// The exact type isn't known, but the object layout is known.
				globalType = obj.llvmLayoutType
				// The layout may not span the full size of the global because
				// of repetition. One example would be make([]string, 5) which
				// would be 10 words in size but the layout would only be two
				// words (for the string type).
				typeSize := mem.r.targetData.TypeAllocSize(globalType)
				if typeSize != uint64(obj.size) {
					globalType = llvm.ArrayType(globalType, int(uint64(obj.size)/typeSize))
				}
			}
			if checks && mem.r.targetData.TypeAllocSize(globalType) != uint64(obj.size) {
				panic("size of the globalType isn't the same as the object size")
			}
			llvmValue = llvm.AddGlobal(mem.r.mod, globalType, obj.globalName)
			obj.llvmGlobal = llvmValue
			mem.put(v.index(), obj)

			// Set the initializer for the global. Do this after creation to avoid
			// infinite recursion between creating the global and creating the
			// contents of the global (if the global contains itself).
			initializer, err := obj.buffer.toLLVMValue(globalType, mem)
			if err != nil {
				return llvm.Value{}, err
			}
			if checks && initializer.Type() != globalType {
				return llvm.Value{}, errors.New("interp: allocated value does not match allocated type")
			}
			llvmValue.SetInitializer(initializer)
			llvmValue.SetAlignment(alignment)
		}

		// It should be included in r.globals because otherwise markExternal
		// would consider it a new global (and would fail to mark this global as
		// having an externa load/store).
		mem.r.globals[llvmValue] = int(v.index())
		llvmValue.SetLinkage(llvm.InternalLinkage)
	}

	if v.offset() != 0 {
		// If there is an offset, make sure to use a GEP to index into the
		// pointer.
		llvmValue = llvm.ConstInBoundsGEP(mem.r.mod.Context().Int8Type(), llvmValue, []llvm.Value{
			llvm.ConstInt(mem.r.mod.Context().Int32Type(), uint64(v.offset()), false),
		})
	}

	return llvmValue, nil
}

// rawValue is a raw memory buffer that can store either pointers or regular
// data. This is the fallback data for everything that isn't clearly a
// literalValue or pointerValue.
type rawValue struct {
	// buf contains the bytes of the value. The bytes of a pointer are zero.
	buf []byte

	// pointers contains each pointer in the value, sorted by offset. Each
	// pointer is pointerSize bytes long, and pointers do not overlap.
	pointers []rawPointer
}

// rawPointer is a pointer at offset in a rawValue.
type rawPointer struct {
	offset uint32
	value  pointerValue
}

func newRawValue(size uint32) rawValue {
	return rawValue{buf: make([]byte, size)}
}

// rawPointerValue returns a rawValue that contains only the pointer p.
func rawPointerValue(r *runner, p pointerValue) rawValue {
	return rawValue{buf: make([]byte, r.pointerSize), pointers: []rawPointer{{0, p}}}
}

// search returns the index of the first pointer in v at or after offset.
func (v rawValue) search(offset uint32) int {
	return sort.Search(len(v.pointers), func(i int) bool {
		return v.pointers[i].offset >= offset
	})
}

// crosses returns true if a pointer in v starts before offset and ends after it.
func (v rawValue) crosses(r *runner, offset uint32) bool {
	i := v.search(offset)
	return i > 0 && v.pointers[i-1].offset+r.pointerSize > offset
}

// slice returns the bytes from start to end. It returns false if a pointer
// crosses start or end. The returned value shares buf with v.
func (v rawValue) slice(r *runner, start, end uint32) (rawValue, bool) {
	if v.crosses(r, start) || v.crosses(r, end) {
		return rawValue{}, false
	}
	result := rawValue{buf: v.buf[start:end]}
	for _, p := range v.pointers[v.search(start):v.search(end)] {
		result.pointers = append(result.pointers, rawPointer{p.offset - start, p.value})
	}
	return result, true
}

// write copies src into v at offset. It returns false, and does not change v,
// if a pointer in v crosses the start or end of the written bytes.
func (v *rawValue) write(r *runner, offset uint32, src rawValue) bool {
	end := offset + uint32(len(src.buf))
	if v.crosses(r, offset) || v.crosses(r, end) {
		return false
	}
	lo, hi := v.search(offset), v.search(end)
	added := make([]rawPointer, len(src.pointers))
	for i, p := range src.pointers {
		added[i] = rawPointer{p.offset + offset, p.value}
	}
	copy(v.buf[offset:end], src.buf)
	v.pointers = slices.Replace(v.pointers, lo, hi, added...)
	return true
}

// pointerAt returns the pointer at offset, if there is one.
func (v rawValue) pointerAt(offset uint32) (pointerValue, bool) {
	if i := v.search(offset); i < len(v.pointers) && v.pointers[i].offset == offset {
		return v.pointers[i].value, true
	}
	return pointerValue{}, false
}

// uintPrefix returns the first size bytes of v as an integer.
func (v rawValue) uintPrefix(r *runner, size uint32) (uint64, error) {
	prefix, ok := v.slice(r, 0, size)
	if !ok {
		return 0, errUnsupportedInst
	}
	return prefix.Uint(r)
}

func (v rawValue) len(r *runner) uint32 {
	return uint32(len(v.buf))
}

func (v rawValue) String() string {
	if len(v.buf) == 2 || len(v.buf) == 4 || len(v.buf) == 8 {
		// Format as a pointer if the entire buf is this pointer.
		if len(v.pointers) == 1 && v.pointers[0].offset == 0 {
			return v.pointers[0].value.String()
		}
		// Format as number if none of the buf is a pointer.
		if !v.hasPointer() {
			// Construct a fake runner, which is little endian.
			// We only use String() for debugging, so this is is good enough
			// (the printed value will just be slightly wrong when debugging the
			// interp package with GOOS=mips for example).
			r := &runner{byteOrder: binary.LittleEndian}
			n, _ := v.Int(r)
			return strconv.FormatInt(n, 10)
		}
	}
	return "<[…" + strconv.Itoa(len(v.buf)) + "]>"
}

func (v rawValue) clone() value {
	return rawValue{buf: slices.Clone(v.buf), pointers: slices.Clone(v.pointers)}
}

func (v rawValue) asPointer(r *runner) (pointerValue, error) {
	if len(v.pointers) == 0 {
		// Probably a null pointer or memory-mapped I/O.
		return pointerValue{}, errIntegerAsPointer
	}
	if len(v.buf) != int(r.pointerSize) || v.pointers[0].offset != 0 {
		// The value contains a pointer and other bytes.
		return pointerValue{}, errUnsupportedInst
	}
	return v.pointers[0].value, nil
}

func (v rawValue) asRawValue(r *runner) rawValue {
	return v
}

func (v rawValue) bytes() ([]byte, error) {
	if len(v.pointers) != 0 {
		return nil, errUnsupportedInst
	}
	return v.buf, nil
}

func (v rawValue) Uint(r *runner) (uint64, error) {
	buf, err := v.bytes()
	if err != nil {
		return 0, err
	}

	switch len(v.buf) {
	case 1:
		return uint64(buf[0]), nil
	case 2:
		return uint64(r.byteOrder.Uint16(buf)), nil
	case 4:
		return uint64(r.byteOrder.Uint32(buf)), nil
	case 8:
		return r.byteOrder.Uint64(buf), nil
	case 16:
		// The low 64 bits, as used by trunc.
		return uint128FromBytes(r, buf).lo, nil
	default:
		panic("unknown integer size")
	}
}

func (v rawValue) Int(r *runner) (int64, error) {
	n, err := v.Uint(r)
	if err != nil {
		return 0, err
	}
	switch len(v.buf) {
	case 1:
		return int64(int8(n)), nil
	case 2:
		return int64(int16(n)), nil
	case 4:
		return int64(int32(n)), nil
	case 8, 16:
		return int64(n), nil
	default:
		panic("unknown integer size")
	}
}

// equal returns true if (and only if) the value matches rhs.
func (v rawValue) equal(rhs rawValue) bool {
	if len(v.buf) != len(rhs.buf) {
		panic("comparing values of different size")
	}
	return slices.Equal(v.buf, rhs.buf) && slices.Equal(v.pointers, rhs.pointers)
}

// rawLLVMValue returns a llvm.Value for this rawValue, making up a type as it
// goes. The resulting value does not have a specified type, but it will be the
// same size and have the same bytes if it was created with a provided LLVM type
// (through toLLVMValue).
func (v rawValue) rawLLVMValue(mem *memoryView) (llvm.Value, error) {
	var structFields []llvm.Value
	ctx := mem.r.mod.Context()
	int8Type := ctx.Int8Type()

	var bytesBuf []llvm.Value
	// addBytes can be called after adding to bytesBuf to flush remaining bytes
	// to a new array in structFields.
	addBytes := func() {
		if len(bytesBuf) == 0 {
			return
		}
		if len(bytesBuf) == 1 {
			structFields = append(structFields, bytesBuf[0])
		} else {
			structFields = append(structFields, llvm.ConstArray(int8Type, bytesBuf))
		}
		bytesBuf = nil
	}

	// Create structFields, converting the rawValue to a LLVM value.
	for i := uint32(0); i < uint32(len(v.buf)); {
		if ptr, ok := v.pointerAt(i); ok {
			addBytes()
			field, err := ptr.toLLVMValue(llvm.Type{}, mem)
			if err != nil {
				return llvm.Value{}, err
			}
			structFields = append(structFields, field)
			i += mem.r.pointerSize
			continue
		}
		val := llvm.ConstInt(int8Type, uint64(v.buf[i]), false)
		bytesBuf = append(bytesBuf, val)
		i++
	}
	addBytes()

	// Return the created data.
	if len(structFields) == 1 {
		return structFields[0], nil
	}
	return ctx.ConstStruct(structFields, false), nil
}

func (v rawValue) toLLVMValue(llvmType llvm.Type, mem *memoryView) (llvm.Value, error) {
	if !v.hasPointer() && !slices.ContainsFunc(v.buf, func(b byte) bool { return b != 0 }) {
		return llvm.ConstNull(llvmType), nil
	}
	switch llvmType.TypeKind() {
	case llvm.IntegerTypeKind:
		if ptr, ok := v.pointerAt(0); ok {
			if checks && mem.r.targetData.TypeAllocSize(llvmType) != mem.r.targetData.TypeAllocSize(mem.r.dataPtrType) {
				// Probably trying to serialize a pointer to a byte array,
				// perhaps as a result of rawLLVMValue() in a previous interp
				// run.
				return llvm.Value{}, errInvalidPtrToIntSize
			}
			ptrValue, err := ptr.toLLVMValue(llvm.Type{}, mem)
			if err != nil {
				return llvm.Value{}, err
			}
			return llvm.ConstPtrToInt(ptrValue, llvmType), nil
		}
		width := llvmType.IntTypeWidth()
		if width == 128 {
			if v.hasPointer() {
				return llvm.Value{}, errUnsupportedInst
			}
			return uint128FromBytes(mem.r, v.buf[:16]).toLLVMValue(llvmType), nil
		}
		if width != 64 && width != 32 && width != 16 && width != 8 && width != 1 {
			return llvm.Value{}, errUnsupportedInst
		}
		n, err := v.uintPrefix(mem.r, uint32(max(width, 8)/8))
		if err != nil {
			return llvm.Value{}, err
		}
		if width == 1 && n != 0 && n != 1 {
			panic("bool must be 0 or 1")
		}
		return llvm.ConstInt(llvmType, n, false), nil
	case llvm.StructTypeKind:
		fieldTypes := llvmType.StructElementTypes()
		fields := make([]llvm.Value, len(fieldTypes))
		for i, fieldType := range fieldTypes {
			offset := mem.r.targetData.ElementOffset(llvmType, i)
			field, ok := v.slice(mem.r, uint32(offset), uint32(offset+mem.r.targetData.TypeStoreSize(fieldType)))
			if !ok {
				// A pointer crosses the bounds of this field.
				return llvm.Value{}, errInvalidPtrToIntSize
			}
			var err error
			fields[i], err = field.toLLVMValue(fieldType, mem)
			if err != nil {
				return llvm.Value{}, err
			}
		}
		// Always use ConstNamedStruct to preserve the exact type identity.
		// ConstStruct creates a literal struct type which may differ from an
		// anonymous identified struct even when structurally identical.
		return llvm.ConstNamedStruct(llvmType, fields), nil
	case llvm.ArrayTypeKind:
		numElements := llvmType.ArrayLength()
		childType := llvmType.ElementType()
		if size := dataElementSize(childType); size != 0 &&
			int(mem.r.targetData.TypeAllocSize(childType)) == size && !v.hasPointer() {
			data := make([]byte, numElements*size)
			swap := mem.r.swapData(size)
			for i := range data {
				data[i] = v.buf[dataIndex(i, size, swap)]
			}
			return llvm.ConstDataArray(childType, data), nil
		}
		childTypeSize := mem.r.targetData.TypeAllocSize(childType)
		fields := make([]llvm.Value, numElements)
		for i := range fields {
			offset := uint32(i) * uint32(childTypeSize)
			field, ok := v.slice(mem.r, offset, offset+uint32(childTypeSize))
			if !ok {
				// A pointer crosses the bounds of this element.
				return llvm.Value{}, errInvalidPtrToIntSize
			}
			var err error
			fields[i], err = field.toLLVMValue(childType, mem)
			if err != nil {
				return llvm.Value{}, err
			}
			if checks && fields[i].Type() != childType {
				panic("child type doesn't match")
			}
		}
		return llvm.ConstArray(childType, fields), nil
	case llvm.PointerTypeKind:
		if ptr, ok := v.pointerAt(0); ok {
			// This is a regular pointer.
			llvmValue, err := ptr.toLLVMValue(llvm.Type{}, mem)
			if err != nil {
				return llvm.Value{}, err
			}
			if llvmValue.Type() != llvmType {
				if llvmValue.Type().PointerAddressSpace() != llvmType.PointerAddressSpace() {
					// Special case for AVR function pointers.
					// Because go-llvm doesn't have addrspacecast at the moment,
					// do it indirectly with a ptrtoint/inttoptr pair.
					llvmValue = llvm.ConstIntToPtr(llvm.ConstPtrToInt(llvmValue, mem.r.uintptrType), llvmType)
				}
			}
			return llvmValue, nil
		}
		// This is either a null pointer or a raw pointer for memory-mapped I/O
		// (such as 0xe000ed00).
		ptr, err := v.uintPrefix(mem.r, mem.r.pointerSize)
		if err != nil {
			return llvm.Value{}, err
		}
		if ptr == 0 {
			// Null pointer.
			return llvm.ConstNull(llvmType), nil
		}
		var ptrValue llvm.Value // the underlying int
		switch mem.r.pointerSize {
		case 8:
			ptrValue = llvm.ConstInt(llvmType.Context().Int64Type(), ptr, false)
		case 4:
			ptrValue = llvm.ConstInt(llvmType.Context().Int32Type(), ptr, false)
		case 2:
			ptrValue = llvm.ConstInt(llvmType.Context().Int16Type(), ptr, false)
		default:
			return llvm.Value{}, errors.New("interp: unknown pointer size")
		}
		return llvm.ConstIntToPtr(ptrValue, llvmType), nil
	case llvm.DoubleTypeKind:
		b, err := v.uintPrefix(mem.r, 8)
		if err != nil {
			return llvm.Value{}, err
		}
		f := math.Float64frombits(b)
		return llvm.ConstFloat(llvmType, f), nil
	case llvm.FloatTypeKind:
		b, err := v.uintPrefix(mem.r, 4)
		if err != nil {
			return llvm.Value{}, err
		}
		f := math.Float32frombits(uint32(b))
		return llvm.ConstFloat(llvmType, float64(f)), nil
	default:
		return llvm.Value{}, errors.New("interp: todo: raw value to LLVM value: " + llvmType.String())
	}
}

// setAt sets the bytes at offset to the constant llvmValue. It returns false if
// the constant can only be computed at run time.
func (v *rawValue) setAt(offset uint32, llvmValue llvm.Value, r *runner) bool {
	field := newRawValue(uint32(r.targetData.TypeAllocSize(llvmValue.Type())))
	if !field.set(llvmValue, r) {
		return false
	}
	// The tail padding of the field may extend past the end of v.
	field, ok := field.slice(r, 0, min(field.len(r), v.len(r)-offset))
	return ok && v.write(r, offset, field)
}

// set returns false if the constant can only be computed at runtime.
func (v *rawValue) set(llvmValue llvm.Value, r *runner) bool {
	if llvmValue.IsNull() {
		// A zero value is common so check that first.
		return true
	}
	switch llvmValue.ValueKind() {
	case llvm.FunctionValueKind, llvm.GlobalAliasValueKind, llvm.GlobalIFuncValueKind, llvm.GlobalVariableValueKind:
		ptr, err := r.getValue(llvmValue).asPointer(r)
		if err != nil {
			panic(err)
		}
		v.write(r, 0, rawPointerValue(r, ptr))
	case llvm.ConstantExprValueKind:
		switch llvmValue.Opcode() {
		case llvm.BitCast:
			return v.set(llvmValue.Operand(0), r)
		case llvm.IntToPtr, llvm.PtrToInt, llvmutil.PtrToAddr, llvm.Trunc:
			// These truncate or zero-extend when sizes differ.
			// https://llvm.org/docs/LangRef.html#ptrtoint-to-instruction
			// A trunc of ptrtoaddr comes from unpacking a small integer from
			// a constant context (see compiler/llvm.go unpackInt).
			operand := llvmValue.Operand(0)
			src := newRawValue(uint32(r.targetData.TypeAllocSize(operand.Type())))
			if !src.set(operand, r) {
				return false
			}
			size := uint32(r.targetData.TypeAllocSize(llvmValue.Type()))
			if src.len(r) != size && src.hasPointer() {
				return false
			}
			if llvmValue.Type().TypeKind() == llvm.IntegerTypeKind && uint32(llvmValue.Type().IntTypeWidth()) != size*8 {
				// Widths like i1 don't fill their bytes, so leave them for runtime.
				return false
			}
			prefix, ok := src.slice(r, 0, min(size, src.len(r)))
			if !ok || !v.write(r, 0, prefix) {
				return false
			}
		case llvm.GetElementPtr:
			ptr := llvmValue.Operand(0)
			index := llvmValue.Operand(1)
			numOperands := llvmValue.OperandsCount()
			elementType := llvmValue.GEPSourceElementType()
			// GEP indices are signed.
			// https://llvm.org/docs/LangRef.html#getelementptr-instruction
			totalOffset := int64(r.targetData.TypeAllocSize(elementType)) * index.SExtValue()
			for i := 2; i < numOperands; i++ {
				indexValue := llvmValue.Operand(i)
				if checks && indexValue.IsAConstantInt().IsNil() {
					panic("expected const gep index to be a constant integer")
				}
				index := indexValue.SExtValue()
				switch elementType.TypeKind() {
				case llvm.StructTypeKind:
					// Indexing into a struct field.
					offsetInBytes := r.targetData.ElementOffset(elementType, int(index))
					totalOffset += int64(offsetInBytes)
					elementType = elementType.StructTypeAtIndex(int(index))
				default:
					// Indexing into an array.
					elementType = elementType.ElementType()
					elementSize := r.targetData.TypeAllocSize(elementType)
					totalOffset += index * int64(elementSize)
				}
			}
			ptrSize := r.pointerSize
			base := r.getValue(ptr).asRawValue(r)
			if !base.hasPointer() {
				// GEP on a fixed address, for example memory-mapped I/O.
				n, _ := base.Uint(r) // cannot fail, base has no pointer bytes
				addr := makeLiteralInt(n+uint64(totalOffset), int(ptrSize)*8)
				copy(v.buf[:ptrSize], addr.asRawValue(r).buf)
				break
			}
			ptrValue, err := base.asPointer(r)
			if err != nil {
				panic(err)
			}
			result := pointerValue{ptrValue.pointer + uint64(totalOffset)}
			if result.index() != ptrValue.index() {
				// The offset leaves the object, so leave it for run time.
				return false
			}
			v.write(r, 0, rawPointerValue(r, result))
		case llvm.Add, llvm.Sub, llvm.Mul, llvm.Shl, llvm.LShr, llvm.AShr, llvm.And, llvm.Or, llvm.Xor:
			// The IR builder folds these into constant expressions when both
			// operands are constant. LLVM 17 can emit all of them, LLVM 19 only
			// add, sub, mul and xor, and LLVM 22 and 23 only add, sub and xor.
			// LLVM is removing all but add and sub, so fewer of them reach this
			// point in newer versions.
			// https://discourse.llvm.org/t/rfc-remove-most-constant-expressions/63179
			// rawValue does not evaluate integer arithmetic on pointer data, so
			// return false to leave them for runtime.
			// See https://github.com/tinygo-org/tinygo/issues/2616.
			return false
		case llvm.ICmp:
			// Note: constant icmp isn't supported anymore in LLVM 19.
			// Once we drop support for LLVM 18, this can be removed.
			size := r.targetData.TypeAllocSize(llvmValue.Operand(0).Type())
			lhs := newRawValue(uint32(size))
			rhs := newRawValue(uint32(size))
			if !lhs.set(llvmValue.Operand(0), r) || !rhs.set(llvmValue.Operand(1), r) {
				return false
			}
			result, err := r.interpretICmp(lhs, rhs, llvmValue.IntPredicate())
			if err != nil {
				return false
			}
			if result {
				v.buf[0] = 1 // result is true
			} else {
				v.buf[0] = 0 // result is false
			}
		default:
			llvmValue.Dump()
			println()
			panic("unknown constant expr")
		}
	case llvm.UndefValueValueKind, llvm.PoisonValueValueKind:
		// Let undef be zero, by lack of an explicit 'undef' marker.
	case llvm.ArgumentValueKind, llvm.BasicBlockValueKind, llvm.InlineAsmValueKind, llvm.InstructionValueKind, llvm.MetadataAsValueValueKind:
		panic("expected a constant")
	default:
		llvmType := llvmValue.Type()
		switch llvmType.TypeKind() {
		case llvm.IntegerTypeKind:
			width := llvmType.IntTypeWidth()
			if width == 128 {
				constUint128(llvmValue).putBytes(r, v.buf[:16])
				break
			}
			if width > 64 {
				return false
			}
			n := llvmValue.ZExtValue()
			switch width {
			case 64:
				var buf [8]byte
				r.byteOrder.PutUint64(buf[:], n)
				copy(v.buf, buf[:])
			case 32:
				var buf [4]byte
				r.byteOrder.PutUint32(buf[:], uint32(n))
				copy(v.buf, buf[:])
			case 16:
				var buf [2]byte
				r.byteOrder.PutUint16(buf[:], uint16(n))
				copy(v.buf, buf[:])
			case 8, 1:
				v.buf[0] = byte(n)
			default:
				panic("unknown integer size")
			}
		case llvm.StructTypeKind:
			numElements := llvmType.StructElementTypesCount()
			for i := range numElements {
				offset := r.targetData.ElementOffset(llvmType, i)
				if !v.setAt(uint32(offset), llvmValue.AggregateElement(i), r) {
					return false
				}
			}
		case llvm.ArrayTypeKind:
			childType := llvmType.ElementType()
			if size := dataElementSize(childType); size != 0 &&
				int(r.targetData.TypeAllocSize(childType)) == size && llvmValue.IsAConstantDataSequential() {
				swap := r.swapData(size)
				for i, b := range llvmValue.RawDataValues() {
					v.buf[dataIndex(i, size, swap)] = b
				}
				break
			}
			numElements := llvmType.ArrayLength()
			childTypeSize := r.targetData.TypeAllocSize(childType)
			for i := range numElements {
				if !v.setAt(uint32(i)*uint32(childTypeSize), llvmValue.AggregateElement(i), r) {
					return false
				}
			}
		case llvm.DoubleTypeKind:
			f, _ := llvmValue.DoubleValue()
			var buf [8]byte
			r.byteOrder.PutUint64(buf[:], math.Float64bits(f))
			copy(v.buf, buf[:])
		case llvm.FloatTypeKind:
			f, _ := llvmValue.DoubleValue()
			var buf [4]byte
			r.byteOrder.PutUint32(buf[:], math.Float32bits(float32(f)))
			copy(v.buf, buf[:])
		default:
			llvmValue.Dump()
			println()
			panic("unknown constant")
		}
	}
	return true
}

// hasPointer returns true if this raw value contains a pointer somewhere in the
// buffer.
func (v rawValue) hasPointer() bool {
	return len(v.pointers) != 0
}

// pointersFit returns true if the write-back type of obj has a pointer or a
// pointer-sized integer at the offset of each pointer in v, when v is stored at
// offset.
func (r *runner) pointersFit(obj object, offset uint32, v rawValue) bool {
	for _, p := range v.pointers {
		if !r.pointerFits(obj, uint64(offset+p.offset)) {
			return false
		}
	}
	return true
}

// pointerFits returns true if the write-back type of obj has a pointer or a
// pointer-sized integer at offset.
func (r *runner) pointerFits(obj object, offset uint64) bool {
	switch {
	case !obj.llvmGlobal.IsNil():
		return r.typeHasPointerAt(obj.llvmGlobal.GlobalValueType(), offset)
	case !obj.llvmType.IsNil():
		return r.typeHasPointerAt(obj.llvmType, offset)
	case !obj.llvmLayoutType.IsNil():
		// The layout repeats to fill the object, see pointerValue.toLLVMValue.
		return r.typeHasPointerAt(obj.llvmLayoutType, offset%r.targetData.TypeAllocSize(obj.llvmLayoutType))
	default:
		// rawLLVMValue puts each pointer in a struct that is not packed.
		return offset%uint64(r.targetData.ABITypeAlignment(r.dataPtrType)) == 0
	}
}

// typeHoldsPointers returns true if t has a pointer or a pointer-sized integer
// at the offset of each pointer in v.
func (r *runner) typeHoldsPointers(t llvm.Type, v rawValue) bool {
	for _, p := range v.pointers {
		if !r.typeHasPointerAt(t, uint64(p.offset)) {
			return false
		}
	}
	return true
}

// typeHasPointerAt returns true if t has a pointer or a pointer-sized integer
// at offset.
func (r *runner) typeHasPointerAt(t llvm.Type, offset uint64) bool {
	for {
		switch t.TypeKind() {
		case llvm.PointerTypeKind:
			return offset == 0
		case llvm.IntegerTypeKind:
			return offset == 0 && t.IntTypeWidth() == int(r.pointerSize)*8
		case llvm.ArrayTypeKind:
			elementSize := r.targetData.TypeAllocSize(t.ElementType())
			if elementSize == 0 || offset/elementSize >= uint64(t.ArrayLength()) {
				return false
			}
			offset %= elementSize
			t = t.ElementType()
		case llvm.StructTypeKind:
			i := t.StructElementTypesCount() - 1
			for i >= 0 && r.targetData.ElementOffset(t, i) > offset {
				i--
			}
			if i < 0 {
				return false
			}
			offset -= r.targetData.ElementOffset(t, i)
			t = t.StructElementTypes()[i]
		default:
			return false
		}
	}
}

// localValue is a special implementation of the value interface. It is a
// placeholder for other values in instruction operands, and is replaced with
// one of the others before executing.
type localValue struct {
	value llvm.Value
}

func (v localValue) len(r *runner) uint32 {
	panic("interp: localValue.len")
}

func (v localValue) String() string {
	return "<!>"
}

func (v localValue) clone() value {
	panic("interp: localValue.clone()")
}

func (v localValue) asPointer(r *runner) (pointerValue, error) {
	return pointerValue{}, errors.New("interp: localValue.asPointer called")
}

func (v localValue) asRawValue(r *runner) rawValue {
	panic("interp: localValue.asRawValue")
}

func (v localValue) Uint(r *runner) (uint64, error) {
	panic("interp: localValue.Uint")
}

func (v localValue) Int(r *runner) (int64, error) {
	panic("interp: localValue.Int")
}

func (v localValue) toLLVMValue(llvmType llvm.Type, mem *memoryView) (llvm.Value, error) {
	return v.value, nil
}

func (r *runner) getValue(llvmValue llvm.Value) value {
	if checks && llvmValue.IsNil() {
		panic("nil llvmValue")
	}
	switch kind := llvmValue.ValueKind(); kind {
	case llvm.FunctionValueKind, llvm.GlobalAliasValueKind, llvm.GlobalIFuncValueKind, llvm.GlobalVariableValueKind:
		if kind == llvm.GlobalAliasValueKind && !isInterposableAlias(llvmValue) {
			// cgo declares static C functions as aliases, see cgo/cgo.go.
			return r.getValue(llvmValue.Operand(0))
		}
		index, ok := r.globals[llvmValue]
		if !ok {
			obj := object{
				llvmGlobal: llvmValue,
			}
			index = len(r.objects)
			r.globals[llvmValue] = index
			r.objects = append(r.objects, obj)
			if kind == llvm.GlobalVariableValueKind {
				obj.size = uint32(r.targetData.TypeAllocSize(llvmValue.GlobalValueType()))
				linkage := llvmValue.Linkage()
				if linkage == llvm.LinkOnceODRLinkage || linkage == llvm.WeakODRLinkage || linkage == llvm.AvailableExternallyLinkage {
					obj.flags |= objectNoStore
				}
				if initializer := llvmValue.Initializer(); !initializer.IsNil() && !isPSRAMGlobal(llvmValue) && !isInterposable(linkage) {
					// Treat the global as external if its initializer is only known at runtime.
					buf := r.getValue(initializer)
					if _, ok := buf.(localValue); !ok {
						obj.buffer = buf
						if llvmValue.IsGlobalConstant() {
							obj.flags |= objectConstant
						}
					}
				}
			} else if kind == llvm.FunctionValueKind || kind == llvm.GlobalAliasValueKind {
				// OK
			} else {
				panic("interp: unknown global value")
			}
			// Update the object after it has been created. This avoids an
			// infinite recursion when using getValue on a global that contains
			// a reference to itself.
			r.objects[index] = obj
		}
		return newPointerValue(r, index, 0)
	case llvm.ConstantIntValueKind:
		width := llvmValue.Type().IntTypeWidth()
		if width == 128 {
			return literalValue{constUint128(llvmValue)}
		} else if width > 64 {
			return localValue{llvmValue}
		}
		n := llvmValue.ZExtValue()
		switch width {
		case 64:
			return literalValue{n}
		case 32:
			return literalValue{uint32(n)}
		case 16:
			return literalValue{uint16(n)}
		case 8, 1:
			return literalValue{uint8(n)}
		default:
			panic("unknown integer size")
		}
	case llvm.InstructionValueKind, llvm.ArgumentValueKind, llvm.InlineAsmValueKind:
		return localValue{llvmValue}
	case llvm.BasicBlockValueKind, llvm.MetadataAsValueValueKind:
		llvmValue.Dump()
		println()
		panic("unknown value")
	default:
		size := r.targetData.TypeAllocSize(llvmValue.Type())
		v := newRawValue(uint32(size))
		if !v.set(llvmValue, r) {
			return localValue{llvmValue}
		}
		return v
	}
}

// readObjectLayout reads the object layout as it is stored by the compiler. It
// returns the size in the number of words and the bitmap.
//
// For details on this format, see src/runtime/gc_precise.go.
func (r *runner) readObjectLayout(layoutValue value) (uint64, *big.Int) {
	pointerSize := layoutValue.len(r)
	if checks && uint64(pointerSize) != r.targetData.TypeAllocSize(r.dataPtrType) {
		panic("inconsistent pointer size")
	}

	// The object layout can be stored in a global variable, directly as an
	// integer value, or can be nil.
	ptr, err := layoutValue.asPointer(r)
	if err == errIntegerAsPointer {
		// It's an integer, which means it's a small object.
		layout, err := layoutValue.Uint(r)
		if err != nil {
			panic("interp: GC layout contains pointer data")
		}
		if layout == 0 {
			panic("runtime.alloc called without a GC layout")
		}
		if layout%2 != 1 {
			// Conservative layouts are reserved for stack storage and cannot
			// reach interpreted heap allocations.
			// Sanity check: the least significant bit must be set. This is how
			// the runtime can separate pointers from integers.
			panic("unexpected layout")
		}

		// Determine format of bitfields in the integer.
		pointerBits := uint64(pointerSize * 8)
		var sizeFieldBits uint64
		switch pointerBits {
		case 16:
			sizeFieldBits = 4
		case 32:
			sizeFieldBits = 5
		case 64:
			sizeFieldBits = 6
		default:
			panic("unknown pointer size")
		}

		// Extract fields.
		objectSizeWords := (layout >> 1) & (1<<sizeFieldBits - 1)
		bitmap := new(big.Int).SetUint64(layout >> (1 + sizeFieldBits))
		return objectSizeWords, bitmap
	}

	// Read the object size in words and the bitmap from the global.
	buf := r.objects[ptr.index()].buffer.(rawValue)
	if buf.hasPointer() {
		panic("interp: GC layout contains pointer data")
	}
	objectSizeWords, err := buf.uintPrefix(r, r.pointerSize)
	if err != nil {
		panic(err)
	}
	rawBytes := slices.Clone(buf.buf[r.pointerSize:])
	reverseBytes(rawBytes) // little-endian to big-endian
	bitmap := new(big.Int).SetBytes(rawBytes)
	return objectSizeWords, bitmap
}

// getLLVMTypeFromLayout returns the 'layout type', which is an approximation of
// the real type. Pointers are in the correct location but the actual object may
// have some additional repetition, for example in the buffer of a slice.
func (r *runner) getLLVMTypeFromLayout(layoutValue value) llvm.Type {
	objectSizeWords, bitmap := r.readObjectLayout(layoutValue)
	if bitmap.BitLen() == 0 {
		// There are no pointers in this object, so treat this as a raw byte
		// buffer. This is important because objects without pointers may have
		// lower alignment.
		return r.mod.Context().Int8Type()
	}

	// Create the LLVM type.
	pointerSize := layoutValue.len(r)
	pointerAlignment := r.targetData.PrefTypeAlignment(r.dataPtrType)
	var fields []llvm.Type
	for i := 0; i < int(objectSizeWords); {
		if bitmap.Bit(i) != 0 {
			// Pointer field.
			fields = append(fields, r.dataPtrType)
			i += int(pointerSize / uint32(pointerAlignment))
		} else {
			// Byte/word field.
			fields = append(fields, r.mod.Context().IntType(pointerAlignment*8))
			i += 1
		}
	}
	var llvmLayoutType llvm.Type
	if len(fields) == 1 {
		llvmLayoutType = fields[0]
	} else {
		llvmLayoutType = r.mod.Context().StructType(fields, false)
	}

	objectSizeBytes := objectSizeWords * uint64(pointerAlignment)
	if checks && r.targetData.TypeAllocSize(llvmLayoutType) != objectSizeBytes {
		panic("unexpected size") // sanity check
	}
	return llvmLayoutType
}

// Reverse a slice of bytes. From the wiki:
// https://github.com/golang/go/wiki/SliceTricks#reversing
func reverseBytes(buf []byte) {
	for i := len(buf)/2 - 1; i >= 0; i-- {
		opp := len(buf) - 1 - i
		buf[i], buf[opp] = buf[opp], buf[i]
	}
}

// isPSRAMGlobal reports whether a global is in the .psram section. PSRAM is off
// when the program is loaded, so these globals get their values at runtime.
func isPSRAMGlobal(global llvm.Value) bool {
	section := global.Section()
	return section == ".psram" || strings.HasPrefix(section, ".psram.")
}

// isInterposable reports whether the linker may replace this definition with a
// different one. See https://llvm.org/docs/LangRef.html#linkage-types.
func isInterposable(linkage llvm.Linkage) bool {
	switch linkage {
	case llvm.WeakAnyLinkage, llvm.LinkOnceAnyLinkage, llvm.CommonLinkage, llvm.ExternalWeakLinkage:
		return true
	default:
		return false
	}
}

// isInterposableAlias reports whether the linker may resolve the alias and its
// aliasee to different definitions.
func isInterposableAlias(alias llvm.Value) bool {
	aliasee := alias.Operand(0)
	return isInterposable(alias.Linkage()) || aliasee.IsAGlobalValue().IsNil() || isInterposable(aliasee.Linkage())
}

// dataElementSize returns the size of an element of type t in a
// ConstantDataArray, or 0 if interp doesn't handle such arrays in bulk.
func dataElementSize(t llvm.Type) int {
	switch t.TypeKind() {
	case llvm.IntegerTypeKind:
		switch width := t.IntTypeWidth(); width {
		case 8, 16, 32, 64:
			return width / 8
		default:
			return 0
		}
	case llvm.FloatTypeKind:
		return 4
	case llvm.DoubleTypeKind:
		return 8
	default:
		return 0
	}
}

var hostLittleEndian = binary.NativeEndian.Uint16([]byte{1, 0}) == 1

// swapData returns whether elements of this size in LLVM raw data, which is in
// host byte order, must be swapped to the target byte order.
func (r *runner) swapData(size int) bool {
	return size > 1 && (r.byteOrder.Uint16([]byte{1, 0}) == 1) != hostLittleEndian
}

// dataIndex returns the index of byte i of raw data with elements of the given
// size, after an optional swap of the bytes in each element.
func dataIndex(i, size int, swap bool) int {
	if !swap {
		return i
	}
	return i - i%size + size - 1 - i%size
}
