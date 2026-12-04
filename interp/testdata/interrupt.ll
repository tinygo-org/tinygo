target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

%"runtime/interrupt.Interrupt" = type { i64 }
%"runtime/interrupt.handle" = type { ptr, i64, %"runtime/interrupt.Interrupt" }

@runtime.heapStart = global i64 0
@"machine$interrupt18" = internal constant %"runtime/interrupt.handle" { ptr null, i64 ptrtoint (ptr @machine.handleInterrupt to i64), %"runtime/interrupt.Interrupt" { i64 18 } }

declare void @"runtime/interrupt.use"(%"runtime/interrupt.Interrupt")

define void @runtime.initAll() {
  call void @machine.init(ptr undef)
  call void @runtime.init(ptr undef)
  ret void
}

; On AVR, the compiler adds this call for each interrupt.New.
define internal void @machine.init(ptr %context) {
  call void @"runtime/interrupt.use"(%"runtime/interrupt.Interrupt" { i64 ptrtoint (ptr @"machine$interrupt18" to i64) })
  ret void
}

; The handler reads @runtime.heapStart, but interp can still fold the store
; below because the call to runtime/interrupt.use never executes.
define internal void @machine.handleInterrupt(i64 %interrupt, ptr %context) {
  %heapStart = load i64, ptr @runtime.heapStart
  ret void
}

define internal void @runtime.init(ptr %context) {
  store i64 100, ptr @runtime.heapStart
  ret void
}
