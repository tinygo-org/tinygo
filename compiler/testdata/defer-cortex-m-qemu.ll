; ModuleID = 'defer.go'
source_filename = "defer.go"
target datalayout = "e-m:e-p:32:32-Fi8-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "thumbv7m-unknown-unknown-eabi"

%runtime.deferFrame = type { ptr, ptr, [0 x ptr], ptr, i8, %runtime._interface, ptr, { ptr, ptr }, i1 }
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  call void @main.external(ptr undef) #8
  call void @"main.deferSimple$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferSimple$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nocallback nofree nosync nounwind willreturn
declare ptr @llvm.stacksave.p0() #2

declare void @runtime.setupDeferFrame(ptr dereferenceable_or_null(40), ptr, i1, ptr) #1

; Function Attrs: nounwind
define internal void @"main.deferSimple$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  ret void
}

declare void @runtime.destroyDeferFrame(ptr dereferenceable_or_null(40), ptr) #1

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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  call void @main.noPanicCall(ptr undef)
  call void @"main.deferNoPanicCall$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferNoPanicCall$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferNoPanicCall$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferNoPanicCall$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %1 = call align 1 dereferenceable(1) ptr @runtime.alloc(i32 1, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %3 = call i1 @main.noPanicArithmetic(i32 %a, i32 %b, ptr undef)
  store i1 %3, ptr %1, align 1
  call void @"main.deferNoPanicArithmetic$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  %4 = load i1, ptr %1, align 1
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i1 %4

recover:                                          ; preds = %lpad
  %5 = load volatile i1, ptr %1, align 1
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i1 %5

lpad:                                             ; preds = %entry
  call void @"main.deferNoPanicArithmetic$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferNoPanicArithmetic$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferNoPanicArithmetic$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %3 = call i32 @main.panicDivide(i32 %a, i32 %b, ptr undef)
  store i32 %3, ptr %1, align 4
  call void @"main.deferPanicDivide$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

recover:                                          ; preds = %lpad
  %5 = load volatile i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %5

lpad:                                             ; preds = %entry
  call void @"main.deferPanicDivide$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferPanicDivide$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferPanicDivide$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack3 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack3, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  store i32 1, ptr %defer.alloca2, align 4
  %defer.alloca2.repack5 = getelementptr inbounds nuw i8, ptr %defer.alloca2, i32 4
  store ptr %defer.alloca, ptr %defer.alloca2.repack5, align 4
  store ptr %defer.alloca2, ptr %deferPtr, align 4
  call void @main.external(ptr undef) #8
  call void @"main.deferMultiple$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferMultiple$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferMultiple$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback1, %rundefers.callback0, %entry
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
  ret void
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
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  br label %for.body

for.body:                                         ; preds = %for.body, %1
  %defer.next = load ptr, ptr %deferPtr, align 4
  %defer.alloc.call = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 135 to ptr), ptr undef) #8
  store i32 0, ptr %defer.alloc.call, align 4
  %defer.alloc.call.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 4
  store ptr %defer.next, ptr %defer.alloc.call.repack1, align 4
  %defer.alloc.call.repack3 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 8
  store i32 8, ptr %defer.alloc.call.repack3, align 4
  store ptr %defer.alloc.call, ptr %deferPtr, align 4
  br label %for.body

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferInfiniteLoop$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferInfiniteLoop$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  %param = load i32, ptr %gep, align 4
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 %param, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deferLoop(ptr %context) unnamed_addr #0 {
entry:
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  br label %for.loop

for.loop:                                         ; preds = %for.body, %1
  %2 = phi i32 [ 0, %1 ], [ %4, %for.body ]
  %3 = icmp slt i32 %2, 10
  br i1 %3, label %for.body, label %for.done

for.body:                                         ; preds = %for.loop
  %defer.next = load ptr, ptr %deferPtr, align 4
  %defer.alloc.call = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 135 to ptr), ptr undef) #8
  store i32 0, ptr %defer.alloc.call, align 4
  %defer.alloc.call.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 4
  store ptr %defer.next, ptr %defer.alloc.call.repack1, align 4
  %defer.alloc.call.repack3 = getelementptr inbounds nuw i8, ptr %defer.alloc.call, i32 8
  store i32 %2, ptr %defer.alloc.call.repack3, align 4
  store ptr %defer.alloc.call, ptr %deferPtr, align 4
  %4 = add i32 %2, 1
  br label %for.loop

for.done:                                         ; preds = %for.loop
  call void @"main.deferLoop$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferLoop$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferLoop$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  %param = load i32, ptr %gep, align 4
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 %param, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deferBetweenLoops(ptr %context) unnamed_addr #0 {
entry:
  %defer.alloca = alloca { i32, ptr, i32 }, align 4
  %deferframe.buf = alloca %runtime.deferFrame, align 4
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  br label %for.loop

for.loop:                                         ; preds = %for.body, %1
  %2 = phi i32 [ 0, %1 ], [ %4, %for.body ]
  %3 = icmp slt i32 %2, 10
  br i1 %3, label %for.body, label %for.done

for.body:                                         ; preds = %for.loop
  %4 = add i32 %2, 1
  br label %for.loop

for.done:                                         ; preds = %for.loop
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack4 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack4, align 4
  %defer.alloca.repack6 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 8
  store i32 1, ptr %defer.alloca.repack6, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  br label %for.loop1

for.loop1:                                        ; preds = %for.body2, %for.done
  %5 = phi i32 [ 0, %for.done ], [ %7, %for.body2 ]
  %6 = icmp slt i32 %5, 10
  br i1 %6, label %for.body2, label %for.done3

for.body2:                                        ; preds = %for.loop1
  %7 = add i32 %5, 1
  br label %for.loop1

for.done3:                                        ; preds = %for.loop1
  call void @"main.deferBetweenLoops$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferBetweenLoops$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferBetweenLoops$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  %param = load i32, ptr %gep, align 4
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 %param, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %3 = call i32 @main.storeAlloc(i32 %v, ptr undef)
  store i32 %3, ptr %1, align 4
  call void @"main.deferStoreAlloc$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

recover:                                          ; preds = %lpad
  %5 = load volatile i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %5

lpad:                                             ; preds = %entry
  call void @"main.deferStoreAlloc$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferStoreAlloc$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferStoreAlloc$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %2 = call {} @main.loadZeroSize(ptr %p, ptr undef)
  call void @"main.deferLoadZeroSize$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferLoadZeroSize$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferLoadZeroSize$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %3 = call i32 @main.loadNamedUnsafePointer(ptr %p, ptr undef)
  store i32 %3, ptr %1, align 4
  call void @"main.deferLoadNamedUnsafePointer$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

recover:                                          ; preds = %lpad
  %5 = load volatile i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %5

lpad:                                             ; preds = %entry
  call void @"main.deferLoadNamedUnsafePointer$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferLoadNamedUnsafePointer$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferLoadNamedUnsafePointer$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %1, label %lpad

1:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  call void @main.storeParam(ptr %p, ptr undef)
  call void @"main.deferStoreParam$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

recover:                                          ; preds = %lpad
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret void

lpad:                                             ; preds = %entry
  call void @"main.deferStoreParam$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferStoreParam$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %3 = call i32 @main.indexArray(i32 %v, ptr undef)
  store i32 %3, ptr %1, align 4
  call void @"main.deferIndexArray$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

recover:                                          ; preds = %lpad
  %5 = load volatile i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %5

lpad:                                             ; preds = %entry
  call void @"main.deferIndexArray$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferIndexArray$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferIndexArray$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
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
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, i1 false, ptr undef) #8
  %1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #8
  %setjmp = call i32 asm "\0Amovs r0, #0\0Amov r2, pc\0Astr r2, [r1, #4]", "={r0},{r1},~{r1},~{r2},~{r3},~{r4},~{r5},~{r6},~{r7},~{r8},~{r9},~{r10},~{r11},~{r12},~{lr},~{q0},~{q1},~{q2},~{q3},~{q4},~{q5},~{q6},~{q7},~{q8},~{q9},~{q10},~{q11},~{q12},~{q13},~{q14},~{q15},~{cpsr},~{memory}"(ptr nonnull %deferframe.buf) #9
  %setjmp.result = icmp eq i32 %setjmp, 0
  br i1 %setjmp.result, label %2, label %lpad

2:                                                ; preds = %entry
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %defer.next = load ptr, ptr %deferPtr, align 4
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack1 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack1, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  %3 = call i32 @main.sliceArray(i32 %n, ptr undef)
  store i32 %3, ptr %1, align 4
  call void @"main.deferSliceArray$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  %4 = load i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %4

recover:                                          ; preds = %lpad
  %5 = load volatile i32, ptr %1, align 4
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  ret i32 %5

lpad:                                             ; preds = %entry
  call void @"main.deferSliceArray$rundefers"(ptr nonnull %deferframe.buf, ptr undef)
  br label %recover
}

; Function Attrs: nounwind
define internal void @"main.deferSliceArray$rundefers"(ptr %0, ptr %1) unnamed_addr #0 {
entry:
  %deferPtr = getelementptr inbounds nuw i8, ptr %0, i32 24
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %rundefers.callback0, %entry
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
  call void @"main.deferSliceArray$1"(ptr undef)
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  ret void
}

; Function Attrs: nounwind
define internal void @"main.deferSliceArray$1"(ptr %context) unnamed_addr #0 {
entry:
  call void @runtime.printlock(ptr undef) #8
  call void @runtime.printint32(i32 14, ptr undef) #8
  call void @runtime.printunlock(ptr undef) #8
  ret void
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
