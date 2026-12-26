target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@runtime.zeroSizedAlloc = internal global i8 0, align 1
@escapedInt = global i32 0
@escapedPtr = global ptr null

declare nonnull ptr @runtime.alloc(i32, ptr)

define void @testInt() {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  store i32 5, ptr %stackalloc, align 4
  ret void
}

define i16 @testArray() {
  %stackalloc = alloca [6 x i8], align 4
  store [6 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc.1 = getelementptr i16, ptr %stackalloc, i32 1
  store i16 5, ptr %alloc.1, align 2
  %alloc.2 = getelementptr i16, ptr %stackalloc, i32 2
  %val = load i16, ptr %alloc.2, align 2
  ret i16 %val
}

define void @testSmallAlign() {
  %stackalloc = alloca [1 x i8], align 4
  store [1 x i8] zeroinitializer, ptr %stackalloc, align 4
  store i8 5, ptr %stackalloc, align 1
  ret void
}

define void @testUnknownAlign() {
  %stackalloc4 = alloca [32 x i8], align 8
  %stackalloc3 = alloca [24 x i8], align 8
  %stackalloc2 = alloca [12 x i8], align 8
  %stackalloc1 = alloca [6 x i8], align 8
  %stackalloc = alloca [3 x i8], align 8
  store [32 x i8] zeroinitializer, ptr %stackalloc4, align 8
  store i8 5, ptr %stackalloc4, align 1
  store [24 x i8] zeroinitializer, ptr %stackalloc3, align 8
  store i16 5, ptr %stackalloc3, align 2
  store [12 x i8] zeroinitializer, ptr %stackalloc2, align 8
  store i16 5, ptr %stackalloc2, align 2
  store [6 x i8] zeroinitializer, ptr %stackalloc1, align 8
  store i16 5, ptr %stackalloc1, align 2
  store [3 x i8] zeroinitializer, ptr %stackalloc, align 8
  store i16 5, ptr %stackalloc, align 2
  ret void
}

define void @testEscapingCall() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = call ptr @escapeIntPtr(ptr %alloc)
  ret void
}

define void @testEscapingCall2() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = call ptr @escapeIntPtrSometimes(ptr %alloc, ptr %alloc)
  ret void
}

define void @testNonEscapingCall() {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %val = call ptr @noescapeIntPtr(ptr %stackalloc)
  ret void
}

define ptr @testEscapingReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret ptr %alloc
}

define void @testNonEscapingLoop() {
entry:
  %stackalloc = alloca [4 x i8], align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %ptr = call ptr @noescapeIntPtr(ptr %stackalloc)
  %result = icmp eq ptr null, %ptr
  br i1 %result, label %loop, label %end

end:                                              ; preds = %loop
  ret void
}

define i32 @testNonEscapingSelect(i1 %condition, ptr %other) {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %selected = select i1 %condition, ptr %stackalloc, ptr %other
  %value = load i32, ptr %selected, align 4
  ret i32 %value
}

define ptr @testEscapingSelect(i1 %condition, ptr %other) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %selected = select i1 %condition, ptr %alloc, ptr %other
  ret ptr %selected
}

define i32 @testNonEscapingPhi(i1 %condition, ptr %other) {
entry:
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  br i1 %condition, label %allocated, label %existing

allocated:                                        ; preds = %entry
  br label %merge

existing:                                         ; preds = %entry
  br label %merge

merge:                                            ; preds = %existing, %allocated
  %selected = phi ptr [ %stackalloc, %allocated ], [ %other, %existing ]
  %value = load i32, ptr %selected, align 4
  ret i32 %value
}

define ptr @testEscapingPhi(i1 %condition, ptr %other) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %condition, label %allocated, label %existing

allocated:                                        ; preds = %entry
  br label %merge

existing:                                         ; preds = %entry
  br label %merge

merge:                                            ; preds = %existing, %allocated
  %selected = phi ptr [ %alloc, %allocated ], [ %other, %existing ]
  ret ptr %selected
}

define i32 @testLoopCarriedPhi(i32 %count, ptr %initial) {
entry:
  br label %loop

loop:                                             ; preds = %loop, %entry
  %index = phi i32 [ 0, %entry ], [ %next, %loop ]
  %previous = phi ptr [ %initial, %entry ], [ %alloc, %loop ]
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store i32 %index, ptr %alloc, align 4
  %value = load i32, ptr %previous, align 4
  %next = add i32 %index, 1
  %done = icmp eq i32 %next, %count
  br i1 %done, label %end, label %loop

end:                                              ; preds = %loop
  ret i32 %value
}

define i32 @testPointerPhiCycle(i1 %condition) {
entry:
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  %selected = phi ptr [ %stackalloc, %entry ], [ %next, %loop ]
  %next = getelementptr i8, ptr %selected, i32 0
  br i1 %condition, label %loop, label %end

end:                                              ; preds = %loop
  %value = load i32, ptr %selected, align 4
  ret i32 %value
}

define void @testZeroSizedAlloc() {
  %ptr = call ptr @noescapeIntPtr(ptr @runtime.zeroSizedAlloc)
  ret void
}

define { ptr, ptr } @testEscapingReturnedAggregate() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %result = call { i32, { ptr, ptr } } @wrapInAggregate(ptr %alloc)
  %err = extractvalue { i32, { ptr, ptr } } %result, 1
  ret { ptr, ptr } %err
}

define i32 @testNonEscapingReturnedAggregate() {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %result = call { i32, { ptr, ptr } } @wrapInAggregate(ptr %stackalloc)
  %n = extractvalue { i32, { ptr, ptr } } %result, 0
  ret i32 %n
}

define { i32, { ptr, ptr } } @wrapInAggregate(ptr %p) {
  %itf = insertvalue { ptr, ptr } { ptr null, ptr undef }, ptr %p, 1
  %result = insertvalue { i32, { ptr, ptr } } { i32 1, { ptr, ptr } undef }, { ptr, ptr } %itf, 1
  ret { i32, { ptr, ptr } } %result
}

define void @testStackCap() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr))
  store i32 5, ptr %alloc, align 4
  ret void
}

define void @testNoStackCap() {
  %stackalloc = alloca [1024 x i8], align 4
  call void @llvm.lifetime.start.p0(ptr %stackalloc)
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 1024, i1 false)
  store i32 5, ptr %stackalloc, align 4
  call void @llvm.lifetime.end.p0(ptr %stackalloc)
  ret void
}

define void @testNoStackCapOtherBlock() {
entry:
  %stackalloc = alloca [1024 x i8], align 4
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 1024, i1 false)
  br label %next

next:                                             ; preds = %entry
  store i32 5, ptr %stackalloc, align 4
  ret void
}

define ptr @testNoStackCapEscaping() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  ret ptr %alloc
}

define i32 @testNoStackCapSelect(i1 %cond, ptr %other) {
  %stackalloc = alloca [1024 x i8], align 4
  call void @llvm.lifetime.start.p0(ptr %stackalloc)
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 1024, i1 false)
  %ptr = select i1 %cond, ptr %stackalloc, ptr %other
  %value = load i32, ptr %ptr, align 4
  call void @llvm.lifetime.end.p0(ptr %stackalloc)
  ret i32 %value
}

define i32 @testNoStackCapAggregate() {
  %stackalloc = alloca [1024 x i8], align 4
  call void @llvm.lifetime.start.p0(ptr %stackalloc)
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 1024, i1 false)
  %agg = insertvalue { ptr, i32 } undef, ptr %stackalloc, 0
  %ptr = extractvalue { ptr, i32 } %agg, 0
  %value = load i32, ptr %ptr, align 4
  call void @llvm.lifetime.end.p0(ptr %stackalloc)
  ret i32 %value
}

define i32 @testNoStackCapReturned() {
  %stackalloc = alloca [1024 x i8], align 4
  call void @llvm.lifetime.start.p0(ptr %stackalloc)
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 1024, i1 false)
  %ptr = call ptr @returnIntPtr(ptr %stackalloc)
  %value = load i32, ptr %ptr, align 4
  call void @llvm.lifetime.end.p0(ptr %stackalloc)
  ret i32 %value
}

define i32 @testNoStackCapStoredInSlot() {
  %stackalloc1 = alloca [4 x i8], align 4
  %stackalloc = alloca [1024 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc1, align 4
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 1024, i1 false)
  store i32 5, ptr %stackalloc, align 4
  store ptr %stackalloc, ptr %stackalloc1, align 4
  call void @noescapeIntPtr(ptr null)
  %p = load ptr, ptr %stackalloc1, align 4
  %value = load i32, ptr %p, align 4
  ret i32 %value
}

define i32 @testSlotNoStackCapFirst() {
  %stackalloc1 = alloca [8 x i8], align 4
  %stackalloc = alloca [8 x i8], align 4
  call void @llvm.lifetime.start.p0(ptr %stackalloc1)
  call void @llvm.memset.p0.i32(ptr %stackalloc1, i8 0, i32 8, i1 false)
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  store ptr %stackalloc, ptr %stackalloc1, align 4
  %p = load ptr, ptr %stackalloc1, align 4
  call void @llvm.lifetime.end.p0(ptr %stackalloc1)
  %value = load i32, ptr %p, align 4
  ret i32 %value
}

define i32 @testSlotNoStackCapSecond() {
  %stackalloc1 = alloca [8 x i8], align 4
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc1, align 4
  call void @llvm.lifetime.start.p0(ptr %stackalloc)
  call void @llvm.memset.p0.i32(ptr %stackalloc, i8 0, i32 8, i1 false)
  store ptr %stackalloc1, ptr %stackalloc, align 4
  %p = load ptr, ptr %stackalloc, align 4
  call void @llvm.lifetime.end.p0(ptr %stackalloc)
  %value = load i32, ptr %p, align 4
  ret i32 %value
}

define void @testSlotIntAggregate() {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %stackalloc, align 4
  %agg = load [1 x i32], ptr %stackalloc, align 4
  %int = extractvalue [1 x i32] %agg, 0
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define void @testSlotMixedAggregate() {
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %field = getelementptr i8, ptr %stackalloc, i32 4
  store ptr %alloc, ptr %field, align 4
  %agg = load { ptr, i32 }, ptr %stackalloc, align 4
  %int = extractvalue { ptr, i32 } %agg, 1
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define void @testSlotIntInserted() {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %stackalloc, align 4
  %int = load i32, ptr %stackalloc, align 4
  %agg = insertvalue { ptr, i32 } zeroinitializer, i32 %int, 1
  %int2 = extractvalue { ptr, i32 } %agg, 1
  store i32 %int2, ptr @escapedInt, align 4
  ret void
}

define void @testSlotIntField() {
  %stackalloc1 = alloca [8 x i8], align 4
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc1, align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  store ptr %stackalloc, ptr %stackalloc1, align 4
  %field = getelementptr { ptr, i32 }, ptr %stackalloc1, i32 0, i32 1
  %count = load i32, ptr %field, align 4
  %next = add i32 %count, 1
  store i32 %next, ptr @escapedInt, align 4
  ret void
}

define void @testSlotIntFieldAggregate() {
  %stackalloc1 = alloca [8 x i8], align 4
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc1, align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  store ptr %stackalloc, ptr %stackalloc1, align 4
  %agg = load { ptr, i32 }, ptr %stackalloc1, align 4
  %count = extractvalue { ptr, i32 } %agg, 1
  %next = add i32 %count, 1
  store i32 %next, ptr @escapedInt, align 4
  ret void
}

define void @testSlotUnknownOffset(i32 %i) {
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %elem = getelementptr [2 x ptr], ptr %stackalloc, i32 0, i32 %i
  store ptr %alloc, ptr %elem, align 4
  %field = getelementptr [2 x i32], ptr %stackalloc, i32 0, i32 1
  %int = load i32, ptr %field, align 4
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define void @testSlotUnknownLoadOffset(i32 %i) {
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %stackalloc, align 4
  %elem = getelementptr [2 x i32], ptr %stackalloc, i32 0, i32 %i
  %int = load i32, ptr %elem, align 4
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define void @testSlotPartialOverlap() {
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %stackalloc, align 4
  %field = getelementptr i8, ptr %stackalloc, i32 3
  %int = load i32, ptr %field, align 4
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define i32 @testSlotCopy() {
  %stackalloc1 = alloca [8 x i8], align 4
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc1, align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  store ptr %stackalloc, ptr %stackalloc1, align 4
  %copy = load ptr, ptr %stackalloc1, align 4
  %second = getelementptr [2 x ptr], ptr %stackalloc1, i32 0, i32 1
  store ptr %copy, ptr %second, align 4
  %p = load ptr, ptr %second, align 4
  %value = load i32, ptr %p, align 4
  ret i32 %value
}

define void @testSlotCopyEscapes() {
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %stackalloc, align 4
  %copy = load ptr, ptr %stackalloc, align 4
  %second = getelementptr [2 x ptr], ptr %stackalloc, i32 0, i32 1
  store ptr %copy, ptr %second, align 4
  %int = load i32, ptr %second, align 4
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define void @testSlotCopyEscapesEarlier() {
  %stackalloc = alloca [8 x i8], align 4
  store [8 x i8] zeroinitializer, ptr %stackalloc, align 4
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %second = getelementptr [2 x ptr], ptr %stackalloc, i32 0, i32 1
  store ptr %alloc, ptr %stackalloc, align 4
  %copy = load ptr, ptr %stackalloc, align 4
  store ptr %copy, ptr %second, align 4
  %third = getelementptr i8, ptr %stackalloc, i32 4
  %int = load i32, ptr %third, align 4
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define void @testSlotRecursive(i32 %n) {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call ptr @slotRecursive(ptr %alloc, ptr null, i32 %n)
  ret void
}

define ptr @slotRecursive(ptr %a, ptr %b, i32 %n) {
entry:
  %slot = alloca [2 x ptr], align 4
  store ptr %a, ptr %slot, align 4
  %second = getelementptr inbounds [2 x ptr], ptr %slot, i32 0, i32 1
  store ptr %b, ptr %second, align 4
  %index = and i32 %n, 1
  %elem = getelementptr inbounds [2 x ptr], ptr %slot, i32 0, i32 %index
  %value = load ptr, ptr %elem, align 4
  %odd = icmp ne i32 %index, 0
  br i1 %odd, label %base, label %recurse

base:                                             ; preds = %entry
  ret ptr %value

recurse:                                          ; preds = %entry
  %next = sub i32 %n, 1
  %result = call ptr @slotRecursive(ptr null, ptr %value, i32 %next)
  store ptr %result, ptr @escapedPtr, align 4
  ret ptr null
}

define void @testRawRecursive(i32 %n) {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %slot = alloca ptr, align 4
  store ptr %alloc, ptr %slot, align 4
  %int = load i32, ptr %slot, align 4
  %result = call i32 @rawRecursive(i32 %int, i32 %n)
  ret void
}

define i32 @rawRecursive(i32 %value, i32 %n) {
entry:
  %done = icmp eq i32 %n, 0
  br i1 %done, label %base, label %recurse

base:                                             ; preds = %entry
  ret i32 %value

recurse:                                          ; preds = %entry
  %next = sub i32 %n, 1
  %result = call i32 @rawRecursive(i32 %value, i32 %next)
  store i32 %result, ptr @escapedInt, align 4
  ret i32 0
}

define void @testRawReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call { ptr, i32 } @rawReturn(ptr %alloc)
  %int = extractvalue { ptr, i32 } %result, 1
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define { ptr, i32 } @rawReturn(ptr %ptr) {
  %slot = alloca { ptr, i32 }, align 4
  store ptr null, ptr %slot, align 4
  %field = getelementptr inbounds i8, ptr %slot, i32 4
  store ptr %ptr, ptr %field, align 4
  %value = load { ptr, i32 }, ptr %slot, align 4
  ret { ptr, i32 } %value
}

define void @testRawReturnFlag() {
  %stackalloc = alloca [16 x i8], align 4
  store [16 x i8] zeroinitializer, ptr %stackalloc, align 4
  %result = call { ptr, i1 } @rawReturnFlag(ptr %stackalloc)
  %ok = extractvalue { ptr, i1 } %result, 1
  %int = zext i1 %ok to i32
  store i32 %int, ptr @escapedInt, align 4
  ret void
}

define { ptr, i1 } @rawReturnFlag(ptr %ptr) {
  %slot = alloca ptr, align 4
  store ptr %ptr, ptr %slot, align 4
  %value = load ptr, ptr %slot, align 4
  %ok = icmp ne ptr %value, null
  %first = insertvalue { ptr, i1 } zeroinitializer, ptr %value, 0
  %second = insertvalue { ptr, i1 } %first, i1 %ok, 1
  ret { ptr, i1 } %second
}

define void @testRawPhi(i1 %cond) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %slot = alloca ptr, align 4
  store ptr %alloc, ptr %slot, align 4
  %int = load i32, ptr %slot, align 4
  br i1 %cond, label %other, label %join

other:                                            ; preds = %entry
  br label %join

join:                                             ; preds = %other, %entry
  %merged = phi i32 [ 0, %other ], [ %int, %entry ]
  store i32 %merged, ptr @escapedInt, align 4
  ret void
}

define void @testRecursiveIntReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call i32 @recursiveIntReturn(ptr %alloc, i32 2)
  ret void
}

define i32 @recursiveIntReturn(ptr %ptr, i32 %n) {
entry:
  %done = icmp eq i32 %n, 0
  br i1 %done, label %base, label %recurse

base:                                             ; preds = %entry
  %slot = alloca ptr, align 4
  store ptr %ptr, ptr %slot, align 4
  %int = load i32, ptr %slot, align 4
  ret i32 %int

recurse:                                          ; preds = %entry
  %next = sub i32 %n, 1
  %result = call i32 @recursiveIntReturn(ptr %ptr, i32 %next)
  store i32 %result, ptr @escapedInt, align 4
  ret i32 0
}

define void @testMixedReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %result = call { ptr, ptr } @mixedReturn(ptr %alloc)
  %first = extractvalue { ptr, ptr } %result, 0
  store ptr %first, ptr @escapedPtr, align 4
  ret void
}

define { ptr, ptr } @mixedReturn(ptr %ptr) {
  %slot = alloca [2 x ptr], align 4
  %field = getelementptr inbounds i8, ptr %slot, i32 4
  store ptr %ptr, ptr %field, align 4
  %value = load ptr, ptr %field, align 4
  %first = insertvalue { ptr, ptr } zeroinitializer, ptr %ptr, 0
  %second = insertvalue { ptr, ptr } %first, ptr %value, 1
  ret { ptr, ptr } %second
}

define void @testMixedInsert() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %slot = alloca ptr, align 4
  %first = insertvalue { ptr, ptr } zeroinitializer, ptr %alloc, 0
  store ptr %alloc, ptr %slot, align 4
  %value = load ptr, ptr %slot, align 4
  %second = insertvalue { ptr, ptr } %first, ptr %value, 1
  %out = extractvalue { ptr, ptr } %second, 0
  store ptr %out, ptr @escapedPtr, align 4
  ret void
}

define void @testRawPhiLoop(i1 %cond) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %slot = alloca { ptr, i32 }, align 4
  %start = insertvalue { ptr, i32 } zeroinitializer, ptr %alloc, 0
  br label %loop

loop:                                             ; preds = %loop, %entry
  %agg = phi { ptr, i32 } [ %start, %entry ], [ %next, %loop ]
  store { ptr, i32 } %agg, ptr %slot, align 4
  %int = load i32, ptr %slot, align 4
  %next = insertvalue { ptr, i32 } zeroinitializer, i32 %int, 1
  %field = extractvalue { ptr, i32 } %agg, 1
  store i32 %field, ptr @escapedInt, align 4
  br i1 %cond, label %loop, label %exit

exit:                                             ; preds = %loop
  ret void
}

define void @testWriteOnlySlotLoop(i1 %cond) {
entry:
  %stackalloc = alloca [4 x i8], align 4
  %slot = alloca ptr, align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  store ptr %stackalloc, ptr %slot, align 4
  br i1 %cond, label %loop, label %exit

exit:                                             ; preds = %loop
  ret void
}

define void @testWriteOnlySlotCalleeLoop(i1 %cond) {
entry:
  %stackalloc = alloca [4 x i8], align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  call void @storeInWriteOnlySlot(ptr %stackalloc)
  br i1 %cond, label %loop, label %exit

exit:                                             ; preds = %loop
  ret void
}

define internal void @storeInWriteOnlySlot(ptr %p) {
  %slot = alloca { ptr, i32 }, align 4
  %field = getelementptr inbounds { ptr, i32 }, ptr %slot, i32 0, i32 0
  store ptr %p, ptr %field, align 4
  ret void
}

define void @testReadSlotLoop(i1 %cond) {
entry:
  %slot = alloca ptr, align 4
  br label %loop

loop:                                             ; preds = %loop, %entry
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot, align 4
  %p = load ptr, ptr %slot, align 4
  store i32 5, ptr %p, align 4
  br i1 %cond, label %loop, label %exit

exit:                                             ; preds = %loop
  ret void
}

define i1 @testAtomicAddress() {
  %stackalloc = alloca [4 x i8], align 4
  store [4 x i8] zeroinitializer, ptr %stackalloc, align 4
  %old = atomicrmw add ptr %stackalloc, i32 5 seq_cst, align 4
  %pair = cmpxchg ptr %stackalloc, i32 5, i32 6 seq_cst seq_cst, align 4
  %ok = extractvalue { i32, i1 } %pair, 1
  ret i1 %ok
}

define void @testAtomicValue(ptr %dst) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %old = atomicrmw xchg ptr %dst, ptr %alloc seq_cst, align 4
  ret void
}

declare ptr @escapeIntPtr(ptr)

declare ptr @noescapeIntPtr(ptr captures(none))

declare ptr @escapeIntPtrSometimes(ptr captures(none), ptr)

declare ptr @returnIntPtr(ptr returned captures(none))

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.start.p0(ptr captures(none)) #0

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: write)
declare void @llvm.memset.p0.i32(ptr writeonly captures(none), i8, i32, i1 immarg) #1

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.end.p0(ptr captures(none)) #0

attributes #0 = { nocallback nofree nosync nounwind willreturn memory(argmem: readwrite) }
attributes #1 = { nocallback nofree nounwind willreturn memory(argmem: write) }

!0 = !{}
