; ModuleID = 'volatile.go'
source_filename = "volatile.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

%runtime.deferFrame = type { ptr, ptr, [0 x ptr], ptr, i8, %runtime._interface, ptr }
%runtime._interface = type { ptr, ptr }

@tinygo_rewinding = external global i8
@tinygo_panic_rewinding = external global i8

declare void @runtime.trackPointer(ptr readonly captures(none), ptr, ptr) #0

; Function Attrs: nounwind
define internal void @"main.init$vars"(ptr %context) unnamed_addr #1 {
entry:
  ret void
}

; Function Attrs: nounwind
define hidden void @main.init(ptr %0) unnamed_addr #1 {
entry:
  call void @"main.init$vars"(ptr undef)
  ret void
}

; Function Attrs: nounwind
define hidden i8 @main.load8(ptr dereferenceable_or_null(1) %p, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  %1 = load volatile i8, ptr %p, align 1
  ret i8 %1

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret i8 undef
}

declare void @runtime.nilPanic(ptr) #2

; Function Attrs: nounwind
define hidden i32 @main.load32(ptr dereferenceable_or_null(4) %p, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  %1 = load volatile i32, ptr %p, align 4
  ret i32 %1

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret i32 undef
}

; Function Attrs: nounwind
define hidden void @main.store8(ptr dereferenceable_or_null(1) %p, i8 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  store volatile i8 %v, ptr %p, align 1
  ret void

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret void
}

; Function Attrs: nounwind
define hidden void @main.store32(ptr dereferenceable_or_null(4) %p, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  store volatile i32 %v, ptr %p, align 4
  ret void

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.regGet(ptr dereferenceable_or_null(8) %p, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %1 = load volatile i32, ptr %p, align 4
  ret i32 %1

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret i32 undef
}

; Function Attrs: nounwind
define hidden void @main.regSet(ptr dereferenceable_or_null(8) %p, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  store volatile i32 %v, ptr %p, align 4
  ret void

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret void
}

; Function Attrs: nounwind
define hidden void @main.regSetBits(ptr dereferenceable_or_null(8) %p, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %1 = load volatile i32, ptr %p, align 4
  %2 = or i32 %1, %v
  store volatile i32 %2, ptr %p, align 4
  ret void

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret void
}

; Function Attrs: nounwind
define hidden void @main.regClearBits(ptr dereferenceable_or_null(8) %p, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %1 = load volatile i32, ptr %p, align 4
  %2 = xor i32 %v, -1
  %3 = and i32 %1, %2
  store volatile i32 %3, ptr %p, align 4
  ret void

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret void
}

; Function Attrs: nounwind
define hidden i1 @main.regHasBits(ptr dereferenceable_or_null(8) %p, i8 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %1 = getelementptr inbounds nuw i8, ptr %p, i32 4
  %2 = load volatile i8, ptr %1, align 1
  %3 = and i8 %2, %v
  %4 = icmp ne i8 %3, 0
  ret i1 %4

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret i1 undef
}

; Function Attrs: nounwind
define hidden void @main.regReplaceBits(ptr dereferenceable_or_null(8) %p, i32 %v, i32 %mask, i8 %pos, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %1 = load volatile i32, ptr %p, align 4
  %shift.overflow = icmp ugt i8 %pos, 31
  %2 = zext nneg i8 %pos to i32
  %3 = shl i32 %mask, %2
  %shift.overflow1 = icmp ugt i8 %pos, 31
  %4 = zext nneg i8 %pos to i32
  %5 = shl i32 %v, %4
  %shift.result2 = select i1 %shift.overflow1, i32 0, i32 %5
  %6 = xor i32 %3, -1
  %7 = select i1 %shift.overflow, i32 -1, i32 %6
  %8 = and i32 %1, %7
  %9 = or i32 %8, %shift.result2
  store volatile i32 %9, ptr %p, align 4
  ret void

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret void
}

; Function Attrs: nounwind
define hidden void @main.regPointerSet(ptr dereferenceable_or_null(4) %r, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %r, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  store volatile i32 %v, ptr %r, align 4
  ret void

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret void
}

; Function Attrs: nounwind
define hidden { ptr, ptr } @main.regMethodValue(ptr dereferenceable_or_null(8) %p, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %1 = insertvalue { ptr, ptr } undef, ptr %p, 0
  %2 = insertvalue { ptr, ptr } %1, ptr @"(*runtime/volatile.Register32).Set$bound", 1
  call void @runtime.trackPointer(ptr nonnull %p, ptr nonnull %stackalloc, ptr undef) #8
  call void @runtime.trackPointer(ptr nonnull @"(*runtime/volatile.Register32).Set$bound", ptr nonnull %stackalloc, ptr undef) #8
  ret { ptr, ptr } %2

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret { ptr, ptr } undef
}

; Function Attrs: nounwind
define linkonce_odr hidden void @"(*runtime/volatile.Register32).Set$bound"(i32 %value, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr %context, ptr nonnull %stackalloc, ptr undef) #8
  %0 = icmp eq ptr %context, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  store volatile i32 %value, ptr %context, align 4
  ret void

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret void
}

; Function Attrs: nounwind
define hidden { ptr, ptr } @main.regPointerMethodValue(ptr dereferenceable_or_null(4) %r, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = insertvalue { ptr, ptr } undef, ptr %r, 0
  %1 = insertvalue { ptr, ptr } %0, ptr @"(*runtime/volatile.Register32).Set$bound", 1
  call void @runtime.trackPointer(ptr %r, ptr nonnull %stackalloc, ptr undef) #8
  call void @runtime.trackPointer(ptr nonnull @"(*runtime/volatile.Register32).Set$bound", ptr nonnull %stackalloc, ptr undef) #8
  ret { ptr, ptr } %1
}

; Function Attrs: nounwind
define hidden void @main.regCallMethodValue(ptr dereferenceable_or_null(8) %p, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = icmp eq ptr %p, null
  br i1 %0, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  call void @runtime.trackPointer(ptr nonnull %p, ptr nonnull %stackalloc, ptr undef) #8
  call void @runtime.trackPointer(ptr nonnull @"(*runtime/volatile.Register32).Set$bound", ptr nonnull %stackalloc, ptr undef) #8
  call void @"(*runtime/volatile.Register32).Set$bound"(i32 %v, ptr nonnull %p)
  ret void

gep.throw:                                        ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %gep.throw
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.load32Alias(ptr dereferenceable_or_null(4) %p, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %p, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  %1 = load volatile i32, ptr %p, align 4
  ret i32 %1

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret i32 undef
}

; Function Attrs: nounwind
define hidden i32 @main.regGetAlias(ptr dereferenceable_or_null(4) %r, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %r, null
  br i1 %0, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %entry
  %1 = load volatile i32, ptr %r, align 4
  ret i32 %1

deref.throw:                                      ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #8
  br label %unwind.return

unwind.return:                                    ; preds = %deref.throw
  ret i32 undef
}

; Function Attrs: nounwind
define hidden i32 @main.load32Unsafe(ptr %p, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr %p, ptr nonnull %stackalloc, ptr undef) #8
  %0 = load volatile i32, ptr %p, align 4
  ret i32 %0
}

; Function Attrs: nounwind
define hidden void @main.store32Unsafe(ptr %p, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr %p, ptr nonnull %stackalloc, ptr undef) #8
  store volatile i32 %v, ptr %p, align 4
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.regGetUnsafe(ptr %p, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr %p, ptr nonnull %stackalloc, ptr undef) #8
  %0 = load volatile i32, ptr %p, align 4
  ret i32 %0
}

; Function Attrs: nounwind
define hidden void @main.deferRegSet(ptr dereferenceable_or_null(8) %p, ptr %context) unnamed_addr #1 {
entry:
  %defer.alloca = alloca { i32, ptr, ptr, i32 }, align 8
  %stackalloc = alloca i8, align 1
  %deferframe.buf = alloca %runtime.deferFrame, align 8
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %1 = icmp eq ptr %p, null
  br i1 %1, label %gep.throw, label %gep.next

gep.next:                                         ; preds = %entry
  %defer.next = load ptr, ptr %deferPtr, align 4
  call void @runtime.trackPointer(ptr nonnull %defer.alloca, ptr nonnull %stackalloc, ptr undef) #8
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack22 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack22, align 4
  %defer.alloca.repack24 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 8
  store ptr %p, ptr %defer.alloca.repack24, align 4
  %defer.alloca.repack26 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 12
  store i32 0, ptr %defer.alloca.repack26, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  %unwind1 = call i1 @runtime.unwindPending(ptr undef) #8
  br i1 %unwind1, label %unwind.return, label %unwind.continue2

unwind.continue2:                                 ; preds = %rundefers.after
  ret void

rundefers.block:                                  ; preds = %gep.next
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %deref.next, %rundefers.block
  %2 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %2, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %2, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  call void @runtime.trackPointer(ptr %stack.next, ptr nonnull %stackalloc, ptr undef) #8
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %2, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %gep = getelementptr inbounds nuw i8, ptr %2, i32 8
  %param = load ptr, ptr %gep, align 4
  call void @runtime.trackPointer(ptr %param, ptr nonnull %stackalloc, ptr undef) #8
  %3 = icmp eq ptr %param, null
  br i1 %3, label %gep.throw, label %deref.next

deref.next:                                       ; preds = %rundefers.callback0
  %gep5 = getelementptr inbounds nuw i8, ptr %2, i32 12
  %param6 = load i32, ptr %gep5, align 4
  store volatile i32 %param6, ptr %param, align 4
  call void @runtime.clearUnwind(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end7
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  %unwind3 = call i1 @runtime.unwindPending(ptr undef) #8
  br i1 %unwind3, label %unwind.return, label %unwind.continue4

unwind.continue4:                                 ; preds = %recover
  ret void

lpad:                                             ; preds = %gep.throw
  call void @runtime.clearUnwind(ptr undef) #8
  br label %rundefers.loophead10

rundefers.loophead10:                             ; preds = %deref.next21, %lpad
  %4 = load ptr, ptr %deferPtr, align 4
  %stackIsNil11 = icmp eq ptr %4, null
  br i1 %stackIsNil11, label %rundefers.end7, label %rundefers.loop9

rundefers.loop9:                                  ; preds = %rundefers.loophead10
  %stack.next.gep12 = getelementptr inbounds nuw i8, ptr %4, i32 4
  %stack.next13 = load ptr, ptr %stack.next.gep12, align 4
  call void @runtime.trackPointer(ptr %stack.next13, ptr nonnull %stackalloc, ptr undef) #8
  store ptr %stack.next13, ptr %deferPtr, align 4
  %callback15 = load i32, ptr %4, align 4
  switch i32 %callback15, label %rundefers.default8 [
    i32 0, label %rundefers.callback016
  ]

rundefers.callback016:                            ; preds = %rundefers.loop9
  %gep17 = getelementptr inbounds nuw i8, ptr %4, i32 8
  %param18 = load ptr, ptr %gep17, align 4
  call void @runtime.trackPointer(ptr %param18, ptr nonnull %stackalloc, ptr undef) #8
  %5 = icmp eq ptr %param18, null
  br i1 %5, label %gep.throw, label %deref.next21

deref.next21:                                     ; preds = %rundefers.callback016
  %gep19 = getelementptr inbounds nuw i8, ptr %4, i32 12
  %param20 = load i32, ptr %gep19, align 4
  store volatile i32 %param20, ptr %param18, align 4
  call void @runtime.clearUnwind(ptr undef) #8
  br label %rundefers.loophead10

rundefers.default8:                               ; preds = %rundefers.loop9
  unreachable

rundefers.end7:                                   ; preds = %rundefers.loophead10
  br label %recover

gep.throw:                                        ; preds = %rundefers.callback016, %rundefers.callback0, %entry
  call void @main.deferRegSet.asyncifycatch.0(ptr undef)
  %unwind = call i1 @runtime.unwindPending(ptr undef) #8
  br i1 %unwind, label %lpad, label %unwind.continue

unwind.continue:                                  ; preds = %gep.throw
  br label %unwind.return

unwind.return:                                    ; preds = %recover, %rundefers.after, %unwind.continue
  ret void
}

; Function Attrs: nocallback nofree nosync nounwind willreturn
declare ptr @llvm.stacksave.p0() #3

declare void @runtime.setupDeferFrame(ptr dereferenceable_or_null(28), ptr, ptr) #0

; Function Attrs: noinline nounwind
define internal void @main.deferRegSet.asyncifycatch.0(ptr %0) #4 {
entry:
  %1 = call i32 @tinygo_getCurrentStackPointer() #8
  call void @runtime.nilPanic(ptr %0) #9
  %2 = call i1 @runtime.unwindPending(ptr undef) #8
  br i1 %2, label %unwind.stop, label %return

unwind.stop:                                      ; preds = %entry
  call void @runtime.asyncifyStopUnwindImport() #8
  call void @runtime.savePanicReplay(i32 ptrtoint (ptr @tinygo.asyncify.panicreplay.0 to i32), i32 ptrtoint (ptr @main.deferRegSet.asyncifycatch.0 to i32), ptr undef) #8
  %3 = inttoptr i32 %1 to ptr
  call void @tinygo_set_panic_rewind_stack_pointer(ptr %3, ptr undef) #8
  br label %return

return:                                           ; preds = %unwind.stop, %entry
  ret void
}

declare i32 @tinygo_getCurrentStackPointer() #5

declare i1 @runtime.unwindPending(ptr) #0

; Function Attrs: noinline nounwind
define internal void @tinygo.asyncify.panicreplay.0(i32 %0) #4 {
entry:
  %1 = call ptr @runtime.panicRewindData(ptr undef) #8
  %2 = call ptr @runtime.panicRewindStackPointer(ptr undef) #8
  %3 = inttoptr i32 %0 to ptr
  call void @tinygo_set_panic_rewind_stack_pointer(ptr %2, ptr undef) #8
  store i8 1, ptr @tinygo_rewinding, align 1
  store i8 1, ptr @tinygo_panic_rewinding, align 1
  call void @runtime.asyncifyStartRewindImport(ptr %1) #8
  call void %3(ptr undef) #8
  unreachable
}

declare ptr @runtime.panicRewindData(ptr) #0

declare ptr @runtime.panicRewindStackPointer(ptr) #0

declare void @tinygo_set_panic_rewind_stack_pointer(ptr, ptr) #0

declare void @runtime.asyncifyStartRewindImport(ptr captures(none)) #6

declare void @runtime.asyncifyStopUnwindImport() #7

declare void @runtime.savePanicReplay(i32, i32, ptr) #0

declare void @runtime.destroyDeferFrame(ptr dereferenceable_or_null(28), ptr) #0

declare void @runtime.clearUnwind(ptr) #0

; Function Attrs: nounwind
define hidden void @main.deferRegPointerSetBits(ptr dereferenceable_or_null(4) %r, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %defer.alloca = alloca { i32, ptr, ptr, i32 }, align 8
  %stackalloc = alloca i8, align 1
  %deferframe.buf = alloca %runtime.deferFrame, align 8
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  call void @runtime.trackPointer(ptr nonnull %defer.alloca, ptr nonnull %stackalloc, ptr undef) #8
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack20 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack20, align 4
  %defer.alloca.repack22 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 8
  store ptr %r, ptr %defer.alloca.repack22, align 4
  %defer.alloca.repack24 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 12
  store i32 %v, ptr %defer.alloca.repack24, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  %unwind = call i1 @runtime.unwindPending(ptr undef) #8
  br i1 %unwind, label %unwind.return, label %unwind.continue

unwind.continue:                                  ; preds = %rundefers.after
  ret void

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %deref.next, %rundefers.block
  %1 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %1, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %1, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  call void @runtime.trackPointer(ptr %stack.next, ptr nonnull %stackalloc, ptr undef) #8
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %1, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %gep = getelementptr inbounds nuw i8, ptr %1, i32 8
  %param = load ptr, ptr %gep, align 4
  call void @runtime.trackPointer(ptr %param, ptr nonnull %stackalloc, ptr undef) #8
  %2 = icmp eq ptr %param, null
  br i1 %2, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %rundefers.callback0
  %gep3 = getelementptr inbounds nuw i8, ptr %1, i32 12
  %param4 = load i32, ptr %gep3, align 4
  %3 = load volatile i32, ptr %param, align 4
  %4 = or i32 %3, %param4
  store volatile i32 %4, ptr %param, align 4
  call void @runtime.clearUnwind(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end5
  br i1 poison, label %unwind.return, label %unwind.continue2

unwind.continue2:                                 ; preds = %recover
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead8

rundefers.loophead8:                              ; preds = %deref.next19, %lpad
  br i1 poison, label %rundefers.end5, label %rundefers.loop7

rundefers.loop7:                                  ; preds = %rundefers.loophead8
  switch i32 poison, label %rundefers.default6 [
    i32 0, label %rundefers.callback014
  ]

rundefers.callback014:                            ; preds = %rundefers.loop7
  br i1 poison, label %deref.throw, label %deref.next19

deref.next19:                                     ; preds = %rundefers.callback014
  br label %rundefers.loophead8

rundefers.default6:                               ; preds = %rundefers.loop7
  unreachable

rundefers.end5:                                   ; preds = %rundefers.loophead8
  br label %recover

unwind.return:                                    ; preds = %deref.throw, %recover, %rundefers.after
  ret void

deref.throw:                                      ; preds = %rundefers.callback014, %rundefers.callback0
  call void @main.deferRegSet.asyncifycatch.0(ptr undef)
  br label %unwind.return
}

; Function Attrs: nounwind
define hidden void @main.deferStore32(ptr dereferenceable_or_null(4) %p, ptr %context) unnamed_addr #1 {
entry:
  %defer.alloca = alloca { i32, ptr, ptr, i32 }, align 8
  %stackalloc = alloca i8, align 1
  %deferframe.buf = alloca %runtime.deferFrame, align 8
  %deferPtr = getelementptr inbounds nuw i8, ptr %deferframe.buf, i32 24
  %0 = call ptr @llvm.stacksave.p0()
  call void @runtime.setupDeferFrame(ptr nonnull %deferframe.buf, ptr %0, ptr undef) #8
  %defer.next = load ptr, ptr %deferPtr, align 4
  call void @runtime.trackPointer(ptr nonnull %defer.alloca, ptr nonnull %stackalloc, ptr undef) #8
  store i32 0, ptr %defer.alloca, align 4
  %defer.alloca.repack20 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 4
  store ptr %defer.next, ptr %defer.alloca.repack20, align 4
  %defer.alloca.repack22 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 8
  store ptr %p, ptr %defer.alloca.repack22, align 4
  %defer.alloca.repack24 = getelementptr inbounds nuw i8, ptr %defer.alloca, i32 12
  store i32 1, ptr %defer.alloca.repack24, align 4
  store ptr %defer.alloca, ptr %deferPtr, align 4
  br label %rundefers.block

rundefers.after:                                  ; preds = %rundefers.end
  call void @runtime.destroyDeferFrame(ptr nonnull %deferframe.buf, ptr undef) #8
  %unwind = call i1 @runtime.unwindPending(ptr undef) #8
  br i1 %unwind, label %unwind.return, label %unwind.continue

unwind.continue:                                  ; preds = %rundefers.after
  ret void

rundefers.block:                                  ; preds = %entry
  br label %rundefers.loophead

rundefers.loophead:                               ; preds = %deref.next, %rundefers.block
  %1 = load ptr, ptr %deferPtr, align 4
  %stackIsNil = icmp eq ptr %1, null
  br i1 %stackIsNil, label %rundefers.end, label %rundefers.loop

rundefers.loop:                                   ; preds = %rundefers.loophead
  %stack.next.gep = getelementptr inbounds nuw i8, ptr %1, i32 4
  %stack.next = load ptr, ptr %stack.next.gep, align 4
  call void @runtime.trackPointer(ptr %stack.next, ptr nonnull %stackalloc, ptr undef) #8
  store ptr %stack.next, ptr %deferPtr, align 4
  %callback = load i32, ptr %1, align 4
  switch i32 %callback, label %rundefers.default [
    i32 0, label %rundefers.callback0
  ]

rundefers.callback0:                              ; preds = %rundefers.loop
  %gep = getelementptr inbounds nuw i8, ptr %1, i32 8
  %param = load ptr, ptr %gep, align 4
  call void @runtime.trackPointer(ptr %param, ptr nonnull %stackalloc, ptr undef) #8
  %2 = icmp eq ptr %param, null
  br i1 %2, label %deref.throw, label %deref.next

deref.next:                                       ; preds = %rundefers.callback0
  %gep3 = getelementptr inbounds nuw i8, ptr %1, i32 12
  %param4 = load i32, ptr %gep3, align 4
  store volatile i32 %param4, ptr %param, align 4
  call void @runtime.clearUnwind(ptr undef) #8
  br label %rundefers.loophead

rundefers.default:                                ; preds = %rundefers.loop
  unreachable

rundefers.end:                                    ; preds = %rundefers.loophead
  br label %rundefers.after

recover:                                          ; preds = %rundefers.end5
  br i1 poison, label %unwind.return, label %unwind.continue2

unwind.continue2:                                 ; preds = %recover
  ret void

lpad:                                             ; No predecessors!
  br label %rundefers.loophead8

rundefers.loophead8:                              ; preds = %deref.next19, %lpad
  br i1 poison, label %rundefers.end5, label %rundefers.loop7

rundefers.loop7:                                  ; preds = %rundefers.loophead8
  switch i32 poison, label %rundefers.default6 [
    i32 0, label %rundefers.callback014
  ]

rundefers.callback014:                            ; preds = %rundefers.loop7
  br i1 poison, label %deref.throw, label %deref.next19

deref.next19:                                     ; preds = %rundefers.callback014
  br label %rundefers.loophead8

rundefers.default6:                               ; preds = %rundefers.loop7
  unreachable

rundefers.end5:                                   ; preds = %rundefers.loophead8
  br label %recover

unwind.return:                                    ; preds = %deref.throw, %recover, %rundefers.after
  ret void

deref.throw:                                      ; preds = %rundefers.callback014, %rundefers.callback0
  call void @main.deferRegSet.asyncifycatch.0(ptr undef)
  br label %unwind.return
}

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "tinygo-noheap" }
attributes #3 = { nocallback nofree nosync nounwind willreturn }
attributes #4 = { noinline nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #5 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "wasm-import-name"="tinygo_getCurrentStackPointer" }
attributes #6 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "wasm-import-module"="asyncify" "wasm-import-name"="start_rewind" }
attributes #7 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "wasm-import-module"="asyncify" "wasm-import-name"="stop_unwind" }
attributes #8 = { nounwind }
attributes #9 = { noinline nounwind }
