target datalayout = "e-m:e-p:32:32-Fi8-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "thumbv7m-unknown-unknown-eabi"

%"runtime/interrupt.handle" = type { ptr, i32, %"runtime/interrupt.Interrupt" }
%"runtime/interrupt.Interrupt" = type { i32 }

@TIM1 = internal global i32 1
@TIM2 = internal global i32 2
@TIM3 = internal global i32 3

@"machine$interrupt1" = internal unnamed_addr constant %"runtime/interrupt.handle" { ptr @TIM1, i32 ptrtoint (ptr @handleInterrupt to i32), %"runtime/interrupt.Interrupt" { i32 1 } }, align 1
@"machine$interrupt2" = internal unnamed_addr constant %"runtime/interrupt.handle" { ptr @TIM2, i32 ptrtoint (ptr @handleInterrupt to i32), %"runtime/interrupt.Interrupt" { i32 2 } }, align 1
@"machine$interrupt3" = internal unnamed_addr constant %"runtime/interrupt.handle" { ptr @TIM3, i32 ptrtoint (ptr @handleInterrupt to i32), %"runtime/interrupt.Interrupt" { i32 3 } }, align 1

declare ptr @runtime.alloc(i32, ptr)
declare void @runtime.free(ptr)
declare void @runtime.nilPanic()
declare void @"runtime/interrupt.callHandlers"(i32, ptr)
declare void @enableIRQ(i32)
declare void @callback(i32)

define void @start() {
entry:
  call void @setInterrupt(ptr @TIM2)
  ret void
}

define internal void @setInterrupt(ptr %t) {
entry:
  %isnil = icmp eq ptr %t, null
  br i1 %isnil, label %throw, label %next

throw:
  call void @runtime.nilPanic()
  unreachable

next:
  store i32 0, ptr %t
  %num = call i32 @registerInterrupt(ptr %t)
  call void @enableIRQ(i32 %num)
  ret void
}

define internal i32 @registerInterrupt(ptr %t) {
entry:
  %is1 = icmp eq ptr %t, @TIM1
  br i1 %is1, label %case1, label %next1

case1:
  ret i32 ptrtoint (ptr @"machine$interrupt1" to i32)

next1:
  %is2 = icmp eq ptr %t, @TIM2
  br i1 %is2, label %case2, label %next2

case2:
  ret i32 ptrtoint (ptr @"machine$interrupt2" to i32)

next2:
  %is3 = icmp eq ptr %t, @TIM3
  br i1 %is3, label %case3, label %next3

case3:
  ret i32 ptrtoint (ptr @"machine$interrupt3" to i32)

next3:
  ret i32 0
}

define internal void @handleInterrupt(i32 %num, ptr %context) {
entry:
  %value = load volatile i32, ptr %context
  call void @callback(i32 %value)
  ret void
}

define void @TIM1_IRQHandler() {
entry:
  call void @"runtime/interrupt.callHandlers"(i32 1, ptr undef)
  ret void
}

define void @TIM2_IRQHandler() {
entry:
  call void @"runtime/interrupt.callHandlers"(i32 2, ptr undef)
  ret void
}

define void @TIM3_IRQHandler() {
entry:
  call void @"runtime/interrupt.callHandlers"(i32 3, ptr undef)
  ret void
}
