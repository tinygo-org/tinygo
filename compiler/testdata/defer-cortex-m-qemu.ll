; ModuleID = 'defer.go'
source_filename = "defer.go"
target datalayout = "e-m:e-p:32:32-Fi8-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "thumbv7m-unknown-unknown-eabi"

%runtime.deferFrame = type { ptr, ptr, [1 x ptr], ptr, i8, %runtime._interface, ptr }
%runtime._interface = type { ptr, ptr }

; Function Attrs: nounwind
define internal void @"main.init$vars"(ptr %context) unnamed_addr #0 {
entry:
  ret void
}

; Function Attrs: nounwind
define hidden void @main.init(ptr %0) unnamed_addr #0 {
entry:
  call void @"main.init$vars"(ptr undef)
  ret void
}

declare void @main.external(ptr) #1

; Function Attrs: nounwind
define hidden void @main.deferSimple(ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  call void @main.external(ptr undef) #8
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %1
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferSimple$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  %3 = load ptr, ptr %deferPtr, align 4
  %stackIsNil5 = icmp eq ptr %3, null
  br i1 %stackIsNil5, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  %stack.next.gep6 = getelementptr inbounds nuw i8, ptr %3, i32 4
  %stack.next7 = load ptr, ptr %stack.next.gep6, align 4
  store ptr %stack.next7, ptr %deferPtr, align 4
  %callback9 = load i32, ptr %3, align 4
  switch i32 %callback9, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  call void @"main.deferSimple$1"(ptr undef)
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nocallback nofree nosync nounwind willreturn
declare ptr @llvm.stacksave.p0() #2

declare void @runtime.setupDeferFrame(ptr dereferenceable_or_null(32), ptr, ptr) #1

declare void @runtime.destroyDeferFrame(ptr dereferenceable_or_null(32), ptr) #1

; Function Attrs: nounwind
define internal void @"main.deferSimple$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 3, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

declare void @runtime.printlock(ptr) #3

declare void @runtime.printint32(i32, ptr) #3

declare void @runtime.printunlock(ptr) #3

; Function Attrs: nounwind
define hidden void @main.noPanicCall(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 1, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deferNoPanicCall(ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  call void @main.noPanicCall(ptr undef)
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %1 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %1, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %1, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %1, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferNoPanicCall$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferNoPanicCall$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 2, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden i1 @main.noPanicArithmetic(i32 %a, i32 %b, ptr %context) unnamed_addr #0 {
entry:
  %0 = add i32 %a, %b
  %1 = icmp sgt i32 %0, 3
  ret i1 %1
}

; Function Attrs: nounwind
define hidden i1 @main.deferNoPanicArithmetic(i32 %a, i32 %b, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = call align 1 dereferenceable(1) ptr @runtime.alloc(i32 1, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %2 = call i1 @main.noPanicArithmetic(i32 %a, i32 %b, ptr undef)
  store i1 %2, ptr %1, align 1
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  %3 = load i1, ptr %1, align 1
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i1 %3

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %4, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %4, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferNoPanicArithmetic$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret i1 poison

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc(i32, ptr, ptr) #4

; Function Attrs: nounwind
define internal void @"main.deferNoPanicArithmetic$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 4, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.panicDivide(i32 %a, i32 %b, ptr %context) unnamed_addr #0 {
entry:
  %0 = icmp eq i32 %b, 0
  br i1 %0, label %divbyzero.throw, label %divbyzero.next

divbyzero.next:                                   ; preds = %entry
  %1 = icmp eq i32 %b, -1
  %2 = icmp eq i32 %a, -2147483648
  %3 = and i1 %1, %2
  %4 = select i1 %3, i32 1, i32 %b
  %5 = sdiv i32 %a, %4
  ret i32 %5

divbyzero.throw:                                  ; preds = %entry
  call void @runtime.divideByZeroPanic(ptr undef) #8
  unreachable
}

declare void @runtime.divideByZeroPanic(ptr) #5

; Function Attrs: nounwind
define hidden i32 @main.deferPanicDivide(i32 %a, i32 %b, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %3 = call i32 @main.panicDivide(i32 %a, i32 %b, ptr undef)
  store i32 %3, ptr %1, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

rundefers.block:                                  ; preds = %2
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %5 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %5, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %5, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %5, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferPanicDivide$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  %6 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %6

lpad:                                             ; preds = %entry
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  %7 = load ptr, ptr %deferPtr, align 4
  %stackIsNil5 = icmp eq ptr %7, null
  br i1 %stackIsNil5, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  %stack.next.gep6 = getelementptr inbounds nuw i8, ptr %7, i32 4
  %stack.next7 = load ptr, ptr %stack.next.gep6, align 4
  store ptr %stack.next7, ptr %deferPtr, align 4
  %callback9 = load i32, ptr %7, align 4
  switch i32 %callback9, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  call void @"main.deferPanicDivide$1"(ptr undef)
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferPanicDivide$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 6, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deferMultiple(ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca2 = alloca { i32, ptr }, align 4
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack14 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack14, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  store i32 1, ptr %defer.alloca2, align 4
  %defer.alloca2.repack16 = getelementptr inbounds nuw i8, ptr %defer.alloca2, i32 4
  store ptr %defer.alloca, ptr %defer.alloca2.repack16, align 4
  store ptr %defer.alloca2, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  call void @main.external(ptr undef) #8
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %1
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback1, %rundefers.callback0, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
    i32 1, label %rundefers.callback1
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferMultiple$1"(ptr undef)
  br label %rundefers.loophead

rundefers.callback1:                              ; preds = %rundefers.loop
  call void @"main.deferMultiple$2"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end3
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  br label %rundefers.loophead6

rundefers.loophead6:                              ; preds = %rundefers.callback113, %rundefers.callback012, %lpad
  %3 = load ptr, ptr %deferPtr, align 4
  %stackIsNil7 = icmp eq ptr %3, null
  br i1 %stackIsNil7, label %rundefers.end3, label %rundefers.loop5

rundefers.loop5:                                  ; preds = %rundefers.loophead6
  %stack.next.gep8 = getelementptr inbounds nuw i8, ptr %3, i32 4
  %stack.next9 = load ptr, ptr %stack.next.gep8, align 4
  store ptr %stack.next9, ptr %deferPtr, align 4
  %callback11 = load i32, ptr %3, align 4
  switch i32 %callback11, label %rundefers.default4 [
    i32 0, label %rundefers.callback012
    i32 1, label %rundefers.callback113
  ]

rundefers.callback012:                            ; preds = %rundefers.loop5
  call void @"main.deferMultiple$1"(ptr undef)
  br label %rundefers.loophead6

rundefers.callback113:                            ; preds = %rundefers.loop5
  call void @"main.deferMultiple$2"(ptr undef)
  br label %rundefers.loophead6

rundefers.default4:                               ; preds = %rundefers.loop5
  unreachable

rundefers.end3:                                   ; preds = %rundefers.loophead6
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferMultiple$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 3, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define internal void @"main.deferMultiple$2"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 5, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deferInfiniteLoop(ptr %context) unnamed_addr #0 {
entry:
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  br label %for.body

for.body:                                         ; preds = %for.body, %entry
  %defer.next = load ptr, ptr %deferPtr, align 4
  %defer.alloc.call = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 135 to ptr), ptr undef) #8
  store i32 0, ptr %defer.alloc.call, align 4
  %defer.alloc.call.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 4
  store ptr %defer.next, ptr %defer.alloc.call.repack1, align 4
  %defer.alloc.call.repack3 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 8
  store i32 8, ptr %defer.alloc.call.repack3, align 4
  store ptr %defer.alloc.call, ptr %deferPtr, align 4
  br label %for.body

recover:                                          ; preds = %rundefers.end
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %lpad
  br i1 poison, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  switch i32 poison, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %recover
}

; Function Attrs: nounwind
define hidden void @main.deferLoop(ptr %context) unnamed_addr #0 {
entry:
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  br label %for.loop

for.loop:                                         ; preds = %for.body, %entry
  %1 = phi i32 [ 0, %entry ], [ %3, %for.body ]
  %2 = icmp slt i32 %1, 10
  br i1 %2, label %for.body, label %for.done

for.body:                                         ; preds = %for.loop
  %defer.next = load ptr, ptr %deferPtr, align 4
  %defer.alloc.call = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 135 to ptr), ptr undef) #8
  store i32 0, ptr %defer.alloc.call, align 4
  %defer.alloc.call.repack13 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 4
  store ptr %defer.next, ptr %defer.alloc.call.repack13, align 4
  %defer.alloc.call.repack15 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 8
  store i32 %1, ptr %defer.alloc.call.repack15, align 4
  store ptr %defer.alloc.call, ptr %deferPtr, align 4
  %3 = add i32 %1, 1
  br label %for.loop

for.done:                                         ; preds = %for.loop
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %for.done
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %4, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %4, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %gep = getelementptr inbounds nuw i8, ptr %4, i32 8
  %param = load i32, ptr %gep, align 4
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 %param, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define hidden void @main.deferBetweenLoops(ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %defer.args = alloca { i32 }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  br label %for.loop

for.loop:                                         ; preds = %for.body, %entry
  %1 = phi i32 [ 0, %entry ], [ %3, %for.body ]
  %2 = icmp slt i32 %1, 10
  br i1 %2, label %for.body, label %for.done

for.body:                                         ; preds = %for.loop
  %3 = add i32 %1, 1
  br label %for.loop

for.done:                                         ; preds = %for.loop
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 1, ptr %defer.args, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack16 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack16, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  br label %for.loop1

for.loop1:                                        ; preds = %for.body2, %for.done
  %4 = phi i32 [ 0, %for.done ], [ %6, %for.body2 ]
  %5 = icmp slt i32 %4, 10
  br i1 %5, label %for.body2, label %for.done3

for.body2:                                        ; preds = %for.loop1
  %6 = add i32 %4, 1
  br label %for.loop1

for.done3:                                        ; preds = %for.loop1
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %for.done3
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %7 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %7, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %7, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %7, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %param = load i32, ptr %defer.args, align 4
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 %param, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end4
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead7

rundefers.loophead7:                              ; preds = %rundefers.callback013, %lpad
  br i1 poison, label %rundefers.end4, label %rundefers.loop6

rundefers.loop6:                                  ; preds = %rundefers.loophead7
  switch i32 poison, label %rundefers.default5 [
    i32 0, label %rundefers.callback013
  ]

rundefers.callback013:                            ; preds = %rundefers.loop6
  br label %rundefers.loophead7

rundefers.default5:                               ; preds = %rundefers.loop6
  unreachable

rundefers.end4:                                   ; preds = %rundefers.loophead7
  br label %recover
}

; Function Attrs: nounwind
define hidden i32 @main.storeAlloc(i32 %v, ptr %context) unnamed_addr #0 {
entry:
  %complit = call align 4 dereferenceable(8) ptr @runtime.alloc(i32 8, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  store i32 %v, ptr %complit, align 4
  %0 = getelementptr inbounds nuw i8, ptr %complit, i32 4
  %1 = load i32, ptr %0, align 4
  ret i32 %1
}

; Function Attrs: nounwind
define hidden i32 @main.deferStoreAlloc(i32 %v, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %2 = call i32 @main.storeAlloc(i32 %v, ptr undef)
  store i32 %2, ptr %1, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  %3 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %3

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %4, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %4, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferStoreAlloc$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret i32 poison

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferStoreAlloc$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 9, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden {} @main.loadZeroSize(ptr %p, ptr %context) unnamed_addr #0 {
entry:
  ret {} zeroinitializer
}

; Function Attrs: nounwind
define hidden void @main.deferLoadZeroSize(ptr %p, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %1 = call {} @main.loadZeroSize(ptr %p, ptr undef)
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferLoadZeroSize$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferLoadZeroSize$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 10, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.loadNamedUnsafePointer(ptr %p, ptr %context) unnamed_addr #0 {
entry:
  %0 = load i32, ptr %p, align 4
  ret i32 %0
}

; Function Attrs: nounwind
define hidden i32 @main.deferLoadNamedUnsafePointer(ptr %p, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %2 = call i32 @main.loadNamedUnsafePointer(ptr %p, ptr undef)
  store i32 %2, ptr %1, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  %3 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %3

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %4, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %4, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferLoadNamedUnsafePointer$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret i32 poison

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferLoadNamedUnsafePointer$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 11, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden void @main.storeParam(ptr dereferenceable_or_null(4) %p, ptr %context) unnamed_addr #0 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %store.throw, label %store.next

store.next:                                       ; preds = %entry
  store i32 1, ptr %p, align 4
  ret void

store.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  unreachable
}

declare void @runtime.nilPanic(ptr) #5

; Function Attrs: nounwind
define hidden void @main.deferStoreParam(ptr dereferenceable_or_null(4) %p, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  call void @main.storeParam(ptr %p, ptr undef)
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %1
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferStoreParam$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  %3 = load ptr, ptr %deferPtr, align 4
  %stackIsNil5 = icmp eq ptr %3, null
  br i1 %stackIsNil5, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  %stack.next.gep6 = getelementptr inbounds nuw i8, ptr %3, i32 4
  %stack.next7 = load ptr, ptr %stack.next.gep6, align 4
  store ptr %stack.next7, ptr %deferPtr, align 4
  %callback9 = load i32, ptr %3, align 4
  switch i32 %callback9, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  call void @"main.deferStoreParam$1"(ptr undef)
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferStoreParam$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 12, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.indexArray(i32 %v, ptr %context) unnamed_addr #0 {
entry:
  %buf = call align 4 dereferenceable(16) ptr @runtime.alloc(i32 16, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %0 = getelementptr inbounds nuw i8, ptr %buf, i32 4
  store i32 %v, ptr %0, align 4
  %slice.ptr1 = getelementptr inbounds nuw i8, ptr %buf, i32 4
  %1 = load i64, ptr %slice.ptr1, align 4
  store i64 %1, ptr %buf, align 4
  ret i32 2
}

; Function Attrs: nocallback nocreateundeforpoison nofree nosync nounwind speculatable willreturn memory(none)
declare i32 @llvm.umin.i32(i32, i32) #6

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: readwrite)
declare void @llvm.memmove.p0.p0.i32(ptr writeonly captures(none), ptr readonly captures(none), i32, i1 immarg) #7

; Function Attrs: nounwind
define hidden i32 @main.deferIndexArray(i32 %v, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %2 = call i32 @main.indexArray(i32 %v, ptr undef)
  store i32 %2, ptr %1, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  %3 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %3

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %4, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %4, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferIndexArray$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  ret i32 poison

lpad:                                             ; No predecessors!
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  br i1 poison, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  switch i32 poison, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferIndexArray$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 13, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.sliceArray(i32 %n, ptr %context) unnamed_addr #0 {
entry:
  %slice.highmax = icmp ugt i32 %n, 4
  br i1 %slice.highmax, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  ret i32 %n

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #8
  unreachable
}

declare void @runtime.slicePanic(ptr) #5

; Function Attrs: nounwind
define hidden i32 @main.deferSliceArray(i32 %n, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack11 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack11, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %3 = call i32 @main.sliceArray(i32 %n, ptr undef)
  store i32 %3, ptr %1, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

rundefers.block:                                  ; preds = %2
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %rundefers.block
  %5 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %5, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %5, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %5, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  call void @"main.deferSliceArray$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end1
  %6 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %6

lpad:                                             ; preds = %entry
  br label %rundefers.loophead4

rundefers.loophead4:                              ; preds = %rundefers.callback010, %lpad
  %7 = load ptr, ptr %deferPtr, align 4
  %stackIsNil5 = icmp eq ptr %7, null
  br i1 %stackIsNil5, label %rundefers.end1, label %rundefers.loop3

rundefers.loop3:                                  ; preds = %rundefers.loophead4
  %stack.next.gep6 = getelementptr inbounds nuw i8, ptr %7, i32 4
  %stack.next7 = load ptr, ptr %stack.next.gep6, align 4
  store ptr %stack.next7, ptr %deferPtr, align 4
  %callback9 = load i32, ptr %7, align 4
  switch i32 %callback9, label %rundefers.default2 [
    i32 0, label %rundefers.callback010
  ]

rundefers.callback010:                            ; preds = %rundefers.loop3
  call void @"main.deferSliceArray$1"(ptr undef)
  br label %rundefers.loophead4

rundefers.default2:                               ; preds = %rundefers.loop3
  unreachable

rundefers.end1:                                   ; preds = %rundefers.loophead4
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferSliceArray$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 14, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deferArgument(ptr dereferenceable_or_null(4) %p, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr }, align 4
  %defer.args = alloca { ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store ptr %p, ptr %defer.args, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack17 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack17, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  call void @main.external(ptr undef) #8
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %1
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %3, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %param = load ptr, ptr %defer.args, align 4
  %setjmp1 = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result2 = icmp eq i32 %setjmp1, 0
  br i1 %setjmp.result2, label %3, label %lpad

3:                                                ; preds = %rundefers.callback0
  call void @main.storeParam(ptr %param, ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end3
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %rundefers.callback012, %rundefers.callback0, %entry
  br label %rundefers.loophead6

rundefers.loophead6:                              ; preds = %5, %lpad
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil7 = icmp eq ptr %4, null
  br i1 %stackIsNil7, label %rundefers.end3, label %rundefers.loop5

rundefers.loop5:                                  ; preds = %rundefers.loophead6
  %stack.next.gep8 = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next9 = load ptr, ptr %stack.next.gep8, align 4
  store ptr %stack.next9, ptr %deferPtr, align 4
  %callback11 = load i32, ptr %4, align 4
  switch i32 %callback11, label %rundefers.default4 [
    i32 0, label %rundefers.callback012
  ]

rundefers.callback012:                            ; preds = %rundefers.loop5
  %param14 = load ptr, ptr %defer.args, align 4
  %setjmp15 = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result16 = icmp eq i32 %setjmp15, 0
  br i1 %setjmp.result16, label %5, label %lpad

5:                                                ; preds = %rundefers.callback012
  call void @main.storeParam(ptr %param14, ptr undef)
  br label %rundefers.loophead6

rundefers.default4:                               ; preds = %rundefers.loop5
  unreachable

rundefers.end3:                                   ; preds = %rundefers.loophead6
  br label %recover
}

; Function Attrs: nounwind
define hidden void @main.deferSameFunction(ptr dereferenceable_or_null(4) %p, ptr dereferenceable_or_null(4) %q, ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca2 = alloca { i32, ptr, ptr }, align 4
  %defer.alloca = alloca { i32, ptr, ptr }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 28
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack19 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack19, align 4
  %defer.alloca.repack21 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 8
  store ptr %p, ptr %defer.alloca.repack21, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca2, align 4
  %defer.alloca2.repack23 = getelementptr inbounds nuw i8, ptr %defer.alloca2, i32 4
  store ptr %defer.alloca, ptr %defer.alloca2.repack23, align 4
  %defer.alloca2.repack25 = getelementptr inbounds nuw i8, ptr %defer.alloca2, i32 8
  store ptr %q, ptr %defer.alloca2.repack25, align 4
  store ptr %defer.alloca2, ptr %deferPtr, align 4
  %setjmp = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  call void @main.external(ptr undef) #8
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

rundefers.block:                                  ; preds = %1
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %3, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %gep = getelementptr inbounds nuw i8, ptr %2, i32 8
  %param = load ptr, ptr %gep, align 4
  %setjmp3 = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result4 = icmp eq i32 %setjmp3, 0
  br i1 %setjmp.result4, label %3, label %lpad

3:                                                ; preds = %rundefers.callback0
  call void @main.storeParam(ptr %param, ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end5
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %rundefers.callback014, %rundefers.callback0, %entry
  br label %rundefers.loophead8

rundefers.loophead8:                              ; preds = %5, %lpad
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil9 = icmp eq ptr %4, null
  br i1 %stackIsNil9, label %rundefers.end5, label %rundefers.loop7

rundefers.loop7:                                  ; preds = %rundefers.loophead8
  %stack.next.gep10 = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next11 = load ptr, ptr %stack.next.gep10, align 4
  store ptr %stack.next11, ptr %deferPtr, align 4
  %callback13 = load i32, ptr %4, align 4
  switch i32 %callback13, label %rundefers.default6 [
    i32 0, label %rundefers.callback014
  ]

rundefers.callback014:                            ; preds = %rundefers.loop7
  %gep15 = getelementptr inbounds nuw i8, ptr %4, i32 8
  %param16 = load ptr, ptr %gep15, align 4
  %setjmp17 = call i32 asm "\0Astr r7, [r1, #8]\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r8},~{r9},~{r10},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory},~{r11}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result18 = icmp eq i32 %setjmp17, 0
  br i1 %setjmp.result18, label %5, label %lpad

5:                                                ; preds = %rundefers.callback014
  call void @main.storeParam(ptr %param16, ptr undef)
  br label %rundefers.loophead8

rundefers.default6:                               ; preds = %rundefers.loop7
  unreachable

rundefers.end5:                                   ; preds = %rundefers.loophead8
  br label %recover
}

attributes #0 = { nounwind "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #1 = { "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #2 = { nocallback nofree nosync nounwind willreturn }
attributes #3 = { "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" "tinygo-writes-console-only" }
attributes #4 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #5 = { "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" "tinygo-noheap" }
attributes #6 = { nocallback nocreateundeforpoison nofree nosync nounwind speculatable willreturn memory(none) }
attributes #7 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }
attributes #8 = { nounwind }
attributes #9 = { nounwind returns_twice }
