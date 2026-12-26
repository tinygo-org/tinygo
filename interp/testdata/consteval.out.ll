target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@intToPtrResult = local_unnamed_addr global i8 2
@ptrToIntResult = local_unnamed_addr global i8 2
@pointerTagResult = local_unnamed_addr global i64 2
@unalignedPointerTagResult = local_unnamed_addr global i64 0
@functionTagResult = local_unnamed_addr global i64 0
@alignedFunctionTagResult = local_unnamed_addr global i64 0
@someArray = internal global { i16, i8, i8 } zeroinitializer, align 4
@someBytes = internal global [4 x i8] zeroinitializer, align 1
@someArrayPointer = local_unnamed_addr global ptr getelementptr inbounds nuw (i8, ptr @someArray, i64 2)

define void @runtime.initAll() local_unnamed_addr {
  call fastcc void @testUnalignedPointerTag()
  call fastcc void @testFunctionTag()
  call fastcc void @testAlignedFunctionTag()
  ret void
}

define internal fastcc void @testUnalignedPointerTag() unnamed_addr {
  %val = and i64 ptrtoint (ptr getelementptr inbounds (i8, ptr @someBytes, i32 1) to i64), 3
  store i64 %val, ptr @unalignedPointerTagResult, align 8
  ret void
}

define void @someFunction() {
entry:
  ret void
}

define void @alignedFunction() align 4 {
entry:
  ret void
}

define internal fastcc void @testFunctionTag() unnamed_addr {
  %val = and i64 ptrtoint (ptr @someFunction to i64), 1
  store i64 %val, ptr @functionTagResult, align 8
  ret void
}

define internal fastcc void @testAlignedFunctionTag() unnamed_addr {
  %val = and i64 ptrtoint (ptr @alignedFunction to i64), 1
  store i64 %val, ptr @alignedFunctionTagResult, align 8
  ret void
}
