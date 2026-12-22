target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv6m-unknown-unknown-eabi"

@main.v = internal global i32 0
@main.w = internal global i32 0

declare void @externalCall()

define void @main.init() {
  call void @"main.init$vars"()
  call void @"main.init#1"()
  call void @"main.init#2"()
  call void @"main.init#3"()
  ret void
}

define internal void @"main.init$vars"() {
  store i32 3, ptr @main.v
  call void @main.exported()
  call void @main.usedByMain()
  ret void
}

define internal void @"main.init#1"() {
  call void @"main.init#1$1"()
  ret void
}

define internal void @"main.init#1$1"() {
  store i32 4, ptr @main.w
  ret void
}

define internal void @"main.init#2"() {
  call void @externalCall()
  ret void
}

; This function is called at run time because interp cannot evaluate it.
define internal void @"main.init#3"() {
  store i32 5, ptr @main.w
  unreachable
}

define hidden void @main.exported() {
  ret void
}

define internal void @main.usedByMain() {
  ret void
}

define void @main.main() {
  call void @main.usedByMain()
  ret void
}
