; ModuleID = 'memory.go'
source_filename = "memory.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

declare void @runtime.trackPointer(ptr readonly captures(none), ptr, ptr) #0

; Function Attrs: nounwind
define internal void @"main.init$vars"(ptr %context) unnamed_addr #1 {
entry:
  ret void
}

; Function Attrs: nounwind
define hidden void @main.init(ptr %0) unnamed_addr #1 {
entry:
  call void @"main.init$vars"(ptr undef)
  ret void
}

; Function Attrs: nounwind
define hidden ptr @main.newInt(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %memory.new = call align 4 ptr @runtime.allocCaps(i32 4, ptr nonnull inttoptr (i32 3 to ptr), i32 1, ptr undef) #4
  call void @runtime.trackPointer(ptr %memory.new, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %memory.new
}

declare ptr @runtime.allocCaps(i32, ptr, i32, ptr) #0

; Function Attrs: nounwind
define hidden ptr @main.newPair(i32 %caps, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %memory.new = call align 4 ptr @runtime.allocCaps(i32 8, ptr nonnull inttoptr (i32 69 to ptr), i32 %caps, ptr undef) #4
  call void @runtime.trackPointer(ptr %memory.new, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %memory.new
}

; Function Attrs: nounwind
define hidden ptr @main.newEmpty(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %memory.new = call align 1 ptr @runtime.alloc_zero(i32 0, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #4
  call void @runtime.trackPointer(ptr nonnull %memory.new, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %memory.new
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc_zero(i32, ptr, ptr) #2

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.makeBytes(i32 %n, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %slice.maxcap = icmp slt i32 %n, 0
  br i1 %slice.maxcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %makeslice.buf = call align 1 ptr @runtime.allocCaps(i32 %n, ptr nonnull inttoptr (i32 3 to ptr), i32 1, ptr undef) #4
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %makeslice.buf, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %n, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %n, 2
  call void @runtime.trackPointer(ptr %makeslice.buf, ptr nonnull %stackalloc, ptr undef) #4
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #4
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

declare void @runtime.slicePanic(ptr) #3

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.makePairs(i32 %n, i32 %c, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %slice.lowhigh = icmp ugt i32 %n, %c
  %slice.maxcap = icmp ugt i32 %c, 268435455
  %slice.lowcap = or i1 %slice.lowhigh, %slice.maxcap
  br i1 %slice.lowcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %makeslice.cap = shl nuw nsw i32 %c, 3
  %makeslice.buf = call align 4 ptr @runtime.allocCaps(i32 %makeslice.cap, ptr nonnull inttoptr (i32 69 to ptr), i32 2, ptr undef) #4
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %makeslice.buf, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %n, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %c, 2
  call void @runtime.trackPointer(ptr %makeslice.buf, ptr nonnull %stackalloc, ptr undef) #4
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #4
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, ptr } @main.newIntFunc(ptr %context) unnamed_addr #1 {
entry:
  ret { ptr, ptr } { ptr null, ptr @"runtime/memory.New[basic:int]" }
}

; Function Attrs: nounwind
define linkonce_odr hidden ptr @"runtime/memory.New[basic:int]"(i32 %caps, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %memory.new = call align 4 ptr @runtime.allocCaps(i32 4, ptr nonnull inttoptr (i32 3 to ptr), i32 %caps, ptr undef) #4
  call void @runtime.trackPointer(ptr %memory.new, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %memory.new
}

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #3 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "tinygo-noheap" }
attributes #4 = { nounwind }
