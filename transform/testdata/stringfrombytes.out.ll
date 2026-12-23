target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@global = global i8 0

declare { ptr, i64 } @runtime.stringFromBytes(ptr readonly captures(none), i64, i64)

declare void @write()

; Function Attrs: memory(argmem: read)
declare i64 @count(ptr readonly captures(none), i64) #0

declare i64 @countWrites(ptr readonly captures(none), i64)

; Function Attrs: memory(argmem: read)
declare i64 @countCapture(ptr readonly, i64) #0

define i64 @testReadOnly(ptr %p, i64 %len, i64 %cap) {
entry:
  %n = call i64 @count(ptr %p, i64 %len)
  ret i64 %n
}

define i64 @testCalleeWrites(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countWrites(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @testCalleeCaptures(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countCapture(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @testWriteBetween(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  store i8 1, ptr %p, align 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define void @testStored(ptr %p, i64 %len, i64 %cap, ptr %out) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  store ptr %s.ptr, ptr %out, align 8
  ret void
}

define i64 @testCalleeLocalWrites(ptr %p, i64 %len, i64 %cap) {
entry:
  %n = call i64 @countLocalImpl(ptr %p, i64 %len)
  ret i64 %n
}

define i64 @countLocalImpl(ptr readonly captures(none) %s, i64 %len) {
entry:
  %it = alloca i64, align 8
  store i64 0, ptr %it, align 8
  %c = load i8, ptr %s, align 1
  %z = zext i8 %c to i64
  ret i64 %z
}

declare void @"runtime.lookupPanic$nopanic"(ptr)

define i64 @testCalleeNoPanic(ptr %p, i64 %len, i64 %cap) {
entry:
  %n = call i64 @countNoPanicImpl(ptr %p, i64 %len)
  ret i64 %n
}

define i64 @countNoPanicImpl(ptr readonly captures(none) %s, i64 %len) {
entry:
  %empty = icmp eq i64 %len, 0
  br i1 %empty, label %lookup.throw, label %lookup.next

lookup.throw:                                     ; preds = %entry
  call void @"runtime.lookupPanic$nopanic"(ptr undef)
  unreachable

lookup.next:                                      ; preds = %entry
  %c = load i8, ptr %s, align 1
  %z = zext i8 %c to i64
  ret i64 %z
}

declare void @"runtime.slicePanic$nopanic"(ptr)

define i64 @testCalleeNoPanicWrites(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countNoPanicWritesImpl(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @countNoPanicWritesImpl(ptr readonly captures(none) %s, i64 %len) {
entry:
  %empty = icmp eq i64 %len, 0
  br i1 %empty, label %slice.throw, label %slice.next

slice.throw:                                      ; preds = %entry
  call void @"runtime.slicePanic$nopanic"(ptr undef)
  unreachable

slice.next:                                       ; preds = %entry
  store i8 1, ptr @global, align 1
  %c = load i8, ptr %s, align 1
  %z = zext i8 %c to i64
  ret i64 %z
}

define i64 @testCalleeDefinedSuffix(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countDefinedSuffixImpl(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @countDefinedSuffixImpl(ptr readonly captures(none) %s, i64 %len) {
entry:
  call void @"writes$nopanic"(ptr undef)
  %c = load i8, ptr %s, align 1
  %z = zext i8 %c to i64
  ret i64 %z
}

define void @"writes$nopanic"(ptr %x) {
entry:
  store i8 1, ptr @global, align 1
  ret void
}

declare i1 @runtime.hashmapStringGet(ptr readonly captures(none), ptr readonly captures(none), i64, ptr captures(none), i64, ptr) #1

define i1 @testMapLookup(ptr %m, ptr %p, i64 %len, i64 %cap) {
entry:
  %slot = alloca i64, align 8
  %ok = call i1 @runtime.hashmapStringGet(ptr %m, ptr %p, i64 %len, ptr %slot, i64 8, ptr undef)
  ret i1 %ok
}

define i1 @testMapLookupNonLocalSlot(ptr %m, ptr %p, i64 %len, i64 %cap, ptr %out) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %ok = call i1 @runtime.hashmapStringGet(ptr %m, ptr %s.ptr, i64 %s.len, ptr %out, i64 8, ptr undef)
  ret i1 %ok
}

declare void @runtime.printlock() #2

declare void @runtime.printunlock() #2

declare void @runtime.printstring(ptr readonly captures(none), i64) #2

declare void @runtime.printitf(ptr, ptr)

define void @testPrint(ptr %p, i64 %len, i64 %cap) {
entry:
  call void @runtime.printlock()
  call void @runtime.printstring(ptr null, i64 2)
  call void @runtime.printstring(ptr %p, i64 %len)
  call void @runtime.printunlock()
  ret void
}

define void @testPrintItfBetween(ptr %p, i64 %len, i64 %cap, ptr %t, ptr %v) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  call void @runtime.printlock()
  call void @runtime.printitf(ptr %t, ptr %v)
  call void @runtime.printstring(ptr %s.ptr, i64 %s.len)
  call void @runtime.printunlock()
  ret void
}

declare void @runtime.slicePanic(ptr)

define i64 @testBoundsCheck(ptr %p, i64 %len, i64 %cap, i64 %max) {
entry:
  %oob = icmp ugt i64 %len, %max
  br i1 %oob, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %n = call i64 @count(ptr %p, i64 %len)
  ret i64 %n

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef)
  unreachable
}

define i64 @testBoundsCheckWriteAfter(ptr %p, i64 %len, i64 %cap, i64 %max) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %oob = icmp ugt i64 %len, %max
  br i1 %oob, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  call void @write()
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef)
  unreachable
}

define i64 @testBothTargetsLive(ptr %p, i64 %len, i64 %cap, i1 %c) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  br i1 %c, label %use, label %other

use:                                              ; preds = %entry
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n

other:                                            ; preds = %entry
  ret i64 0
}

define void @testLoop(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  br label %loop

loop:                                             ; preds = %loop, %entry
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  call void @write()
  br label %loop
}

define i64 @testBoundsCheckUnwind(ptr %p, i64 %len, i64 %cap, i64 %max) {
entry:
  %oob = icmp ugt i64 %len, %max
  br i1 %oob, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %n = call i64 @count(ptr %p, i64 %len)
  br label %common.ret

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef)
  br label %common.ret

common.ret:                                       ; preds = %slice.throw, %slice.next
  %r = phi i64 [ %n, %slice.next ], [ undef, %slice.throw ]
  ret i64 %r
}

attributes #0 = { memory(argmem: read) }
attributes #1 = { "tinygo-writes-args-only" }
attributes #2 = { "tinygo-writes-console-only" }
