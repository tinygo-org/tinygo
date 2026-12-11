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

; A function value call keeps the object on the stack only if it does not
; capture the object.
define void @testFuncValueNoCapture(ptr %fn) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void %fn(ptr nocapture %alloc)
  ret void
}

define void @testFuncValueCapture(ptr %fn) {
  %alloc = call align 4 ptr @runtime.alloc(i32 4, ptr inttoptr (i32 3 to ptr))
  call void %fn(ptr %alloc)
  ret void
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

declare ptr @escapeIntPtr(ptr)

declare ptr @noescapeIntPtr(ptr nocapture)

declare ptr @escapeIntPtrSometimes(ptr nocapture, ptr)

declare ptr @returnIntPtr(ptr nocapture returned)

!0 = !{}
