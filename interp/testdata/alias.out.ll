target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@main.v = local_unnamed_addr global i32 3
@main.fp = local_unnamed_addr global ptr @add
@weak.v = local_unnamed_addr global i32 0
@weak.fp = local_unnamed_addr global ptr @weakAlias
@weak.same = local_unnamed_addr global i1 false
@low.v = local_unnamed_addr global i64 0
@strong.v = local_unnamed_addr global i32 0
@strong.fp = local_unnamed_addr global ptr @strongAlias

@_Cgo_static_add = alias i32 (i32, i32), ptr @add
@weakAlias = weak alias i32 (), ptr @impl
@strongAlias = alias i32 (), ptr @weakImpl

declare void @externalCall(ptr) local_unnamed_addr

define internal i32 @add(i32 %a, i32 %b) {
entry:
  %sum = add i32 %a, %b
  ret i32 %sum
}

define i32 @impl() {
entry:
  ret i32 1
}

define weak i32 @weakImpl() {
entry:
  ret i32 1
}

define internal fastcc i1 @isImpl(ptr %fn) unnamed_addr {
entry:
  %same = icmp eq ptr %fn, @impl
  ret i1 %same
}

define void @runtime.initAll() unnamed_addr {
entry:
  call void @externalCall(ptr @_Cgo_static_add)
  %v = call i32 @weakAlias()
  store i32 %v, ptr @weak.v, align 4
  %same = call fastcc i1 @isImpl(ptr @weakAlias)
  store i1 %same, ptr @weak.same, align 1
  call fastcc void @low.init(ptr undef)
  %v1 = call i32 @strongAlias()
  store i32 %v1, ptr @strong.v, align 4
  ret void
}

define internal fastcc void @low.init(ptr %context) unnamed_addr {
entry:
  %addr = ptrtoint ptr @weakAlias to i64
  %low = and i64 %addr, 1
  store i64 %low, ptr @low.v, align 8
  ret void
}
