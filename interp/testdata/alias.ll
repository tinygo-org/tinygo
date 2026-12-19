target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@main.v = global i32 0
@main.fp = global ptr null

; cgo declares each static C function as an alias, as _Cgo_static_add here.
@_Cgo_static_add = alias i32 (i32, i32), ptr @add

declare void @externalCall(ptr)

define internal i32 @add(i32 %a, i32 %b) {
entry:
  %sum = add i32 %a, %b
  ret i32 %sum
}

define void @runtime.initAll() unnamed_addr {
entry:
  call void @main.init(ptr undef)
  call void @other.init(ptr undef)
  ret void
}

define internal void @main.init(ptr %context) unnamed_addr {
entry:
  %sum = call i32 @_Cgo_static_add(i32 1, i32 2)
  store i32 %sum, ptr @main.v
  store ptr @_Cgo_static_add, ptr @main.fp
  ret void
}

define internal void @other.init(ptr %context) unnamed_addr {
entry:
  call void @externalCall(ptr @_Cgo_static_add)
  ret void
}
