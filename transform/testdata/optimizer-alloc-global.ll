target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

@allocation = internal global ptr null

declare noalias nonnull ptr @runtime.alloc(i32, ptr) allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc"
declare void @runtime.free(ptr)
declare void @runtime.nilPanic()

define void @allocate() {
entry:
  %allocation = call ptr @runtime.alloc(i32 4, ptr inttoptr (i32 5 to ptr))
  store ptr %allocation, ptr @allocation
  ret void
}

define void @set(ptr %value) {
entry:
  %allocation = load ptr, ptr @allocation
  store ptr %value, ptr %allocation
  ret void
}

define ptr @get() {
entry:
  %allocation = load ptr, ptr @allocation
  %value = load ptr, ptr %allocation
  ret ptr %value
}
