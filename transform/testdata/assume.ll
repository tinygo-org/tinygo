target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@runtime.unwindPendingSignal = global i1 false

declare void @llvm.assume(i1)

declare void @use(ptr, i32)

; The len <= cap assume is removed.
define void @lenCap(ptr %ptr, i32 %len, i32 %cap) {
entry:
  %0 = icmp ule i32 %len, %cap
  call void @llvm.assume(i1 %0), !tinygo.lencap !0
  call void @use(ptr %ptr, i32 %len)
  ret void
}

; Both len <= cap assumes on one condition are removed.
define void @lenCapShared(ptr %ptr, i32 %len, i32 %cap) {
entry:
  %0 = icmp ule i32 %len, %cap
  call void @llvm.assume(i1 %0), !tinygo.lencap !0
  call void @use(ptr %ptr, i32 %len)
  call void @llvm.assume(i1 %0), !tinygo.lencap !0
  ret void
}

; An assume without the metadata remains.
define void @other(ptr %ptr, i32 %len) {
entry:
  %0 = icmp ne ptr %ptr, null
  call void @llvm.assume(i1 %0)
  call void @use(ptr %ptr, i32 %len)
  ret void
}

; The unwind assumption remains.
define void @unwind(ptr %ptr, i32 %len) {
entry:
  %unwind.entry = load i1, ptr @runtime.unwindPendingSignal, align 1
  %0 = xor i1 %unwind.entry, true
  call void @llvm.assume(i1 %0)
  call void @use(ptr %ptr, i32 %len)
  ret void
}

!0 = !{}
