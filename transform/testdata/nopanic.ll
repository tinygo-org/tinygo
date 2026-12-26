target datalayout = "e-m:e-p:32:32-i64:64-n32:64-S128"
target triple = "wasm32-unknown-unknown-wasm"

declare ptr @runtime.alloc(i32, ptr)
declare void @runtime.free(ptr)
declare void @runtime.nilPanic()
declare void @runtime.lookupPanic(ptr)
declare void @"runtime.lookupPanic$nopanic"(ptr)

define i32 @main.proven(ptr %data, i32 range(i32 0, 536870912) %len) {
entry:
  br label %loop

loop:
  %i = phi i32 [ 0, %entry ], [ %next, %body ]
  %sum = phi i32 [ 0, %entry ], [ %total, %body ]
  %more = icmp slt i32 %i, %len
  br i1 %more, label %check, label %done

check:
  %oob = icmp uge i32 %i, %len
  br i1 %oob, label %throw, label %body

body:
  %ptr = getelementptr inbounds i32, ptr %data, i32 %i
  %value = load i32, ptr %ptr
  %total = add i32 %sum, %value
  %next = add i32 %i, 1
  br label %loop

done:
  ret i32 %sum

throw:
  call void @"runtime.lookupPanic$nopanic"(ptr undef)
  unreachable
}

define i32 @main.unproven(ptr %data, i32 range(i32 0, 536870912) %len, i32 %i) {
entry:
  %oob = icmp uge i32 %i, %len
  br i1 %oob, label %throw, label %next

next:
  %ptr = getelementptr inbounds i32, ptr %data, i32 %i
  %value = load i32, ptr %ptr
  ret i32 %value

throw:
  call void @"runtime.lookupPanic$nopanic"(ptr undef)
  unreachable
}
