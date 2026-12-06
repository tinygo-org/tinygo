target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

@runtime.gcStackObjects = external global ptr
@someGlobal = global i8 3
@ptrGlobal = global ptr null
@arrGlobal = global [8 x i8] zeroinitializer
@structGlobal = global {ptr, i32, [2 x ptr]} zeroinitializer
@ptrArrayGlobal = global [8 x ptr] zeroinitializer
@constantPtrGlobal = constant ptr @someGlobal

declare void @runtime.trackPointer(ptr nocapture readonly)

declare noalias nonnull ptr @runtime.alloc(i32, ptr)

declare i32 @runtime.gcGlobalRootCount()

declare ptr @runtime.gcGlobalRoot(i32)

declare i32 @runtime.gcGlobalRootSize(i32)

; Generic function that returns a pointer (that must be tracked).
define ptr @getPointer() {
    ret ptr @someGlobal
}

define ptr @needsStackSlots() {
  ; Tracked pointer. Although, in this case the value is immediately returned
  ; so tracking it is not really necessary.
  %ptr = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %ptr)
  call void @someArbitraryFunction()
  %val = load i8, ptr @someGlobal
  ret ptr %ptr
}

; Check some edge cases of pointer tracking.
define ptr @needsStackSlots2() {
  %ptr1 = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr1)
  call void @runtime.trackPointer(ptr %ptr1)
  call void @runtime.trackPointer(ptr %ptr1)

  ; Create a pointer that does not need to be tracked (but is tracked).
  %ptr2 = getelementptr i8, ptr @someGlobal, i32 0
  call void @runtime.trackPointer(ptr %ptr2)

  ; Here is finally the point where an allocation happens.
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %unused)

  ret ptr %ptr1
}

; Return a pointer from a caller. Because it doesn't allocate, no stack objects
; need to be created.
define ptr @noAllocatingFunction() {
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  ret ptr %ptr
}

define ptr @fibNext(ptr %x, ptr %y) {
  %x.val = load i8, ptr %x
  %y.val = load i8, ptr %y
  %out.val = add i8 %x.val, %y.val
  %out.alloc = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %out.alloc)
  store i8 %out.val, ptr %out.alloc
  ret ptr %out.alloc
}

define ptr @allocLoop() {
entry:
  %entry.x = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %entry.x)
  %entry.y = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %entry.y)
  store i8 1, ptr %entry.y
  br label %loop

loop:
  %prev.y = phi ptr [ %entry.y, %entry ], [ %prev.x, %loop ]
  %prev.x = phi ptr [ %entry.x, %entry ], [ %next.x, %loop ]
  call void @runtime.trackPointer(ptr %prev.x)
  call void @runtime.trackPointer(ptr %prev.y)
  %next.x = call ptr @fibNext(ptr %prev.x, ptr %prev.y)
  call void @runtime.trackPointer(ptr %next.x)
  %next.x.val = load i8, ptr %next.x
  %loop.done = icmp ult i8 40, %next.x.val
  br i1 %loop.done, label %end, label %loop

end:
  ret ptr %next.x
}

; Unlike @allocLoop above, the loop header phi here carries the only marker:
; neither incoming value is tracked on its own. This is what SimplifyCFG leaves
; behind when it sinks two runtime.trackPointer calls into a common successor
; and merges them. A slot for the phi alone roots whichever value the current
; iteration selected, so %loop.entry and %loop.next each need one too.
define ptr @loopPhiUntrackedInput(i1 %repeat) {
entry:
  %loop.entry = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br label %loop

loop:
  %loop.cur = phi ptr [ %loop.entry, %entry ], [ %loop.next, %loop ]
  call void @runtime.trackPointer(ptr %loop.cur)
  %loop.next = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %repeat, label %loop, label %end

end:
  ret ptr %loop.cur
}

; Nested loops merge the markers through one phi per loop, so the input of the
; inner phi is the outer phi rather than a plain value. Expanding only the
; inner one would leave %original unrooted once the outer loop repeats.
define ptr @nestedLoopPhiUntrackedInput(i1 %repeat.inner, i1 %repeat.outer) {
entry:
  %original = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br label %outer

outer:
  %outer.ptr = phi ptr [ %original, %entry ], [ %inner.ptr, %latch ]
  br label %inner

inner:
  %inner.ptr = phi ptr [ %outer.ptr, %outer ], [ %next, %inner ]
  call void @runtime.trackPointer(ptr %inner.ptr)
  %next = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %repeat.inner, label %inner, label %latch

latch:
  br i1 %repeat.outer, label %outer, label %end

end:
  ret ptr %original
}

define ptr @duplicateAcrossBranches(i1 %condition) {
entry:
  %original = call ptr @getPointer()
  br i1 %condition, label %left, label %right

left:
  call void @runtime.trackPointer(ptr %original)
  br label %join

right:
  call void @runtime.trackPointer(ptr %original)
  br label %join

join:
  call void @runtime.trackPointer(ptr %original)
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret ptr %original
}

define ptr @duplicateNestedLoopPhis(i1 %repeat.inner, i1 %repeat.outer) {
entry:
  %original = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %original)
  call void @runtime.trackPointer(ptr %original)
  br label %outer

outer:
  %outer.ptr = phi ptr [ %original, %entry ], [ %inner.ptr, %latch ]
  call void @runtime.trackPointer(ptr %outer.ptr)
  call void @runtime.trackPointer(ptr %outer.ptr)
  br label %inner

inner:
  %inner.ptr = phi ptr [ %outer.ptr, %outer ], [ %next, %inner ]
  call void @runtime.trackPointer(ptr %inner.ptr)
  call void @runtime.trackPointer(ptr %inner.ptr)
  %next = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %next)
  call void @runtime.trackPointer(ptr %next)
  br i1 %repeat.inner, label %inner, label %latch

latch:
  br i1 %repeat.outer, label %outer, label %end

end:
  ret ptr %inner.ptr
}

define ptr @duplicateAcyclicPhi(i1 %condition) {
entry:
  br i1 %condition, label %left, label %right

left:
  %left.ptr = call ptr @getPointer()
  br label %join

right:
  %right.ptr = call ptr @getPointer()
  br label %join

join:
  %merged = phi ptr [ %left.ptr, %left ], [ %right.ptr, %right ]
  call void @runtime.trackPointer(ptr %merged)
  call void @runtime.trackPointer(ptr %merged)
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret ptr %merged
}

declare ptr @arrayAlloc()

define void @testGEPBitcast() {
  %arr = call ptr @arrayAlloc()
  %arr.bitcast = getelementptr [32 x i8], ptr %arr, i32 0, i32 0
  call void @runtime.trackPointer(ptr %arr.bitcast)
  %other = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %other)
  ret void
}

define void @someArbitraryFunction() {
  ret void
}

define void @earlyPopRegression() {
  %x.alloc = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %x.alloc)
  ; At this point the pass used to pop the stack chain, resulting in a potential use-after-free during allocAndSave.
  musttail call void @allocAndSave(ptr %x.alloc)
  ret void
}

define void @allocAndSave(ptr %x) {
  %y = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %y)
  store ptr %y, ptr %x
  store ptr %x, ptr @ptrGlobal
  ret void
}

declare void @"(internal/task).Pause"()

define ptr @getAndPause() {
	%ptr = call ptr @getPointer()
	call void @runtime.trackPointer(ptr %ptr)
	; Calling a function with unknown memory access forces stack slot creation.
	call void @"(internal/task).Pause"()
	ret ptr %ptr
}

; Function Attrs: memory(readwrite)
declare void @externCallWithMemAttr() #0

define ptr @getAndCallWithMemAttr() {
	%ptr = call ptr @getPointer()
	call void @runtime.trackPointer(ptr %ptr)
	; Calling an external function which may access non-arg memory forces stack slot creation.
	call void @externCallWithMemAttr()
	ret ptr %ptr
}

; Generic function that returns a slice (that must be tracked).
define {ptr, i32, i32} @getSlice() {
  ret {ptr, i32, i32} {ptr @someGlobal, i32 8, i32 8}
}

define i32 @copyToSlice(ptr %src.ptr, i32 %src.len, i32 %src.cap) {
  %dst = call {ptr, i32, i32} @getSlice()
  %dst.ptr = extractvalue {ptr, i32, i32} %dst, 0
  call void @runtime.trackPointer(ptr %dst.ptr)
  %dst.len = extractvalue {ptr, i32, i32} %dst, 1
  ; Math intrinsics do not need stack slots.
  %minLen = call i32 @llvm.umin.i32(i32 %dst.len, i32 %src.len)
  ; Intrinsics which only access argument memory do not need stack slots.
  call void @llvm.memmove.p0.p0.i32(ptr %dst.ptr, ptr %src.ptr, i32 %minLen, i1 false)
  ret i32 %minLen
}

; A panic helper can allocate, but it only returns while a panic unwinds.
define void @runtime.lookupPanic() {
  %unused = call ptr @runtime.alloc(i32 4, ptr null)
  ret void
}

; Calling only a panic helper does not need stack slots.
define ptr @onlyPanics(i1 %fail) {
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  br i1 %fail, label %throw, label %done

throw:
  call void @runtime.lookupPanic()
  unreachable

done:
  ret ptr %ptr
}

; Another call that can allocate still needs them.
define ptr @panicsAndAllocates(i1 %fail) {
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  br i1 %fail, label %throw, label %done

throw:
  call void @runtime.lookupPanic()
  unreachable

done:
  %unused = call ptr @runtime.alloc(i32 4, ptr null)
  ret ptr %ptr
}

; Function Attrs: nocallback nofree nosync nounwind speculatable willreturn memory(none)
declare i32 @llvm.umin.i32(i32, i32) #1

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: readwrite)
declare void @llvm.memmove.p0.p0.i32(ptr nocapture writeonly, ptr nocapture readonly, i32, i1 immarg) #2

attributes #0 = { memory(readwrite) }
attributes #1 = { nocallback nofree nosync nounwind speculatable willreturn memory(none) }
attributes #2 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }

; An interior pointer keeps its base live, so the base needs a slot.
define i8 @derivedPointerKeepsBase() {
  %base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %base)
  %field = getelementptr i8, ptr %base, i32 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = load i8, ptr %field
  ret i8 %val
}

; The same through an integer round trip.
define i8 @ptrToIntKeepsBase() {
  %base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %base)
  %int = ptrtoint ptr %base to i32
  %int.field = add i32 %int, 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %field = inttoptr i32 %int.field to ptr
  %val = load i8, ptr %field
  ret i8 %val
}

; The slot is only written on the path that can allocate.
define ptr @storeOnlyOnSlowPath(i1 %fast) {
entry:
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  br i1 %fast, label %return, label %slow

slow:
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br label %return

return:
  ret ptr %ptr
}

; The slot is written once before the loop rather than on every iteration.
define ptr @storeHoistedOutOfLoop(i1 %skip, i32 %n) {
entry:
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  br i1 %skip, label %return, label %preheader

preheader:
  br label %loop

loop:
  %i = phi i32 [ 0, %preheader ], [ %i.next, %loop ]
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %i.next = add i32 %i, 1
  %done = icmp eq i32 %i.next, %n
  br i1 %done, label %return, label %loop

return:
  ret ptr %ptr
}

; Neither base exists on both paths into %join, so a base phi carries the
; object the merged interior pointer points into.
define i8 @mergedInteriorPointer(i1 %condition) {
entry:
  br i1 %condition, label %left, label %right

left:
  %left.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %left.base)
  %left.field = getelementptr i8, ptr %left.base, i32 4
  br label %join

right:
  %right.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %right.base)
  %right.field = getelementptr i8, ptr %right.base, i32 4
  br label %join

join:
  %field = phi ptr [ %left.field, %left ], [ %right.field, %right ]
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = load i8, ptr %field
  ret i8 %val
}

; Issue 6607: %result is dead by the next iteration's first allocation, so its
; slot is cleared after the last allocation that needs it.
define void @clearDeadSlot(i1 %repeat) {
entry:
  br label %loop

loop:
  %result = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %result)
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store i8 1, ptr %result
  br i1 %repeat, label %loop, label %end

end:
  ret void
}

; No clear is needed when no safe point can see the slot again.
define void @noClearAtEnd() {
  %result = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %result)
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store i8 1, ptr %result
  ret void
}

; The tracked pointer is extracted from %slice, so a later use of %slice keeps
; it live.
define {ptr, i32, i32} @aggregateUseKeepsRoot() {
  %slice = call {ptr, i32, i32} @getSlice()
  %slice.ptr = extractvalue {ptr, i32, i32} %slice, 0
  call void @runtime.trackPointer(ptr %slice.ptr)
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret {ptr, i32, i32} %slice
}

; The same for a second extract of the pointer.
define i8 @secondExtractKeepsRoot() {
  %slice = call {ptr, i32, i32} @getSlice()
  %slice.ptr = extractvalue {ptr, i32, i32} %slice, 0
  call void @runtime.trackPointer(ptr %slice.ptr)
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %again = extractvalue {ptr, i32, i32} %slice, 0
  %val = load i8, ptr %again
  ret i8 %val
}

; The slot of a merged aggregate holds only its pointer.
define {ptr, i32, i32} @aggregatePhi(i1 %condition) {
entry:
  br i1 %condition, label %left, label %right

left:
  %left.ptr = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %left.ptr)
  %left.slice = insertvalue {ptr, i32, i32} {ptr null, i32 8, i32 8}, ptr %left.ptr, 0
  br label %join

right:
  %right.ptr = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %right.ptr)
  %right.slice = insertvalue {ptr, i32, i32} {ptr null, i32 8, i32 8}, ptr %right.ptr, 0
  br label %join

join:
  %slice = phi {ptr, i32, i32} [ %left.slice, %left ], [ %right.slice, %right ]
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret {ptr, i32, i32} %slice
}

; One base phi is not enough for two pointers, so each pointer in the merged
; aggregate gets a slot.
define {ptr, ptr} @aggregatePhiTwoPointers(i1 %condition) {
entry:
  br i1 %condition, label %left, label %right

left:
  %left.a = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %left.a)
  %left.b = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %left.b)
  %left.0 = insertvalue {ptr, ptr} zeroinitializer, ptr %left.a, 0
  %left.pair = insertvalue {ptr, ptr} %left.0, ptr %left.b, 1
  br label %join

right:
  %right.a = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %right.a)
  %right.b = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %right.b)
  %right.0 = insertvalue {ptr, ptr} zeroinitializer, ptr %right.a, 0
  %right.pair = insertvalue {ptr, ptr} %right.0, ptr %right.b, 1
  br label %join

join:
  %pair = phi {ptr, ptr} [ %left.pair, %left ], [ %right.pair, %right ]
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret {ptr, ptr} %pair
}

; The slot of a merged integer holds the pointer it was made from. The past
; the end address itself would not keep the object alive.
define i8 @integerPhi(i1 %condition) {
entry:
  br i1 %condition, label %left, label %right

left:
  %left.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %left.base)
  %left.int = ptrtoint ptr %left.base to i32
  %left.end = add i32 %left.int, 8
  br label %join

right:
  %right.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %right.base)
  %right.int = ptrtoint ptr %right.base to i32
  %right.end = add i32 %right.int, 8
  br label %join

join:
  %end = phi i32 [ %left.end, %left ], [ %right.end, %right ]
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %last.int = sub i32 %end, 1
  %last = inttoptr i32 %last.int to ptr
  %val = load i8, ptr %last
  ret i8 %val
}

; The base phi of a loop keeps the object of the previous iteration alive
; while its interior pointer is still used.
define void @loopBasePhi(i1 %repeat) {
entry:
  br label %loop

loop:
  %field = phi ptr [ @someGlobal, %entry ], [ %next.field, %loop ]
  %next = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  call void @runtime.trackPointer(ptr %next)
  store i8 1, ptr %field
  %next.field = getelementptr i8, ptr %next, i32 4
  br i1 %repeat, label %loop, label %end

end:
  ret void
}

; Inline assembly is treated as a point where a collection can happen.
define ptr @inlineAsmSafePoint() {
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  call void asm "", ""()
  ret ptr %ptr
}

; The stack object is only linked on the path that can allocate, and the
; return on the other path does not unlink it.
define ptr @pushOnlyOnSlowPath(i1 %fast) {
entry:
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  br i1 %fast, label %fast.return, label %slow

fast.return:
  ret ptr %ptr

slow:
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret ptr %ptr
}

; A pointer stored in an alloca keeps its own slot, since later passes may
; promote the alloca to registers.
define ptr @storedInAlloca(i1 %which) {
entry:
  %array = alloca [2 x ptr], align 4
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  %elem = getelementptr inbounds [2 x ptr], ptr %array, i32 0, i32 1
  store ptr %ptr, ptr %elem, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %index = zext i1 %which to i32
  %load.addr = getelementptr inbounds [2 x ptr], ptr %array, i32 0, i32 %index
  %load = load ptr, ptr %load.addr, align 4
  ret ptr %load
}

declare void @hostCall(ptr) #0

; A host import is a safe point even if it only accesses argument memory,
; since the host can call back into Go.
define ptr @hostImportSafePoint() {
  %ptr = call ptr @getPointer()
  call void @runtime.trackPointer(ptr %ptr)
  call void @hostCall(ptr null)
  ret ptr %ptr
}

attributes #0 = { memory(argmem: readwrite) "wasm-import-module"="env" "wasm-import-name"="hostCall" }
