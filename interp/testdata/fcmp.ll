target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@one = global double 1.0
@two = global double 2.0
@equal = global i8 0
@notLess = global i8 0

define void @runtime.initAll() {
  call void @main.init()
  ret void
}

define internal void @main.init() {
  call void @testEqual()
  call void @testNotLess()
  ret void
}

define internal void @testEqual() {
  %a = load double, ptr @one
  %cmp = fcmp oeq double %a, 1.0
  %result = zext i1 %cmp to i8
  store i8 %result, ptr @equal
  ret void
}

; interp does not evaluate fcmp uge, so this function runs at runtime.
define internal void @testNotLess() {
  %a = load double, ptr @one
  %b = load double, ptr @two
  %cmp = fcmp uge double %a, %b
  %result = zext i1 %cmp to i8
  store i8 %result, ptr @notLess
  ret void
}
