target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

%string = type { ptr, i32 }

@pointers = global [40 x ptr] zeroinitializer
@mixed = global { ptr, i32, ptr, ptr, i64, ptr } zeroinitializer
@strings = global [17 x %string] zeroinitializer
@longRun = global { [40 x ptr], i32, ptr } zeroinitializer
@noPointers = global [4 x i32] zeroinitializer
@runtime.gcGlobalRoots = internal constant [6 x { ptr, i32 }] [{ ptr, i32 } { ptr @pointers, i32 160 }, { ptr, i32 } { ptr @mixed, i32 155 }, { ptr, i32 } { ptr @strings, i32 -1431655765 }, { ptr, i32 } { ptr getelementptr (i8, ptr @strings, i32 128), i32 4 }, { ptr, i32 } { ptr @longRun, i32 160 }, { ptr, i32 } { ptr getelementptr (i8, ptr @longRun, i32 164), i32 4 }]

define i32 @runtime.gcGlobalRootCount() {
entry:
  ret i32 6
}

define ptr @runtime.gcGlobalRoot(i32 %0) {
entry:
  %1 = getelementptr inbounds [6 x { ptr, i32 }], ptr @runtime.gcGlobalRoots, i32 0, i32 %0
  %2 = getelementptr inbounds nuw { ptr, i32 }, ptr %1, i32 0, i32 0
  %3 = load ptr, ptr %2, align 4
  ret ptr %3
}

define i32 @runtime.gcGlobalRootSize(i32 %0) {
entry:
  %1 = getelementptr inbounds [6 x { ptr, i32 }], ptr @runtime.gcGlobalRoots, i32 0, i32 %0
  %2 = getelementptr inbounds nuw { ptr, i32 }, ptr %1, i32 0, i32 1
  %3 = load i32, ptr %2, align 4
  ret i32 %3
}

define i1 @runtime.gcGlobalRootHasBitmaps() {
entry:
  ret i1 true
}
