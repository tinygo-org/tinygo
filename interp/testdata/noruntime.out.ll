target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@folded.x = local_unnamed_addr global i32 1
@partial.x = local_unnamed_addr global i32 0
@partial.y = local_unnamed_addr global i32 0
@nested.x = local_unnamed_addr global i32 0

declare i32 @external() local_unnamed_addr

define void @runtime.initAll() local_unnamed_addr {
  call fastcc void @partial.init(ptr undef)
  call fastcc void @nested.init(ptr undef)
  ret void
}

define internal fastcc void @partial.init(ptr %context) unnamed_addr #0 {
  store i32 2, ptr @partial.x, align 4
  %y = call i32 @external()
  store i32 %y, ptr @partial.y, align 4
  ret void
}

define internal fastcc void @nested.init(ptr %context) unnamed_addr #0 {
  store i32 3, ptr @nested.x, align 4
  call fastcc void @nested.helper()
  ret void
}

define internal fastcc void @nested.helper() unnamed_addr {
  %y = call i32 @external()
  ret void
}

attributes #0 = { "tinygo-noruntime" }
