target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@uminResult = local_unnamed_addr global i32 12
@sminResult = local_unnamed_addr global i32 -1
@umaxResult = local_unnamed_addr global i32 -1
@smaxResult = local_unnamed_addr global i32 12
@lenResult = local_unnamed_addr global i32 2
@capacityResult = local_unnamed_addr global i32 4
@assumeInput = local_unnamed_addr global i32 3
@assumeResult = local_unnamed_addr global i32 3
@fshlI8RotResult = local_unnamed_addr global i8 3
@fshlI8ConcatResult = local_unnamed_addr global i8 35
@fshlI8ZeroResult = local_unnamed_addr global i8 18
@fshlI8ModResult = local_unnamed_addr global i8 35
@fshrI8ConcatResult = local_unnamed_addr global i8 35
@fshrI8ZeroResult = local_unnamed_addr global i8 52
@fshlI16Result = local_unnamed_addr global i16 9029
@fshrI16Result = local_unnamed_addr global i16 17767
@fshlI32RotResult = local_unnamed_addr global i32 -1966144954
@fshrI32ConcatResult = local_unnamed_addr global i32 2023406814
@fshlI64RotResult = local_unnamed_addr global i64 7542668687916785700
@fshrI64ModResult = local_unnamed_addr global i64 -1153241760580348878
@fshlUnknownResult = local_unnamed_addr global i32 0
@fshlI1Result = local_unnamed_addr global i1 false
@fshrI1Result = local_unnamed_addr global i1 false
@fshlPtrOperandResult = local_unnamed_addr global i64 0
@fshlPtrShiftResult = local_unnamed_addr global i64 0
@ptrTarget = global i64 0
@wideInput = local_unnamed_addr global [16 x i8] c"90\00\00\00\00\00\00\00\00\00\00\00\00\00\00"
@wideShift = local_unnamed_addr global [16 x i8] c"\0D\00\00\00\00\00\00\00\00\00\00\00\00\00\00\00"
@fshlI128Result = local_unnamed_addr global [16 x i8] zeroinitializer

define void @runtime.initAll() local_unnamed_addr {
  %input = call i32 @unknown()
  %r = call i32 @llvm.fshl.i32(i32 %input, i32 1, i32 5)
  store i32 %r, ptr @fshlUnknownResult, align 4
  %r1 = call i1 @llvm.fshl.i1(i1 true, i1 false, i1 false)
  store i1 %r1, ptr @fshlI1Result, align 1
  %r2 = call i1 @llvm.fshr.i1(i1 true, i1 false, i1 false)
  store i1 %r2, ptr @fshrI1Result, align 1
  %r3 = call i64 @llvm.fshl.i64(i64 ptrtoint (ptr @ptrTarget to i64), i64 ptrtoint (ptr @ptrTarget to i64), i64 13)
  store i64 %r3, ptr @fshlPtrOperandResult, align 8
  %r4 = call i64 @llvm.fshl.i64(i64 1, i64 2, i64 ptrtoint (ptr @ptrTarget to i64))
  store i64 %r4, ptr @fshlPtrShiftResult, align 8
  call fastcc void @testFshlI128()
  ret void
}

declare i32 @unknown() local_unnamed_addr

define internal fastcc void @testFshlI128() unnamed_addr {
  %wide = load i128, ptr @wideInput, align 8
  %shift = load i128, ptr @wideShift, align 8
  %r = call i128 @llvm.fshl.i128(i128 %wide, i128 %wide, i128 %shift)
  store i128 %r, ptr @fshlI128Result, align 8
  ret void
}

declare i1 @llvm.fshl.i1(i1, i1, i1) #0

declare i32 @llvm.fshl.i32(i32, i32, i32) #0

declare i64 @llvm.fshl.i64(i64, i64, i64) #0

declare i128 @llvm.fshl.i128(i128, i128, i128) #0

declare i1 @llvm.fshr.i1(i1, i1, i1) #0

attributes #0 = { nocallback nofree nounwind speculatable willreturn memory(none) }
