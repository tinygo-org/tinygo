target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@main.v = global i32 0
@main.fp = global ptr null
@weak.v = global i32 0
@weak.fp = global ptr null
@weak.same = global i1 false
@low.v = global i64 0
@strong.v = global i32 0
@strong.fp = global ptr null

; cgo declares each static C function as an alias, as _Cgo_static_add here.
@_Cgo_static_add = alias i32 (i32, i32), ptr @add

; The linker can replace the alias.
@weakAlias = weak alias i32 (), ptr @impl

; The linker can replace the aliasee, but not the alias.
@strongAlias = alias i32 (), ptr @weakImpl

declare void @externalCall(ptr)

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

define internal ptr @getStrongAlias() {
entry:
  ret ptr @strongAlias
}

define internal i1 @isImpl(ptr %fn) {
entry:
  %same = icmp eq ptr %fn, @impl
  ret i1 %same
}

define void @runtime.initAll() unnamed_addr {
entry:
  call void @main.init(ptr undef)
  call void @other.init(ptr undef)
  call void @weak.init(ptr undef)
  call void @low.init(ptr undef)
  call void @strong.init(ptr undef)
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

define internal void @weak.init(ptr %context) unnamed_addr {
entry:
  %v = call i32 @weakAlias()
  store i32 %v, ptr @weak.v
  store ptr @weakAlias, ptr @weak.fp
  %same = call i1 @isImpl(ptr @weakAlias)
  store i1 %same, ptr @weak.same
  ret void
}

define internal void @low.init(ptr %context) unnamed_addr {
entry:
  %addr = ptrtoint ptr @weakAlias to i64
  %low = and i64 %addr, 1
  store i64 %low, ptr @low.v
  ret void
}

define internal void @strong.init(ptr %context) unnamed_addr {
entry:
  %v = call i32 @strongAlias()
  store i32 %v, ptr @strong.v
  %fp = call ptr @getStrongAlias()
  store ptr %fp, ptr @strong.fp
  ret void
}
