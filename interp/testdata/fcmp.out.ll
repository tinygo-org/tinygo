target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@one = local_unnamed_addr global double 1.000000e+00
@two = local_unnamed_addr global double 2.000000e+00
@equal = local_unnamed_addr global i8 1
@notLess = local_unnamed_addr global i8 0

define void @runtime.initAll() local_unnamed_addr {
  call fastcc void @testNotLess()
  ret void
}

define internal fastcc void @testNotLess() unnamed_addr {
  %a = load double, ptr @one, align 8
  %b = load double, ptr @two, align 8
  %cmp = fcmp uge double %a, %b
  %result = zext i1 %cmp to i8
  store i8 %result, ptr @notLess, align 1
  ret void
}
