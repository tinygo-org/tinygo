target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

@runtime.stackChainStart = internal global ptr null
@someGlobal = global i8 3
@ptrGlobal = global ptr null
@arrGlobal = global [8 x i8] zeroinitializer
@structGlobal = global { ptr, i32, [2 x ptr] } zeroinitializer
@ptrArrayGlobal = global [8 x ptr] zeroinitializer
@constantPtrGlobal = constant ptr @someGlobal
@runtime.gcGlobalRoots = internal constant [4 x { ptr, i32 }] [{ ptr, i32 } { ptr @ptrGlobal, i32 4 }, { ptr, i32 } { ptr @structGlobal, i32 4 }, { ptr, i32 } { ptr getelementptr (i8, ptr @structGlobal, i32 8), i32 8 }, { ptr, i32 } { ptr @ptrArrayGlobal, i32 32 }]

declare void @runtime.trackPointer(ptr readonly captures(none))

declare noalias nonnull ptr @runtime.alloc(i32, ptr)

define i32 @runtime.gcGlobalRootCount() {
entry:
  ret i32 4
}

define ptr @runtime.gcGlobalRoot(i32 %0) {
entry:
  %1 = getelementptr inbounds [4 x { ptr, i32 }], ptr @runtime.gcGlobalRoots, i32 0, i32 %0
  %2 = getelementptr inbounds nuw { ptr, i32 }, ptr %1, i32 0, i32 0
  %3 = load ptr, ptr %2, align 4
  ret ptr %3
}

define i32 @runtime.gcGlobalRootSize(i32 %0) {
entry:
  %1 = getelementptr inbounds [4 x { ptr, i32 }], ptr @runtime.gcGlobalRoots, i32 0, i32 %0
  %2 = getelementptr inbounds nuw { ptr, i32 }, ptr %1, i32 0, i32 1
  %3 = load i32, ptr %2, align 4
  ret i32 %3
}

define ptr @getPointer() {
  ret ptr @someGlobal
}

define ptr @needsStackSlots() {
  %ptr = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @someArbitraryFunction()
  %val = load i8, ptr @someGlobal, align 1
  ret ptr %ptr
}

define ptr @needsStackSlots2() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr1 = call ptr @getPointer()
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr1, ptr %2, align 4
  %ptr2 = getelementptr i8, ptr @someGlobal, i32 0
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr1
}

define ptr @noAllocatingFunction() {
  %ptr = call ptr @getPointer()
  ret ptr %ptr
}

define ptr @fibNext(ptr %x, ptr %y) {
  %x.val = load i8, ptr %x, align 1
  %y.val = load i8, ptr %y, align 1
  %out.val = add i8 %x.val, %y.val
  %out.alloc = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  store i8 %out.val, ptr %out.alloc, align 1
  ret ptr %out.alloc
}

define ptr @allocLoop() {
entry:
  %gc.stackobject = alloca { ptr, ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  %2 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 2
  store ptr null, ptr %2, align 4
  %entry.x = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %entry.x, ptr %3, align 4
  %entry.y = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  store i8 1, ptr %entry.y, align 1
  br label %loop

loop:                                             ; preds = %loop, %entry
  %prev.y = phi ptr [ %entry.y, %entry ], [ %prev.x, %loop ]
  %prev.x = phi ptr [ %entry.x, %entry ], [ %next.x, %loop ]
  %4 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %prev.y, ptr %4, align 4
  %5 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 2
  store ptr %prev.x, ptr %5, align 4
  %next.x = call ptr @fibNext(ptr %prev.x, ptr %prev.y)
  %next.x.val = load i8, ptr %next.x, align 1
  %loop.done = icmp ult i8 40, %next.x.val
  br i1 %loop.done, label %end, label %loop

end:                                              ; preds = %loop
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %next.x
}

define ptr @loopPhiUntrackedInput(i1 %repeat) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  %loop.entry = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br label %loop

loop:                                             ; preds = %loop, %entry
  %loop.cur = phi ptr [ %loop.entry, %entry ], [ %loop.next, %loop ]
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %loop.cur, ptr %2, align 4
  %loop.next = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %repeat, label %loop, label %end

end:                                              ; preds = %loop
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %loop.cur
}

define ptr @nestedLoopPhiUntrackedInput(i1 %repeat.inner, i1 %repeat.outer) {
entry:
  %gc.stackobject = alloca { ptr, ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  %2 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 2
  store ptr null, ptr %2, align 4
  %original = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %original, ptr %3, align 4
  br label %outer

outer:                                            ; preds = %latch, %entry
  %outer.ptr = phi ptr [ %original, %entry ], [ %inner.ptr, %latch ]
  br label %inner

inner:                                            ; preds = %inner, %outer
  %inner.ptr = phi ptr [ %outer.ptr, %outer ], [ %next, %inner ]
  %4 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 2
  store ptr %inner.ptr, ptr %4, align 4
  %next = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %repeat.inner, label %inner, label %latch

latch:                                            ; preds = %inner
  br i1 %repeat.outer, label %outer, label %end

end:                                              ; preds = %latch
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %original
}

define ptr @duplicateAcrossBranches(i1 %condition) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %original = call ptr @getPointer()
  br i1 %condition, label %left, label %right

left:                                             ; preds = %entry
  br label %join

right:                                            ; preds = %entry
  br label %join

join:                                             ; preds = %right, %left
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %original, ptr %1, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %original
}

define ptr @duplicateNestedLoopPhis(i1 %repeat.inner, i1 %repeat.outer) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %original = call ptr @getPointer()
  br label %outer

outer:                                            ; preds = %latch, %entry
  %outer.ptr = phi ptr [ %original, %entry ], [ %inner.ptr, %latch ]
  br label %inner

inner:                                            ; preds = %inner, %outer
  %inner.ptr = phi ptr [ %outer.ptr, %outer ], [ %next, %inner ]
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %inner.ptr, ptr %1, align 4
  %next = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %repeat.inner, label %inner, label %latch

latch:                                            ; preds = %inner
  br i1 %repeat.outer, label %outer, label %end

end:                                              ; preds = %latch
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %inner.ptr
}

define ptr @duplicateAcyclicPhi(i1 %condition) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  br i1 %condition, label %left, label %right

left:                                             ; preds = %entry
  %left.ptr = call ptr @getPointer()
  br label %join

right:                                            ; preds = %entry
  %right.ptr = call ptr @getPointer()
  br label %join

join:                                             ; preds = %right, %left
  %merged = phi ptr [ %left.ptr, %left ], [ %right.ptr, %right ]
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %merged, ptr %1, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %merged
}

declare ptr @arrayAlloc()

define void @testGEPBitcast() {
  %arr = call ptr @arrayAlloc()
  %arr.bitcast = getelementptr [32 x i8], ptr %arr, i32 0, i32 0
  %other = call ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  ret void
}

define void @someArbitraryFunction() {
  ret void
}

define void @earlyPopRegression() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %2, align 4
  %x.alloc = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %x.alloc, ptr %3, align 4
  call void @allocAndSave(ptr %x.alloc)
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret void
}

define void @allocAndSave(ptr %x) {
  %y = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %y, ptr %x, align 4
  store ptr %x, ptr @ptrGlobal, align 4
  ret void
}

declare void @"(internal/task).Pause"()

define ptr @getAndPause() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr = call ptr @getPointer()
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %2, align 4
  call void @"(internal/task).Pause"()
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr
}

; Function Attrs: memory(readwrite)
declare void @externCallWithMemAttr() #0

define ptr @getAndCallWithMemAttr() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr = call ptr @getPointer()
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %2, align 4
  call void @externCallWithMemAttr()
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr
}

define { ptr, i32, i32 } @getSlice() {
  ret { ptr, i32, i32 } { ptr @someGlobal, i32 8, i32 8 }
}

define i32 @copyToSlice(ptr %src.ptr, i32 %src.len, i32 %src.cap) {
  %dst = call { ptr, i32, i32 } @getSlice()
  %dst.ptr = extractvalue { ptr, i32, i32 } %dst, 0
  %dst.len = extractvalue { ptr, i32, i32 } %dst, 1
  %minLen = call i32 @llvm.umin.i32(i32 %dst.len, i32 %src.len)
  call void @llvm.memmove.p0.p0.i32(ptr %dst.ptr, ptr %src.ptr, i32 %minLen, i1 false)
  ret i32 %minLen
}

define void @runtime.lookupPanic() {
  %unused = call ptr @runtime.alloc(i32 4, ptr null)
  ret void
}

define ptr @onlyPanics(i1 %fail) {
  %ptr = call ptr @getPointer()
  br i1 %fail, label %throw, label %done

throw:                                            ; preds = %0
  call void @runtime.lookupPanic()
  unreachable

done:                                             ; preds = %0
  ret ptr %ptr
}

define ptr @panicsAndAllocates(i1 %fail) {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr = call ptr @getPointer()
  br i1 %fail, label %throw, label %done

throw:                                            ; preds = %0
  call void @runtime.lookupPanic()
  unreachable

done:                                             ; preds = %0
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %2, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr null)
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr
}

; Function Attrs: nocallback nocreateundeforpoison nofree nosync nounwind speculatable willreturn memory(none)
declare i32 @llvm.umin.i32(i32, i32) #1

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: readwrite)
declare void @llvm.memmove.p0.p0.i32(ptr writeonly captures(none), ptr readonly captures(none), i32, i1 immarg) #2

define i8 @derivedPointerKeepsBase() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %2, align 4
  %base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %base, ptr %3, align 4
  %field = getelementptr i8, ptr %base, i32 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = load i8, ptr %field, align 1
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret i8 %val
}

define i8 @ptrToIntKeepsBase() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %2, align 4
  %base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %base, ptr %3, align 4
  %int = ptrtoint ptr %base to i32
  %int.field = add i32 %int, 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %field = inttoptr i32 %int.field to ptr
  %val = load i8, ptr %field, align 1
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret i8 %val
}

define ptr @storeOnlyOnSlowPath(i1 %fast) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr = call ptr @getPointer()
  br i1 %fast, label %return, label %slow

slow:                                             ; preds = %entry
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %1, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br label %return

return:                                           ; preds = %slow, %entry
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr
}

define ptr @storeHoistedOutOfLoop(i1 %skip, i32 %n) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr = call ptr @getPointer()
  br i1 %skip, label %return, label %preheader

preheader:                                        ; preds = %entry
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %1, align 4
  br label %loop

loop:                                             ; preds = %loop, %preheader
  %i = phi i32 [ 0, %preheader ], [ %i.next, %loop ]
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %i.next = add i32 %i, 1
  %done = icmp eq i32 %i.next, %n
  br i1 %done, label %return, label %loop

return:                                           ; preds = %loop, %entry
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr
}

define i8 @mergedInteriorPointer(i1 %condition) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  br i1 %condition, label %left, label %right

left:                                             ; preds = %entry
  %left.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %left.field = getelementptr i8, ptr %left.base, i32 4
  br label %join

right:                                            ; preds = %entry
  %right.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %right.field = getelementptr i8, ptr %right.base, i32 4
  br label %join

join:                                             ; preds = %right, %left
  %gc.base = phi ptr [ %left.base, %left ], [ %right.base, %right ]
  %field = phi ptr [ %left.field, %left ], [ %right.field, %right ]
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %gc.base, ptr %2, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = load i8, ptr %field, align 1
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret i8 %val
}

define void @clearDeadSlot(i1 %repeat) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  %result = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %result, ptr %2, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %3, align 4
  store i8 1, ptr %result, align 1
  br i1 %repeat, label %loop, label %end

end:                                              ; preds = %loop
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret void
}

define void @noClearAtEnd() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %2, align 4
  %result = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %result, ptr %3, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store i8 1, ptr %result, align 1
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret void
}

define { ptr, i32, i32 } @aggregateUseKeepsRoot() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %slice = call { ptr, i32, i32 } @getSlice()
  %2 = extractvalue { ptr, i32, i32 } %slice, 0
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %2, ptr %3, align 4
  %slice.ptr = extractvalue { ptr, i32, i32 } %slice, 0
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret { ptr, i32, i32 } %slice
}

define i8 @secondExtractKeepsRoot() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %slice = call { ptr, i32, i32 } @getSlice()
  %2 = extractvalue { ptr, i32, i32 } %slice, 0
  %3 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %2, ptr %3, align 4
  %slice.ptr = extractvalue { ptr, i32, i32 } %slice, 0
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %again = extractvalue { ptr, i32, i32 } %slice, 0
  %val = load i8, ptr %again, align 1
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret i8 %val
}

define { ptr, i32, i32 } @aggregatePhi(i1 %condition) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  br i1 %condition, label %left, label %right

left:                                             ; preds = %entry
  %left.ptr = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %left.slice = insertvalue { ptr, i32, i32 } { ptr null, i32 8, i32 8 }, ptr %left.ptr, 0
  br label %join

right:                                            ; preds = %entry
  %right.ptr = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %right.slice = insertvalue { ptr, i32, i32 } { ptr null, i32 8, i32 8 }, ptr %right.ptr, 0
  br label %join

join:                                             ; preds = %right, %left
  %gc.base = phi ptr [ %left.ptr, %left ], [ %right.ptr, %right ]
  %slice = phi { ptr, i32, i32 } [ %left.slice, %left ], [ %right.slice, %right ]
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %gc.base, ptr %2, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret { ptr, i32, i32 } %slice
}

define { ptr, ptr } @aggregatePhiTwoPointers(i1 %condition) {
entry:
  %gc.stackobject = alloca { ptr, ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  %2 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 2
  store ptr null, ptr %2, align 4
  br i1 %condition, label %left, label %right

left:                                             ; preds = %entry
  %left.a = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %3 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %left.a, ptr %3, align 4
  %left.b = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %left.0 = insertvalue { ptr, ptr } zeroinitializer, ptr %left.a, 0
  %left.pair = insertvalue { ptr, ptr } %left.0, ptr %left.b, 1
  br label %join

right:                                            ; preds = %entry
  %right.a = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %4 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %right.a, ptr %4, align 4
  %right.b = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %right.0 = insertvalue { ptr, ptr } zeroinitializer, ptr %right.a, 0
  %right.pair = insertvalue { ptr, ptr } %right.0, ptr %right.b, 1
  br label %join

join:                                             ; preds = %right, %left
  %pair = phi { ptr, ptr } [ %left.pair, %left ], [ %right.pair, %right ]
  %5 = extractvalue { ptr, ptr } %pair, 0
  %6 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %5, ptr %6, align 4
  %7 = extractvalue { ptr, ptr } %pair, 1
  %8 = getelementptr { ptr, ptr, ptr }, ptr %gc.stackobject, i32 0, i32 2
  store ptr %7, ptr %8, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret { ptr, ptr } %pair
}

define i8 @integerPhi(i1 %condition) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr null, ptr %1, align 4
  br i1 %condition, label %left, label %right

left:                                             ; preds = %entry
  %left.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %left.int = ptrtoint ptr %left.base to i32
  %left.end = add i32 %left.int, 8
  br label %join

right:                                            ; preds = %entry
  %right.base = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %right.int = ptrtoint ptr %right.base to i32
  %right.end = add i32 %right.int, 8
  br label %join

join:                                             ; preds = %right, %left
  %gc.base = phi ptr [ %left.base, %left ], [ %right.base, %right ]
  %end = phi i32 [ %left.end, %left ], [ %right.end, %right ]
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %gc.base, ptr %2, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %last.int = sub i32 %end, 1
  %last = inttoptr i32 %last.int to ptr
  %val = load i8, ptr %last, align 1
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret i8 %val
}

define void @loopBasePhi(i1 %repeat) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  %gc.base = phi ptr [ null, %entry ], [ %next, %loop ]
  %field = phi ptr [ @someGlobal, %entry ], [ %next.field, %loop ]
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %gc.base, ptr %1, align 4
  %next = call ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store i8 1, ptr %field, align 1
  %next.field = getelementptr i8, ptr %next, i32 4
  br i1 %repeat, label %loop, label %end

end:                                              ; preds = %loop
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret void
}

define ptr @inlineAsmSafePoint() {
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %1 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %1, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %ptr = call ptr @getPointer()
  %2 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %2, align 4
  call void asm "", ""()
  store ptr %1, ptr @runtime.stackChainStart, align 4
  ret ptr %ptr
}

define ptr @storedInAlloca(i1 %which) {
entry:
  %gc.stackobject = alloca { ptr, ptr }, align 8
  %0 = load ptr, ptr @runtime.stackChainStart, align 4
  store ptr %0, ptr %gc.stackobject, align 4
  store ptr %gc.stackobject, ptr @runtime.stackChainStart, align 4
  %array = alloca [2 x ptr], align 4
  %ptr = call ptr @getPointer()
  %1 = getelementptr { ptr, ptr }, ptr %gc.stackobject, i32 0, i32 1
  store ptr %ptr, ptr %1, align 4
  %elem = getelementptr inbounds [2 x ptr], ptr %array, i32 0, i32 1
  store ptr %ptr, ptr %elem, align 4
  %unused = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %index = zext i1 %which to i32
  %load.addr = getelementptr inbounds [2 x ptr], ptr %array, i32 0, i32 %index
  %load = load ptr, ptr %load.addr, align 4
  store ptr %0, ptr @runtime.stackChainStart, align 4
  ret ptr %load
}

attributes #0 = { memory(readwrite) }
attributes #1 = { nocallback nocreateundeforpoison nofree nosync nounwind speculatable willreturn memory(none) }
attributes #2 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }
