target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

declare noalias nonnull ptr @runtime.alloc(i32, ptr)

declare void @read(ptr captures(none))

define void @loopPhi(i32 %n) {
entry:
  %alloc.buffer = alloca [32 x i8], align 4
  %alloc.fits = icmp ule i32 %n, 32
  br i1 %alloc.fits, label %alloc.small, label %alloc.heap

loop:                                             ; preds = %body, %alloc.cont
  %0 = phi ptr [ %alloc.ptr, %alloc.cont ], [ %next, %body ]
  %1 = phi i32 [ 0, %alloc.cont ], [ %i.next, %body ]
  %more = icmp ult i32 %1, %n
  br i1 %more, label %body, label %done

body:                                             ; preds = %loop
  call void @read(ptr %0)
  %next = getelementptr i8, ptr %0, i32 1
  %i.next = add i32 %1, 1
  br label %loop

done:                                             ; preds = %loop
  call void @llvm.lifetime.end.p0(ptr %alloc.buffer)
  ret void

alloc.small:                                      ; preds = %entry
  call void @llvm.lifetime.start.p0(ptr %alloc.buffer)
  store [32 x i8] zeroinitializer, ptr %alloc.buffer, align 4
  br label %alloc.cont

alloc.heap:                                       ; preds = %entry
  %2 = call align 1 ptr @runtime.alloc(i32 %n, ptr null)
  br label %alloc.cont

alloc.cont:                                       ; preds = %alloc.small, %alloc.heap
  %alloc.ptr = phi ptr [ %alloc.buffer, %alloc.small ], [ %2, %alloc.heap ]
  br label %loop
}

define i8 @rawResult(i32 %n) {
entry:
  %alloc.buffer = alloca [32 x i8], align 4
  %slot = alloca i32, align 4
  %alloc.fits = icmp ule i32 %n, 32
  br i1 %alloc.fits, label %alloc.small, label %alloc.heap

alloc.small:                                      ; preds = %entry
  store [32 x i8] zeroinitializer, ptr %alloc.buffer, align 4
  br label %alloc.cont

alloc.heap:                                       ; preds = %entry
  %0 = call align 1 ptr @runtime.alloc(i32 %n, ptr null)
  br label %alloc.cont

alloc.cont:                                       ; preds = %alloc.small, %alloc.heap
  %alloc.ptr = phi ptr [ %alloc.buffer, %alloc.small ], [ %0, %alloc.heap ]
  %1 = call { i32, i32 } @asInteger(ptr %alloc.ptr)
  %2 = extractvalue { i32, i32 } %1, 0
  store i32 %2, ptr %slot, align 4
  %3 = load ptr, ptr %slot, align 4
  %4 = load i8, ptr %3, align 1
  ret i8 %4
}

define internal { i32, i32 } @asInteger(ptr %ptr) {
entry:
  %slot = alloca ptr, align 4
  store ptr %ptr, ptr %slot, align 4
  %int = load i32, ptr %slot, align 4
  %pair = insertvalue { i32, i32 } zeroinitializer, i32 %int, 0
  ret { i32, i32 } %pair
}

declare { ptr, i32 } @runtime.stringFromBytes(ptr, i32, i32, ptr)

declare void @change(ptr captures(none))

define void @stringCopy(ptr %bytes, i32 %n) {
entry:
  %str = call { ptr, i32 } @runtime.stringFromBytes(ptr %bytes, i32 %n, i32 %n, ptr null)
  %ptr = extractvalue { ptr, i32 } %str, 0
  call void @change(ptr %bytes)
  call void @read(ptr %ptr)
  ret void
}

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.start.p0(ptr captures(none)) #0

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.end.p0(ptr captures(none)) #0

attributes #0 = { nocallback nofree nosync nounwind willreturn memory(argmem: readwrite) }
