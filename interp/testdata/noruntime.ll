target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@folded.x = global i32 0
@partial.x = global i32 0
@partial.y = global i32 0
@nested.x = global i32 0

declare i32 @external()

define void @runtime.initAll() {
  call void @folded.init(ptr undef)
  call void @partial.init(ptr undef)
  call void @nested.init(ptr undef)
  ret void
}

; Interp evaluates this function completely.
define internal void @folded.init(ptr %context) #0 {
  store i32 1, ptr @folded.x
  ret void
}

define internal void @partial.init(ptr %context) {
  call void @partial.calc()
  ret void
}

; The call to @external must run at run time, so interp keeps the call to this
; function.
define internal void @partial.calc() #0 {
  store i32 2, ptr @partial.x
  %y = call i32 @external()
  store i32 %y, ptr @partial.y
  ret void
}

define internal void @nested.init(ptr %context) {
  call void @nested.calc()
  ret void
}

; The same, but the call to @external is in a function that this function calls.
define internal void @nested.calc() #0 {
  store i32 3, ptr @nested.x
  call void @nested.helper()
  ret void
}

define internal void @nested.helper() {
  %y = call i32 @external()
  ret void
}

attributes #0 = { "tinygo-noruntime" }
