target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

%"runtime/interrupt.handle" = type { ptr, i64, %"runtime/interrupt.Interrupt" }
%"runtime/interrupt.Interrupt" = type { i64 }

@runtime.heapStart = local_unnamed_addr global i64 100
@"machine$interrupt18" = internal constant %"runtime/interrupt.handle" { ptr null, i64 ptrtoint (ptr @machine.handleInterrupt to i64), %"runtime/interrupt.Interrupt" { i64 18 } }

declare void @"runtime/interrupt.use"(%"runtime/interrupt.Interrupt") local_unnamed_addr

define void @runtime.initAll() local_unnamed_addr {
  call void @"runtime/interrupt.use"(%"runtime/interrupt.Interrupt" { i64 ptrtoint (ptr @"machine$interrupt18" to i64) })
  ret void
}

define internal void @machine.handleInterrupt(i64 %interrupt, ptr %context) {
  ret void
}
