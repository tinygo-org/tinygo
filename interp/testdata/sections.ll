target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@main.d2 = internal global [4 x i8] zeroinitializer, section ".d2_bss"
@main.retained = internal global [4 x i8] zeroinitializer, section ".retained"
@main.data = internal global [4 x i8] zeroinitializer, section ".data.main"
@main.bss = internal global [4 x i8] zeroinitializer, section ".bss.main"

declare void @externalUse(ptr) unnamed_addr

define void @runtime.initAll() unnamed_addr {
entry:
  call void @main.init()
  ret void
}

define void @main() unnamed_addr {
entry:
  call void @externalUse(ptr @main.d2)
  call void @externalUse(ptr @main.retained)
  call void @externalUse(ptr @main.data)
  call void @externalUse(ptr @main.bss)
  ret void
}

; Globals in special sections are not loaded with the program, so their stores
; must stay for runtime. The standard data sections are set at compile time.
define internal void @main.init() unnamed_addr {
entry:
  store i8 1, ptr @main.d2
  store i8 2, ptr @main.retained
  store i8 3, ptr @main.data
  store i8 4, ptr @main.bss
  ret void
}
