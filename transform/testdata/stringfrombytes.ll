target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

declare { ptr, i64 } @runtime.stringFromBytes(ptr nocapture readonly, i64, i64)

declare void @write()

declare i64 @count(ptr nocapture readonly, i64) memory(argmem: read)

declare i64 @countWrites(ptr nocapture readonly, i64)

declare i64 @countCapture(ptr readonly, i64) memory(argmem: read)

; The copy is removed.
define i64 @testReadOnly(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

; The callee may write memory.
define i64 @testCalleeWrites(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countWrites(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

; The callee may keep the pointer.
define i64 @testCalleeCaptures(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countCapture(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

; The bytes may change between the conversion and the use.
define i64 @testWriteBetween(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  store i8 1, ptr %p
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

; The string is stored.
define void @testStored(ptr %p, i64 %len, i64 %cap, ptr %out) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  store ptr %s.ptr, ptr %out
  ret void
}

; The callee only writes its own stack memory.
define i64 @testCalleeLocalWrites(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countLocalImpl(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @countLocalImpl(ptr nocapture readonly %s, i64 %len) {
entry:
  %it = alloca i64
  store i64 0, ptr %it
  %c = load i8, ptr %s
  %z = zext i8 %c to i64
  ret i64 %z
}

declare void @"runtime.lookupPanic$nopanic"(ptr)

; The callee calls a //go:nopanic marker, which never runs.
define i64 @testCalleeNoPanic(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countNoPanicImpl(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @countNoPanicImpl(ptr nocapture readonly %s, i64 %len) {
entry:
  %empty = icmp eq i64 %len, 0
  br i1 %empty, label %lookup.throw, label %lookup.next

lookup.throw:
  call void @"runtime.lookupPanic$nopanic"(ptr undef)
  unreachable

lookup.next:
  %c = load i8, ptr %s
  %z = zext i8 %c to i64
  ret i64 %z
}

declare void @"runtime.slicePanic$nopanic"(ptr)

@global = global i8 0

; The callee calls a //go:nopanic marker and writes global memory.
define i64 @testCalleeNoPanicWrites(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countNoPanicWritesImpl(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @countNoPanicWritesImpl(ptr nocapture readonly %s, i64 %len) {
entry:
  %empty = icmp eq i64 %len, 0
  br i1 %empty, label %slice.throw, label %slice.next

slice.throw:
  call void @"runtime.slicePanic$nopanic"(ptr undef)
  unreachable

slice.next:
  store i8 1, ptr @global
  %c = load i8, ptr %s
  %z = zext i8 %c to i64
  ret i64 %z
}

; A defined function with the marker suffix is not a marker.
define i64 @testCalleeDefinedSuffix(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @countDefinedSuffixImpl(ptr %s.ptr, i64 %s.len)
  ret i64 %n
}

define i64 @countDefinedSuffixImpl(ptr nocapture readonly %s, i64 %len) {
entry:
  call void @"writes$nopanic"(ptr undef)
  %c = load i8, ptr %s
  %z = zext i8 %c to i64
  ret i64 %z
}

define void @"writes$nopanic"(ptr %x) {
entry:
  store i8 1, ptr @global
  ret void
}

declare i1 @runtime.hashmapStringGet(ptr readonly nocapture, ptr readonly nocapture, i64, ptr nocapture, i64, ptr) #0

attributes #0 = { "tinygo-writes-args-only" }

; A map lookup only reads the key and writes the result slot.
define i1 @testMapLookup(ptr %m, ptr %p, i64 %len, i64 %cap) {
entry:
  %slot = alloca i64
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %ok = call i1 @runtime.hashmapStringGet(ptr %m, ptr %s.ptr, i64 %s.len, ptr %slot, i64 8, ptr undef)
  ret i1 %ok
}

; The result slot is not a local alloca, so it could alias the key bytes.
define i1 @testMapLookupNonLocalSlot(ptr %m, ptr %p, i64 %len, i64 %cap, ptr %out) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %ok = call i1 @runtime.hashmapStringGet(ptr %m, ptr %s.ptr, i64 %s.len, ptr %out, i64 8, ptr undef)
  ret i1 %ok
}

declare void @runtime.printlock() #1

declare void @runtime.printunlock() #1

declare void @runtime.printstring(ptr nocapture readonly, i64) #1

declare void @runtime.printitf(ptr, ptr)

attributes #1 = { "tinygo-writes-console-only" }

; Print calls only write console state.
define void @testPrint(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  call void @runtime.printlock()
  call void @runtime.printstring(ptr null, i64 2)
  call void @runtime.printstring(ptr %s.ptr, i64 %s.len)
  call void @runtime.printunlock()
  ret void
}

; printitf can call user methods, which may write the bytes.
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

; A bounds check panic between the conversion and the use never reaches the use.
define i64 @testBoundsCheck(ptr %p, i64 %len, i64 %cap, i64 %max) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %oob = icmp ugt i64 %len, %max
  br i1 %oob, label %slice.throw, label %slice.next

slice.next:
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n

slice.throw:
  call void @runtime.slicePanic(ptr undef)
  unreachable
}

; The bytes may change after the bounds check.
define i64 @testBoundsCheckWriteAfter(ptr %p, i64 %len, i64 %cap, i64 %max) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %oob = icmp ugt i64 %len, %max
  br i1 %oob, label %slice.throw, label %slice.next

slice.next:
  call void @write()
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n

slice.throw:
  call void @runtime.slicePanic(ptr undef)
  unreachable
}

; Both targets continue, so the walk stops at the branch.
define i64 @testBothTargetsLive(ptr %p, i64 %len, i64 %cap, i1 %c) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  br i1 %c, label %use, label %other

use:
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  ret i64 %n

other:
  ret i64 0
}

; The loop writes the bytes before it reads the string again.
define void @testLoop(ptr %p, i64 %len, i64 %cap) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  br label %loop

loop:
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  call void @write()
  br label %loop
}

; On wasm the panic helper returns during an unwind.
define i64 @testBoundsCheckUnwind(ptr %p, i64 %len, i64 %cap, i64 %max) {
entry:
  %s = call { ptr, i64 } @runtime.stringFromBytes(ptr %p, i64 %len, i64 %cap)
  %oob = icmp ugt i64 %len, %max
  br i1 %oob, label %slice.throw, label %slice.next

slice.next:
  %s.ptr = extractvalue { ptr, i64 } %s, 0
  %s.len = extractvalue { ptr, i64 } %s, 1
  %n = call i64 @count(ptr %s.ptr, i64 %s.len)
  br label %common.ret

slice.throw:
  call void @runtime.slicePanic(ptr undef)
  br label %common.ret

common.ret:
  %r = phi i64 [ %n, %slice.next ], [ undef, %slice.throw ]
  ret i64 %r
}
