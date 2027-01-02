target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

%string = type { ptr, i32 }

; One range is enough.
@pointers = global [40 x ptr] zeroinitializer
; Three runs in one bitmap.
@mixed = global { ptr, i32, ptr, ptr, i64, ptr } zeroinitializer
; A bitmap covers 31 words, so 17 strings need two entries.
@strings = global [17 x %string] zeroinitializer
; The range covers more pointers than a bitmap.
@longRun = global { [40 x ptr], i32, ptr } zeroinitializer
@noPointers = global [4 x i32] zeroinitializer

declare i32 @runtime.gcGlobalRootCount()

declare ptr @runtime.gcGlobalRoot(i32)

declare i32 @runtime.gcGlobalRootSize(i32)

declare i1 @runtime.gcGlobalRootHasBitmaps()
