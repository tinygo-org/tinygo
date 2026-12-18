target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@main.v = local_unnamed_addr global i32 3
@main.fp = local_unnamed_addr global ptr @add

@_Cgo_static_add = alias i32 (i32, i32), ptr @add

declare void @externalCall(ptr) local_unnamed_addr

define internal i32 @add(i32 %a, i32 %b) {
entry:
  %sum = add i32 %a, %b
  ret i32 %sum
}

define void @runtime.initAll() unnamed_addr {
entry:
  call void @externalCall(ptr @_Cgo_static_add)
  ret void
}
