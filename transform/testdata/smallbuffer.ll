target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

declare noalias nonnull ptr @runtime.alloc(i32, ptr)

declare void @read(ptr captures(none))

; The buffer is live until the loop is done.
define void @loopPhi(i32 %n) {
entry:
  %buf = call align 1 ptr @runtime.alloc(i32 %n, ptr null)
  br label %loop

loop:
  %ptr = phi ptr [ %buf, %entry ], [ %next, %body ]
  %i = phi i32 [ 0, %entry ], [ %i.next, %body ]
  %more = icmp ult i32 %i, %n
  br i1 %more, label %body, label %done

body:
  call void @read(ptr %ptr)
  %next = getelementptr i8, ptr %ptr, i32 1
  %i.next = add i32 %i, 1
  br label %loop

done:
  ret void
}

; The pointer is returned as an integer, so the buffer gets no lifetime markers.
define i8 @rawResult(i32 %n) {
entry:
  %slot = alloca i32
  %buf = call align 1 ptr @runtime.alloc(i32 %n, ptr null)
  %pair = call { i32, i32 } @asInteger(ptr %buf)
  %int = extractvalue { i32, i32 } %pair, 0
  store i32 %int, ptr %slot
  %ptr = load ptr, ptr %slot
  %value = load i8, ptr %ptr
  ret i8 %value
}

define internal { i32, i32 } @asInteger(ptr %ptr) {
entry:
  %slot = alloca ptr
  store ptr %ptr, ptr %slot
  %int = load i32, ptr %slot
  %pair = insertvalue { i32, i32 } zeroinitializer, i32 %int, 0
  ret { i32, i32 } %pair
}

declare { ptr, i32 } @runtime.stringFromBytes(ptr, i32, i32, ptr)

declare void @change(ptr captures(none))

; The bytes change while the string is used, so the string needs a copy.
define void @stringCopy(ptr %bytes, i32 %n) {
entry:
  %str = call { ptr, i32 } @runtime.stringFromBytes(ptr %bytes, i32 %n, i32 %n, ptr null)
  %ptr = extractvalue { ptr, i32 } %str, 0
  call void @change(ptr %bytes)
  call void @read(ptr %ptr)
  ret void
}
