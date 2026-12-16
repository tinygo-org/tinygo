; ModuleID = 'func.go'
source_filename = "func.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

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
  call void @"main.init$funcs"(ptr undef)
  ret void
}

; Function Attrs: nounwind
define internal void @"main.init$funcs"(ptr %0) unnamed_addr #1 {
entry:
  call void @"main.init#1"(ptr undef)
  ret void
}

; Function Attrs: nounwind
define internal void @"main.init#1"(ptr %context) unnamed_addr #1 {
entry:
  call void @main.bar(ptr undef)
  ret void
}

; Function Attrs: nounwind
define hidden void @main.foo(ptr %callback.context, ptr %callback.funcptr, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp eq ptr %callback.funcptr, null
  br i1 %0, label %fpcall.throw, label %fpcall.next

fpcall.next:                                      ; preds = %entry
  call void %callback.funcptr(i32 3, ptr %callback.context) #3
  ret void

fpcall.throw:                                     ; preds = %entry
  call void @runtime.nilPanic(ptr undef) #3
  br label %unwind.return

unwind.return:                                    ; preds = %fpcall.throw
  ret void
}

declare void @runtime.nilPanic(ptr) #2

; Function Attrs: nounwind
define hidden void @main.bar(ptr %context) unnamed_addr #1 {
entry:
  call void @main.foo(ptr null, ptr nonnull @main.someFunc, ptr undef)
  ret void
}

; Function Attrs: nounwind
define hidden void @main.someFunc(i32 %arg0, ptr %context) unnamed_addr #1 {
entry:
  ret void
}

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "tinygo-noheap" }
attributes #3 = { nounwind }
