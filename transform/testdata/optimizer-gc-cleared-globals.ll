target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

@pointer = internal global ptr null
@slice = internal global { ptr, i32, i32 } zeroinitializer
@array = internal global [4 x ptr] zeroinitializer
@atomic = internal global ptr null
@constant = internal global ptr null
@object = internal global i32 0

declare noalias nonnull ptr @runtime.alloc(i32, ptr)
declare void @runtime.free(ptr)
declare void @runtime.nilPanic()
declare i32 @runtime.gcGlobalRootCount()
declare ptr @runtime.gcGlobalRoot(i32)
declare i32 @runtime.gcGlobalRootSize(i32)
declare void @llvm.memset.p0.i32(ptr nocapture writeonly, i8, i32, i1 immarg)

define {i32, ptr, i32} @roots(i32 %index) {
entry:
  %count = call i32 @runtime.gcGlobalRootCount()
  %root = call ptr @runtime.gcGlobalRoot(i32 %index)
  %size = call i32 @runtime.gcGlobalRootSize(i32 %index)
  %result0 = insertvalue {i32, ptr, i32} undef, i32 %count, 0
  %result1 = insertvalue {i32, ptr, i32} %result0, ptr %root, 1
  %result2 = insertvalue {i32, ptr, i32} %result1, i32 %size, 2
  ret {i32, ptr, i32} %result2
}

define void @fill(ptr %object, i32 %index, i32 %len) {
entry:
  store ptr %object, ptr @pointer
  %slice0 = insertvalue { ptr, i32, i32 } undef, ptr %object, 0
  %slice1 = insertvalue { ptr, i32, i32 } %slice0, i32 %len, 1
  %slice2 = insertvalue { ptr, i32, i32 } %slice1, i32 %len, 2
  store { ptr, i32, i32 } %slice2, ptr @slice
  %element = getelementptr inbounds [4 x ptr], ptr @array, i32 0, i32 %index
  store ptr %object, ptr %element
  call void @atomicStore(ptr @atomic, ptr %object)
  store ptr @object, ptr @constant
  ret void
}

define void @clear() {
entry:
  store ptr null, ptr @pointer
  store { ptr, i32, i32 } zeroinitializer, ptr @slice
  call void @llvm.memset.p0.i32(ptr @array, i8 0, i32 16, i1 false)
  call void @atomicStore(ptr @atomic, ptr null)
  store ptr null, ptr @constant
  ret void
}

define internal void @atomicStore(ptr %address, ptr %value) {
entry:
  store atomic ptr %value, ptr %address seq_cst, align 4
  ret void
}
