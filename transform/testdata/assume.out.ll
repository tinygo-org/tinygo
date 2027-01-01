target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@runtime.unwindPendingSignal = global i1 false

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(inaccessiblemem: write)
declare void @llvm.assume(i1 noundef) #0

declare void @use(ptr, i32)

define void @lenCap(ptr %ptr, i32 %len, i32 %cap) {
entry:
  %0 = icmp ule i32 %len, %cap
  call void @use(ptr %ptr, i32 %len)
  ret void
}

define void @lenCapShared(ptr %ptr, i32 %len, i32 %cap) {
entry:
  %0 = icmp ule i32 %len, %cap
  call void @use(ptr %ptr, i32 %len)
  ret void
}

define void @other(ptr %ptr, i32 %len) {
entry:
  %0 = icmp ne ptr %ptr, null
  call void @llvm.assume(i1 %0)
  call void @use(ptr %ptr, i32 %len)
  ret void
}

define void @unwind(ptr %ptr, i32 %len) {
entry:
  %unwind.entry = load i1, ptr @runtime.unwindPendingSignal, align 1
  %0 = xor i1 %unwind.entry, true
  call void @llvm.assume(i1 %0)
  call void @use(ptr %ptr, i32 %len)
  ret void
}

attributes #0 = { nocallback nofree nosync nounwind willreturn memory(inaccessiblemem: write) }
