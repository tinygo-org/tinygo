target datalayout = "e-P1-p:16:8-i8:8-i16:8-i32:8-i64:8-f32:8-f64:8-n8:16-a:8"
target triple = "avr-unknown-unknown"

%lessSwap = type { { ptr, ptr addrspace(1) }, { ptr, ptr addrspace(1) } }

declare void @args18(%lessSwap, i32, i16, i16, i16) addrspace(1)

declare void @args20(%lessSwap, i32, i32, i32) addrspace(1)

declare void @varargs(ptr, ...) addrspace(1)

define void @registerArgs(%lessSwap %data) addrspace(1) {
  call addrspace(1) void @args18(%lessSwap %data, i32 0, i16 1, i16 2, i16 3)
  ret void
}

define void @stackArgs(%lessSwap %data) addrspace(1) {
  %avr.callframe = alloca i8, align 1
  store volatile i8 0, ptr %avr.callframe, align 1
  call addrspace(1) void @args20(%lessSwap %data, i32 0, i32 1, i32 2)
  ret void
}

define void @varargsCall(ptr %p) addrspace(1) {
  %avr.callframe = alloca i8, align 1
  store volatile i8 0, ptr %avr.callframe, align 1
  call addrspace(1) void (ptr, ...) @varargs(ptr %p, i8 1)
  ret void
}
