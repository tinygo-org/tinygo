package compiler

// This file emits the correct map intrinsics for map operations.

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

// createMakeMap creates a new map object (internal/hashmap.Map) by allocating and
// initializing an appropriately sized object.
func (b *builder) createMakeMap(expr *ssa.MakeMap) (llvm.Value, error) {
	mapType := expr.Type().Underlying().(*types.Map)
	mapLayout := b.getHashmapLayout(mapType, expr.Pos())

	var sizeHint llvm.Value
	if expr.Reserve != nil {
		// TODO: detect overflow?
		sizeHint = b.getValue(expr.Reserve, getPos(expr))
		var err error
		sizeHint, err = b.createConvert(expr.Reserve.Type(), types.Typ[types.Uintptr], sizeHint, expr.Pos())
		if err != nil {
			return llvm.Value{}, err
		}
	} else {
		sizeHint = llvm.ConstInt(b.uintptrType, 8, false)
	}

	return b.createRuntimeCall("hashmapMake", []llvm.Value{
		mapLayout, sizeHint,
	}, ""), nil
}

func (c *context) getHashmapLayout(mapType *types.Map, pos token.Pos) llvm.Value {
	keyType := mapType.Key().Underlying()
	llvmKeyType := c.getLLVMType(keyType)
	keySize := c.targetData.TypeAllocSize(llvmKeyType)
	pattern := c.memCmpPattern(keyType)
	valueType := mapType.Elem().Underlying()
	mapLayoutName := fmt.Sprintf("runtime.mapLayout[%d:%s]%s",
		keySize,
		pattern.String(),
		hashmapCanonicalTypeName(valueType),
	)
	mapLayout := c.mod.NamedGlobal(mapLayoutName)
	if mapLayout.IsNil() {
		llvmValueType := c.getLLVMType(valueType)
		valueSize := c.targetData.TypeAllocSize(llvmValueType)
		keyLayout := c.createObjectLayout(llvmKeyType, pos)
		valueLayout := c.createObjectLayout(llvmValueType, pos)
		keySlot := llvmKeyType
		keySlotSize := keySize
		if keySize > c.runtimeConstU64("hashmapMaxInlineKeySize") {
			keySlot = c.dataPtrType
			keySlotSize = uint64(c.ptrBits) / 8
		}
		valueSlot := llvmValueType
		valueSlotSize := valueSize
		if valueSize > c.runtimeConstU64("hashmapMaxInlineValueSize") {
			valueSlot = c.dataPtrType
			valueSlotSize = uint64(c.ptrBits) / 8
		}
		bucketSlots := c.runtimeConstU64("hashmapBucketSlots")
		llvmBucketType := c.ctx.StructType([]llvm.Type{
			c.getLLVMRuntimeType("hashmapBucketHeader"),
			llvm.ArrayType(keySlot, int(bucketSlots)),
			llvm.ArrayType(valueSlot, int(bucketSlots)),
		}, false)
		bucketLayout := c.createObjectLayout(llvmBucketType, pos)
		bucketSize := c.targetData.TypeAllocSize(llvmBucketType)
		hashFn := c.memHashFunc(pattern)
		equalFn := c.memCmpFunc(pattern)
		layoutType := c.getLLVMRuntimeType("hashmapLayout")
		initializer := llvm.ConstNamedStruct(layoutType, []llvm.Value{
			bucketLayout,
			keyLayout,
			valueLayout,
			llvm.ConstInt(c.uintptrType, bucketSize, false),
			llvm.ConstInt(c.uintptrType, keySlotSize, false),
			llvm.ConstInt(c.uintptrType, valueSlotSize, false),
			llvm.ConstInt(c.uintptrType, keySize, false),
			llvm.ConstInt(c.uintptrType, valueSize, false),
			c.ctx.ConstStruct([]llvm.Value{c.dataPtrNull, hashFn}, false),
			c.ctx.ConstStruct([]llvm.Value{c.dataPtrNull, equalFn}, false),
		})
		mapLayout = llvm.AddGlobal(c.mod, layoutType, mapLayoutName)
		mapLayout.SetInitializer(initializer)
		mapLayout.SetGlobalConstant(true)
		mapLayout.SetUnnamedAddr(true)
		mapLayout.SetLinkage(llvm.LinkOnceODRLinkage)
	}
	return mapLayout
}

func (c *context) runtimeConstU64(name string) uint64 {
	v, _ := constant.Uint64Val(c.runtimePkg.Scope().Lookup(name).(*types.Const).Val())
	return v
}

// createMapLookup returns the value in a map. It calls a runtime function
// depending on the map key type to load the map value and its comma-ok value.
func (b *builder) createMapLookup(expr *ssa.Lookup) (llvm.Value, error) {
	pos := getPos(expr)
	mapVal := expr.X
	mapType := mapVal.Type().Underlying().(*types.Map)
	layout := b.getHashmapLayout(mapType, pos)
	llvmMapVal := b.getValue(mapVal, pos)
	key := expr.Index

	// Create the hashmapGet call.
	keyType := mapType.Key().Underlying()
	var got llvm.Value
	if t, ok := keyType.(*types.Basic); ok && t.Info()&types.IsString != 0 {
		got = b.createRuntimeCall("hashmapStringGet", []llvm.Value{
			llvmMapVal, layout, b.getValue(key, getPos(key)),
		}, "hashmap.get.ptr")
	} else {
		mapKey := b.getValueStorage(key, "hashmap.get.key")
		params := []llvm.Value{llvmMapVal, layout, mapKey.ptr}
		if memCmpHasInterface(b.memCmpPattern(keyType)) {
			got = b.createRuntimeInvoke("hashmapGet", params, "hashmap.get.ptr")
		} else {
			got = b.createRuntimeCall("hashmapGet", params, "hashmap.get.ptr")
		}
		// TODO: add attributes to key type arg?
		b.endValueStorage(mapKey)
	}
	// TODO: add attributes to result?

	valueType := b.getLLVMType(mapType.Elem())
	if b.isIndirectAggregate(valueType) {
		// Use an indirect result.
		commaOk := expr.CommaOk
		resultType := valueType
		if commaOk {
			resultType = b.ctx.StructType([]llvm.Type{
				valueType, b.i1,
			}, false)
		}
		// NOTE: This is zero-initialized.
		resultBuf := b.createIndirectStorage(resultType, "hashmap.get.result")

		// Check if we got anything.
		ok := b.CreateICmp(llvm.IntNE, got, b.dataPtrNull, "hashmap.get.ok")
		afterBlock := b.insertBasicBlock("hashmap.get.after")
		loadBlock := b.insertBasicBlock("hashmap.get.got")
		b.CreateCondBr(ok, loadBlock, afterBlock)

		// Copy the value.
		b.SetInsertPointAtEnd(loadBlock)
		b.copyIndirectAggregate(resultBuf, got, valueType)
		b.CreateBr(afterBlock)

		// Store the ok.
		b.SetInsertPointAtEnd(afterBlock)
		b.currentBlockInfo.exit = afterBlock
		if commaOk {
			b.CreateStore(ok, b.CreateStructGEP(resultType, resultBuf, 1, "hashmap.get.result.ok"))
		}

		return resultBuf, nil
	}

	// Check if we got anything.
	ok := b.CreateICmp(llvm.IntNE, got, b.dataPtrNull, "hashmap.get.ok")
	startBlock := b.currentBlockInfo.exit
	afterBlock := b.insertBasicBlock("hashmap.get.after")
	loadBlock := b.insertBasicBlock("hashmap.get.got")
	b.CreateCondBr(ok, loadBlock, afterBlock)

	// Load the value.
	b.SetInsertPointAtEnd(loadBlock)
	load := b.CreateLoad(valueType, got, "hashmap.get.load")
	b.CreateBr(afterBlock)

	// Create the final result value.
	b.SetInsertPointAtEnd(afterBlock)
	b.currentBlockInfo.exit = afterBlock
	value := b.CreatePHI(valueType, "hashmap.get.value")
	value.AddIncoming([]llvm.Value{
		llvm.ConstNull(valueType), load,
	}, []llvm.BasicBlock{
		startBlock, loadBlock,
	})
	if expr.CommaOk {
		agg := llvm.Undef(b.ctx.StructType([]llvm.Type{
			valueType, b.i1,
		}, false))
		agg = b.CreateInsertValue(agg, value, 0, "")
		agg = b.CreateInsertValue(agg, ok, 1, "")
		value = agg
	}
	return value, nil
}

// createMapUpdate updates a map key to a given value, by creating an
// appropriate runtime call.
func (b *builder) createMapUpdate(instr *ssa.MapUpdate) {
	pos := getPos(instr)
	mapVal := instr.Map
	mapType := mapVal.Type().Underlying().(*types.Map)
	layout := b.getHashmapLayout(mapType, pos)
	llvmMapVal := b.getValue(mapVal, pos)

	// Create the hashmapSet call.
	mapKey := b.getValueStorage(instr.Key, "hashmap.set.key")
	params := []llvm.Value{llvmMapVal, layout, mapKey.ptr}
	dst := b.createRuntimeInvoke("hashmapSet", params, "hashmap.set.ptr")
	// TODO: add attributes to key type arg?
	b.endValueStorage(mapKey)
	// TODO: add attributes to result?

	// Store the value.
	b.storeValue(dst, instr.Value)
}

// createMapDelete deletes a key from a map by calling the appropriate runtime
// function. It is the implementation of the Go delete() builtin.
func (b *builder) createMapDelete(m, key ssa.Value, pos token.Pos) error {
	layout := b.getHashmapLayout(m.Type().Underlying().(*types.Map), pos)
	llvmMapVal := b.getValue(m, pos)
	keyType := key.Type().Underlying()
	if t, ok := keyType.(*types.Basic); ok && t.Info()&types.IsString != 0 {
		b.createRuntimeCall("hashmapStringDelete", []llvm.Value{
			llvmMapVal, layout, b.getValue(key, pos),
		}, "")
	} else {
		keyMem := b.getValueStorage(key, "hashmap.delete.key")
		args := []llvm.Value{llvmMapVal, layout, keyMem.ptr}
		if memCmpHasInterface(b.memCmpPattern(keyType)) {
			b.createRuntimeInvoke("hashmapDelete", args, "")
		} else {
			b.createRuntimeCall("hashmapDelete", args, "")
		}
		b.endValueStorage(keyMem)
	}
	return nil
}

func (b *builder) createMapDeleteMessy(mapType *types.Map, m, key llvm.Value, pos token.Pos) error {
	layout := b.getHashmapLayout(mapType, pos)
	keyType := mapType.Key().Underlying()
	if t, ok := keyType.(*types.Basic); ok && t.Info()&types.IsString != 0 {
		b.createRuntimeCall("hashmapStringDelete", []llvm.Value{
			m, layout, key,
		}, "")
	} else {
		keyMem, keySize := b.createTemporaryAlloca(b.getLLVMType(keyType), "hashmap.delete.key")
		b.CreateStore(key, keyMem)
		args := []llvm.Value{m, layout, keyMem}
		if memCmpHasInterface(b.memCmpPattern(keyType)) {
			b.createRuntimeInvoke("hashmapDelete", args, "")
		} else {
			b.createRuntimeCall("hashmapDelete", args, "")
		}
		b.emitLifetimeEnd(keyMem, keySize)
	}
	return nil
}

// Clear the given map.
func (b *builder) createMapClear(t *types.Map, m llvm.Value, pos token.Pos) {
	b.createRuntimeCall("hashmapClear", []llvm.Value{
		m, b.getHashmapLayout(t, pos),
	}, "")
}

// createMapIteratorNext lowers the *ssa.Next instruction for iterating over a
// map. It returns a tuple of {bool, key, value} with the result of the
// iteration.
func (b *builder) createMapIteratorNext(mv ssa.Value, m, it llvm.Value, pos token.Pos) llvm.Value {
	// Call hashmapNext.
	mapType := mv.Type().Underlying().(*types.Map)
	layout := b.getHashmapLayout(mapType, pos)
	call := b.createRuntimeCall("hashmapNext", []llvm.Value{
		m, layout, it,
	}, "hashmap.next")

	// Check if we got anything.
	// NOTE: We can compare either pointer, I just chose the key because it is first.
	keyPtr := b.CreateExtractValue(call, 0, "hashmap.next.key.ptr")
	ok := b.CreateICmp(llvm.IntNE, keyPtr, b.dataPtrNull, "hashmap.next.ok")
	startBlock := b.currentBlockInfo.exit
	afterBlock := b.insertBasicBlock("hashmap.next.after")
	loadBlock := b.insertBasicBlock("hashmap.next.load")
	b.CreateCondBr(ok, loadBlock, afterBlock)

	// Load the pair.
	b.SetInsertPointAtEnd(loadBlock)
	keyType := b.getLLVMType(mapType.Key())
	keyLoad := b.CreateLoad(keyType, keyPtr, "hashmap.next.key.load")
	valuePtr := b.CreateExtractValue(call, 1, "hashmap.next.value.ptr")
	valueType := b.getLLVMType(mapType.Elem())
	valueLoad := b.CreateLoad(valueType, valuePtr, "hashmap.next.value.load")
	b.CreateBr(afterBlock)

	// Create the final result value.
	b.SetInsertPointAtEnd(afterBlock)
	b.currentBlockInfo.exit = afterBlock
	key := b.CreatePHI(keyType, "hashmap.next.key")
	key.AddIncoming([]llvm.Value{
		llvm.ConstNull(keyType), keyLoad,
	}, []llvm.BasicBlock{
		startBlock, loadBlock,
	})
	value := b.CreatePHI(valueType, "hashmap.next.value")
	value.AddIncoming([]llvm.Value{
		llvm.ConstNull(valueType), valueLoad,
	}, []llvm.BasicBlock{
		startBlock, loadBlock,
	})
	agg := llvm.Undef(b.ctx.StructType([]llvm.Type{
		b.i1, keyType, valueType,
	}, false))
	agg = b.CreateInsertValue(agg, ok, 0, "")
	agg = b.CreateInsertValue(agg, key, 1, "")
	agg = b.CreateInsertValue(agg, value, 2, "")
	return agg
}

// hashmapCanonicalTypeName returns a string representation of the hash/equal
// operations needed for a type, stripping named types where the operation does
// not depend on the name. Pointer and channel names do not include the element
// type because their hash/equal operations only use the pointer word.
func hashmapCanonicalTypeName(t types.Type) string {
	switch t := t.Underlying().(type) {
	case *types.Basic:
		return t.Name()
	case *types.Pointer:
		return "*"
	case *types.Chan:
		switch t.Dir() {
		case types.SendRecv:
			return "chan"
		case types.SendOnly:
			return "chan<-"
		case types.RecvOnly:
			return "<-chan"
		}
	case *types.Interface:
		if t.NumMethods() == 0 {
			return "interface{}"
		}
		return t.String()
	case *types.Struct:
		var s strings.Builder
		s.WriteString("struct{")
		for i := 0; i < t.NumFields(); i++ {
			if i > 0 {
				s.WriteString("; ")
			}
			s.WriteString(hashmapCanonicalTypeName(t.Field(i).Type()))
		}
		return s.String() + "}"
	case *types.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), hashmapCanonicalTypeName(t.Elem()))
	}
	return t.String()
}
