target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@runtime.zeroSizedAlloc = internal global i8 0, align 1

declare nonnull ptr @runtime.alloc(i32, ptr)

; Test allocating a single int (i32) that should be allocated on the stack.
define void @testInt() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store i32 5, ptr %alloc
  ret void
}

; Test allocating an array of 3 i16 values that should be allocated on the
; stack.
define i16 @testArray() {
  %alloc = call align 2 ptr @runtime.alloc(i32 6, ptr inttoptr (i32 3 to ptr))
  %alloc.1 = getelementptr i16, ptr %alloc, i32 1
  store i16 5, ptr %alloc.1
  %alloc.2 = getelementptr i16, ptr %alloc, i32 2
  %val = load i16, ptr %alloc.2
  ret i16 %val
}

; Test that an object smaller than a pointer still gets pointer alignment, like
; on the heap.
define void @testSmallAlign() {
  %alloc = call align 1 ptr @runtime.alloc(i32 1, ptr inttoptr (i32 3 to ptr))
  store i8 5, ptr %alloc
  ret void
}

; Test allocating objects with an unknown alignment.
define void @testUnknownAlign() {
  %alloc32 = call ptr @runtime.alloc(i32 32, ptr inttoptr (i32 3 to ptr))
  store i8 5, ptr %alloc32
  %alloc24 = call ptr @runtime.alloc(i32 24, ptr inttoptr (i32 3 to ptr))
  store i16 5, ptr %alloc24
  %alloc12 = call ptr @runtime.alloc(i32 12, ptr inttoptr (i32 3 to ptr))
  store i16 5, ptr %alloc12
  %alloc6 = call ptr @runtime.alloc(i32 6, ptr inttoptr (i32 3 to ptr))
  store i16 5, ptr %alloc6
  %alloc3 = call ptr @runtime.alloc(i32 3, ptr inttoptr (i32 3 to ptr))
  store i16 5, ptr %alloc3
  ret void
}

; Call a function that will let the pointer escape, so the heap-to-stack
; transform shouldn't be applied.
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

; Call a function that doesn't let the pointer escape.
define void @testNonEscapingCall() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %val = call ptr @noescapeIntPtr(ptr %alloc)
  ret void
}

; Return the allocated value, which lets it escape.
define ptr @testEscapingReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  ret ptr %alloc
}

; Do a non-escaping allocation in a loop.
define void @testNonEscapingLoop() {
entry:
  br label %loop
loop:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %ptr = call ptr @noescapeIntPtr(ptr %alloc)
  %result = icmp eq ptr null, %ptr
  br i1 %result, label %loop, label %end
end:
  ret void
}

define i32 @testNonEscapingSelect(i1 %condition, ptr %other) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %selected = select i1 %condition, ptr %alloc, ptr %other
  %value = load i32, ptr %selected
  ret i32 %value
}

define ptr @testEscapingSelect(i1 %condition, ptr %other) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %selected = select i1 %condition, ptr %alloc, ptr %other
  ret ptr %selected
}

define i32 @testNonEscapingPhi(i1 %condition, ptr %other) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %condition, label %allocated, label %existing
allocated:
  br label %merge
existing:
  br label %merge
merge:
  %selected = phi ptr [ %alloc, %allocated ], [ %other, %existing ]
  %value = load i32, ptr %selected
  ret i32 %value
}

define ptr @testEscapingPhi(i1 %condition, ptr %other) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br i1 %condition, label %allocated, label %existing
allocated:
  br label %merge
existing:
  br label %merge
merge:
  %selected = phi ptr [ %alloc, %allocated ], [ %other, %existing ]
  ret ptr %selected
}

define i32 @testLoopCarriedPhi(i32 %count, ptr %initial) {
entry:
  br label %loop
loop:
  %index = phi i32 [ 0, %entry ], [ %next, %loop ]
  %previous = phi ptr [ %initial, %entry ], [ %alloc, %loop ]
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store i32 %index, ptr %alloc
  %value = load i32, ptr %previous
  %next = add i32 %index, 1
  %done = icmp eq i32 %next, %count
  br i1 %done, label %end, label %loop
end:
  ret i32 %value
}

define i32 @testPointerPhiCycle(i1 %condition) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  br label %loop
loop:
  %selected = phi ptr [ %alloc, %entry ], [ %next, %loop ]
  %next = getelementptr i8, ptr %selected, i32 0
  br i1 %condition, label %loop, label %end
end:
  %value = load i32, ptr %selected
  ret i32 %value
}

; Test a zero-sized allocation.
define void @testZeroSizedAlloc() {
  %alloc = call align 1 ptr @runtime.alloc(i32 0, ptr inttoptr (i32 3 to ptr))
  %ptr = call ptr @noescapeIntPtr(ptr %alloc)
  ret void
}

; Return the allocated value from a callee inside a nested aggregate, like a
; Go (int, error) result, and let it escape from the caller through the
; extracted inner aggregate.
define { ptr, ptr } @testEscapingReturnedAggregate() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %result = call { i32, { ptr, ptr } } @wrapInAggregate(ptr %alloc)
  %err = extractvalue { i32, { ptr, ptr } } %result, 1
  ret { ptr, ptr } %err
}

; Same as above, but only a non-pointer part of the aggregate is used, so the
; allocation doesn't escape.
define i32 @testNonEscapingReturnedAggregate() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %result = call { i32, { ptr, ptr } } @wrapInAggregate(ptr %alloc)
  %n = extractvalue { i32, { ptr, ptr } } %result, 0
  ret i32 %n
}

define { i32, { ptr, ptr } } @wrapInAggregate(ptr %p) {
  %itf = insertvalue { ptr, ptr } { ptr null, ptr undef }, ptr %p, 1
  %result = insertvalue { i32, { ptr, ptr } } { i32 1, { ptr, ptr } undef }, { ptr, ptr } %itf, 1
  ret { i32, { ptr, ptr } } %result
}

; Test that an object above the size limit stays on the heap.
define void @testStackCap() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr))
  store i32 5, ptr %alloc
  ret void
}

; Test that compiler storage marked tinygo.nostackcap ignores the size limit.
define void @testNoStackCap() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  store i32 5, ptr %alloc
  ret void
}

; Test that storage used in another block gets no lifetime markers.
define void @testNoStackCapOtherBlock() {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  br label %next

next:
  store i32 5, ptr %alloc
  ret void
}

; Test that escaping storage marked tinygo.nostackcap stays on the heap.
define ptr @testNoStackCapEscaping() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  ret ptr %alloc
}

; Test that lifetime markers cover uses through derived pointers.
define i32 @testNoStackCapSelect(i1 %cond, ptr %other) {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  %ptr = select i1 %cond, ptr %alloc, ptr %other
  %value = load i32, ptr %ptr
  ret i32 %value
}

define i32 @testNoStackCapAggregate() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  %agg = insertvalue { ptr, i32 } undef, ptr %alloc, 0
  %ptr = extractvalue { ptr, i32 } %agg, 0
  %value = load i32, ptr %ptr
  ret i32 %value
}

define i32 @testNoStackCapReturned() {
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  %ptr = call ptr @returnIntPtr(ptr %alloc)
  %value = load i32, ptr %ptr
  ret i32 %value
}

; Test that storage whose pointer is stored in a local slot gets no lifetime
; markers, because it is used again through the slot.
define i32 @testNoStackCapStoredInSlot() {
  %slot = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 1024, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  store i32 5, ptr %alloc
  store ptr %alloc, ptr %slot
  call void @noescapeIntPtr(ptr null)
  %p = load ptr, ptr %slot
  %value = load i32, ptr %p
  ret i32 %value
}

; Test that a slot that was already moved to the stack and zeroed with memset
; still lets the stored object stay on the stack.
define i32 @testSlotNoStackCapFirst() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %p = load ptr, ptr %slot
  %value = load i32, ptr %p
  ret i32 %value
}

define i32 @testSlotNoStackCapSecond() {
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr)), !tinygo.nostackcap !0
  store ptr %alloc, ptr %slot
  %p = load ptr, ptr %slot
  %value = load i32, ptr %p
  ret i32 %value
}

@escapedInt = global i32 0
@escapedPtr = global ptr null

; Test that a pointer read back from a slot as an integer inside an aggregate
; is still followed.
define void @testSlotIntAggregate() {
  %slot = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %agg = load [1 x i32], ptr %slot
  %int = extractvalue [1 x i32] %agg, 0
  store i32 %int, ptr @escapedInt
  ret void
}

; The same, with the integer in an aggregate that also has a pointer.
define void @testSlotMixedAggregate() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %field = getelementptr i8, ptr %slot, i32 4
  store ptr %alloc, ptr %field
  %agg = load { ptr, i32 }, ptr %slot
  %int = extractvalue { ptr, i32 } %agg, 1
  store i32 %int, ptr @escapedInt
  ret void
}

; The same, with the integer moved into another aggregate first.
define void @testSlotIntInserted() {
  %slot = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %int = load i32, ptr %slot
  %agg = insertvalue { ptr, i32 } zeroinitializer, i32 %int, 1
  %int2 = extractvalue { ptr, i32 } %agg, 1
  store i32 %int2, ptr @escapedInt
  ret void
}

; Test that an integer field next to the pointer in a slot can be used freely.
define void @testSlotIntField() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %field = getelementptr { ptr, i32 }, ptr %slot, i32 0, i32 1
  %count = load i32, ptr %field
  %next = add i32 %count, 1
  store i32 %next, ptr @escapedInt
  ret void
}

; The same, with the whole slot loaded as one aggregate.
define void @testSlotIntFieldAggregate() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %agg = load { ptr, i32 }, ptr %slot
  %count = extractvalue { ptr, i32 } %agg, 1
  %next = add i32 %count, 1
  store i32 %next, ptr @escapedInt
  ret void
}

; Test that a store at an unknown offset makes every load count.
define void @testSlotUnknownOffset(i32 %i) {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %elem = getelementptr [2 x ptr], ptr %slot, i32 0, i32 %i
  store ptr %alloc, ptr %elem
  %field = getelementptr [2 x i32], ptr %slot, i32 0, i32 1
  %int = load i32, ptr %field
  store i32 %int, ptr @escapedInt
  ret void
}

; Test that a load at an unknown offset counts.
define void @testSlotUnknownLoadOffset(i32 %i) {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %elem = getelementptr [2 x i32], ptr %slot, i32 0, i32 %i
  %int = load i32, ptr %elem
  store i32 %int, ptr @escapedInt
  ret void
}

; Test that a load which overlaps the pointer by one byte counts.
define void @testSlotPartialOverlap() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %field = getelementptr i8, ptr %slot, i32 3
  %int = load i32, ptr %field
  store i32 %int, ptr @escapedInt
  ret void
}

; Test that a pointer copied to another place in the same slot is fine.
define i32 @testSlotCopy() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %copy = load ptr, ptr %slot
  %second = getelementptr [2 x ptr], ptr %slot, i32 0, i32 1
  store ptr %copy, ptr %second
  %p = load ptr, ptr %second
  %value = load i32, ptr %p
  ret i32 %value
}

; Test that the copy is followed to the place it was copied to.
define void @testSlotCopyEscapes() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %copy = load ptr, ptr %slot
  %second = getelementptr [2 x ptr], ptr %slot, i32 0, i32 1
  store ptr %copy, ptr %second
  %int = load i32, ptr %second
  store i32 %int, ptr @escapedInt
  ret void
}

; The same, with the load before the copy in the use list.
define void @testSlotCopyEscapesEarlier() {
  %slot = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %alloc = call align 4 ptr @runtime.alloc(i32 8, ptr inttoptr (i32 3 to ptr))
  %second = getelementptr [2 x ptr], ptr %slot, i32 0, i32 1
  store ptr %alloc, ptr %slot
  %copy = load ptr, ptr %slot
  store ptr %copy, ptr %second
  %third = getelementptr i8, ptr %slot, i32 4
  %int = load i32, ptr %third
  store i32 %int, ptr @escapedInt
  ret void
}

; A recursive call stores into its own copy of a slot and returns what it
; loads from it. The caller stores that result in a global.
define void @testSlotRecursive(i32 %n) {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call ptr @slotRecursive(ptr %alloc, ptr null, i32 %n)
  ret void
}

define ptr @slotRecursive(ptr %a, ptr %b, i32 %n) {
entry:
  %slot = alloca [2 x ptr], align 4
  store ptr %a, ptr %slot
  %second = getelementptr inbounds [2 x ptr], ptr %slot, i32 0, i32 1
  store ptr %b, ptr %second
  %index = and i32 %n, 1
  %elem = getelementptr inbounds [2 x ptr], ptr %slot, i32 0, i32 %index
  %value = load ptr, ptr %elem
  %odd = icmp ne i32 %index, 0
  br i1 %odd, label %base, label %recurse

base:
  ret ptr %value

recurse:
  %next = sub i32 %n, 1
  %result = call ptr @slotRecursive(ptr null, ptr %value, i32 %next)
  store ptr %result, ptr @escapedPtr
  ret ptr null
}

; A pointer read back as an integer goes through a recursive call that
; returns an integer. The result of the inner call is stored in a global.
define void @testRawRecursive(i32 %n) {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %slot = alloca ptr, align 4
  store ptr %alloc, ptr %slot
  %int = load i32, ptr %slot
  %result = call i32 @rawRecursive(i32 %int, i32 %n)
  ret void
}

define i32 @rawRecursive(i32 %value, i32 %n) {
entry:
  %done = icmp eq i32 %n, 0
  br i1 %done, label %base, label %recurse

base:
  ret i32 %value

recurse:
  %next = sub i32 %n, 1
  %result = call i32 @rawRecursive(i32 %value, i32 %next)
  store i32 %result, ptr @escapedInt
  ret i32 0
}

; The callee returns the pointer in the integer field of a {ptr, i32}.
define void @testRawReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call { ptr, i32 } @rawReturn(ptr %alloc)
  %int = extractvalue { ptr, i32 } %result, 1
  store i32 %int, ptr @escapedInt
  ret void
}

define { ptr, i32 } @rawReturn(ptr %ptr) {
  %slot = alloca { ptr, i32 }, align 4
  store ptr null, ptr %slot
  %field = getelementptr inbounds i8, ptr %slot, i32 4
  store ptr %ptr, ptr %field
  %value = load { ptr, i32 }, ptr %slot
  ret { ptr, i32 } %value
}

; The callee returns the pointer it read back from a slot next to a flag.
; Only the flag reaches the global, so the allocation stays on the stack.
define void @testRawReturnFlag() {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call { ptr, i1 } @rawReturnFlag(ptr %alloc)
  %ok = extractvalue { ptr, i1 } %result, 1
  %int = zext i1 %ok to i32
  store i32 %int, ptr @escapedInt
  ret void
}

define { ptr, i1 } @rawReturnFlag(ptr %ptr) {
  %slot = alloca ptr, align 4
  store ptr %ptr, ptr %slot
  %value = load ptr, ptr %slot
  %ok = icmp ne ptr %value, null
  %first = insertvalue { ptr, i1 } zeroinitializer, ptr %value, 0
  %second = insertvalue { ptr, i1 } %first, i1 %ok, 1
  ret { ptr, i1 } %second
}

; A pointer read back as an integer goes through a PHI into a global.
define void @testRawPhi(i1 %cond) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %slot = alloca ptr, align 4
  store ptr %alloc, ptr %slot
  %int = load i32, ptr %slot
  br i1 %cond, label %other, label %join

other:
  br label %join

join:
  %merged = phi i32 [ 0, %other ], [ %int, %entry ]
  store i32 %merged, ptr @escapedInt
  ret void
}

; A plain pointer goes into a recursive call. The callee reads it back as an
; integer from a slot and returns it, and the inner result is stored globally.
define void @testRecursiveIntReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 16, ptr inttoptr (i32 3 to ptr))
  %result = call i32 @recursiveIntReturn(ptr %alloc, i32 2)
  ret void
}

define i32 @recursiveIntReturn(ptr %ptr, i32 %n) {
entry:
  %done = icmp eq i32 %n, 0
  br i1 %done, label %base, label %recurse

base:
  %slot = alloca ptr, align 4
  store ptr %ptr, ptr %slot
  %int = load i32, ptr %slot
  ret i32 %int

recurse:
  %next = sub i32 %n, 1
  %result = call i32 @recursiveIntReturn(ptr %ptr, i32 %next)
  store i32 %result, ptr @escapedInt
  ret i32 0
}

; The callee returns the pointer as is in field 0 and read back from a slot in
; field 1. Field 0 is stored in a global.
define void @testMixedReturn() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %result = call { ptr, ptr } @mixedReturn(ptr %alloc)
  %first = extractvalue { ptr, ptr } %result, 0
  store ptr %first, ptr @escapedPtr
  ret void
}

define { ptr, ptr } @mixedReturn(ptr %ptr) {
  %slot = alloca [2 x ptr], align 4
  %field = getelementptr inbounds i8, ptr %slot, i32 4
  store ptr %ptr, ptr %field
  %value = load ptr, ptr %field
  %first = insertvalue { ptr, ptr } zeroinitializer, ptr %ptr, 0
  %second = insertvalue { ptr, ptr } %first, ptr %value, 1
  ret { ptr, ptr } %second
}

; The aggregate is reached from the slot load first, then from the pointer as
; is. Field 0 is stored in a global.
define void @testMixedInsert() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %slot = alloca ptr, align 4
  %first = insertvalue { ptr, ptr } zeroinitializer, ptr %alloc, 0
  store ptr %alloc, ptr %slot
  %value = load ptr, ptr %slot
  %second = insertvalue { ptr, ptr } %first, ptr %value, 1
  %out = extractvalue { ptr, ptr } %second, 0
  store ptr %out, ptr @escapedPtr
  ret void
}

; The PHI gets the pointer in its integer field around the loop, after that
; field was already checked.
define void @testRawPhiLoop(i1 %cond) {
entry:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %slot = alloca { ptr, i32 }, align 4
  %start = insertvalue { ptr, i32 } zeroinitializer, ptr %alloc, 0
  br label %loop

loop:
  %agg = phi { ptr, i32 } [ %start, %entry ], [ %next, %loop ]
  store { ptr, i32 } %agg, ptr %slot
  %int = load i32, ptr %slot
  %next = insertvalue { ptr, i32 } zeroinitializer, i32 %int, 1
  %field = extractvalue { ptr, i32 } %agg, 1
  store i32 %field, ptr @escapedInt
  br i1 %cond, label %loop, label %exit

exit:
  ret void
}

; Test that an allocation in a loop stays on the stack when it is stored into a
; slot that nothing reads, such as a slot that only debug records describe.
define void @testWriteOnlySlotLoop(i1 %cond) {
entry:
  %slot = alloca ptr, align 4
  br label %loop

loop:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  br i1 %cond, label %loop, label %exit

exit:
  ret void
}

; Test the same through a callee that stores its parameter into such a slot.
define void @testWriteOnlySlotCalleeLoop(i1 %cond) {
entry:
  br label %loop

loop:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @storeInWriteOnlySlot(ptr %alloc)
  br i1 %cond, label %loop, label %exit

exit:
  ret void
}

define internal void @storeInWriteOnlySlot(ptr %p) {
  %slot = alloca { ptr, i32 }, align 4
  %field = getelementptr inbounds { ptr, i32 }, ptr %slot, i32 0, i32 0
  store ptr %p, ptr %field
  ret void
}

; Test that an allocation in a loop escapes when the slot it is stored into is
; read again.
define void @testReadSlotLoop(i1 %cond) {
entry:
  %slot = alloca ptr, align 4
  br label %loop

loop:
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  store ptr %alloc, ptr %slot
  %p = load ptr, ptr %slot
  store i32 5, ptr %p
  br i1 %cond, label %loop, label %exit

exit:
  ret void
}

; Atomic operations on the object do not let it escape.
define i1 @testAtomicAddress() {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %old = atomicrmw add ptr %alloc, i32 5 seq_cst
  %pair = cmpxchg ptr %alloc, i32 5, i32 6 seq_cst seq_cst
  %ok = extractvalue { i32, i1 } %pair, 1
  ret i1 %ok
}

; Atomically storing the object into another object lets it escape.
define void @testAtomicValue(ptr %dst) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  %old = atomicrmw xchg ptr %dst, ptr %alloc seq_cst
  ret void
}

declare ptr @escapeIntPtr(ptr)

declare ptr @noescapeIntPtr(ptr nocapture)

declare ptr @escapeIntPtrSometimes(ptr nocapture, ptr)

declare ptr @returnIntPtr(ptr nocapture returned)

!0 = !{}
