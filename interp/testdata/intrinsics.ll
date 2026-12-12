target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

@uminResult = global i32 0
@sminResult = global i32 0
@umaxResult = global i32 0
@smaxResult = global i32 0
@lenResult = global i32 0
@capacityResult = global i32 0
@assumeInput = global i32 3
@assumeResult = global i32 0
@fshlI8RotResult = global i8 0
@fshlI8ConcatResult = global i8 0
@fshlI8ZeroResult = global i8 0
@fshlI8ModResult = global i8 0
@fshrI8ConcatResult = global i8 0
@fshrI8ZeroResult = global i8 0
@fshlI16Result = global i16 0
@fshrI16Result = global i16 0
@fshlI32RotResult = global i32 0
@fshrI32ConcatResult = global i32 0
@fshlI64RotResult = global i64 0
@fshrI64ModResult = global i64 0
@fshlUnknownResult = global i32 0
@fshlI1Result = global i1 false
@fshrI1Result = global i1 false
@fshlPtrOperandResult = global i64 0
@fshlPtrShiftResult = global i64 0
@ctlzPtrOperandResult = global i64 0
@uminPtrOperandResult = global i64 0
@umaxPtrOperandResult = global i64 0
@sminPtrOperandResult = global i64 0
@smaxPtrOperandResult = global i64 0
@ptrTarget = global i64 0
@wideInput = global [16 x i8] c"90\00\00\00\00\00\00\00\00\00\00\00\00\00\00"
@wideShift = global [16 x i8] c"\0D\00\00\00\00\00\00\00\00\00\00\00\00\00\00\00"
@fshlI128Result = global [16 x i8] zeroinitializer

define void @runtime.initAll() {
  call void @main.init()
  ret void
}

define internal void @main.init() {
  call void @testUMin()
  call void @testSMin()
  call void @testUMax()
  call void @testSMax()
  call void @testLen()
  call void @testAssume()
  call void @testFshlI8Rot()
  call void @testFshlI8Concat()
  call void @testFshlI8Zero()
  call void @testFshlI8Mod()
  call void @testFshrI8Concat()
  call void @testFshrI8Zero()
  call void @testFshlI16()
  call void @testFshrI16()
  call void @testFshlI32Rot()
  call void @testFshrI32Concat()
  call void @testFshlI64Rot()
  call void @testFshrI64Mod()
  call void @testFshlUnknown()
  call void @testFshlI1()
  call void @testFshrI1()
  call void @testFshlPtrOperand()
  call void @testFshlPtrShift()
  call void @testFshlI128()
  call void @testCtlzPtrOperand()
  call void @testUMinPtrOperand()
  call void @testUMaxPtrOperand()
  call void @testSMinPtrOperand()
  call void @testSMaxPtrOperand()
  ret void
}

define internal void @testUMin() {
  %umin = call i32 @llvm.umin.i32(i32 12, i32 -1)
  store i32 %umin, ptr @uminResult
  ret void
}

declare i32 @llvm.umin.i32(i32, i32)

define internal void @testSMin() {
  %smin = call i32 @llvm.smin.i32(i32 12, i32 -1)
  store i32 %smin, ptr @sminResult
  ret void
}

declare i32 @llvm.smin.i32(i32, i32)

define internal void @testUMax() {
  %umax = call i32 @llvm.umax.i32(i32 12, i32 -1)
  store i32 %umax, ptr @umaxResult
  ret void
}

declare i32 @llvm.umax.i32(i32, i32)

define internal void @testSMax() {
  %smax = call i32 @llvm.smax.i32(i32 12, i32 -1)
  store i32 %smax, ptr @smaxResult
  ret void
}

declare i32 @llvm.smax.i32(i32, i32)

define internal i32 @len32(i32 %value) {
  %zeros = call i32 @llvm.ctlz.i32(i32 %value, i1 false)
  %length = sub i32 32, %zeros
  ret i32 %length
}

define internal void @testLen() {
  %length = call i32 @len32(i32 2)
  store i32 %length, ptr @lenResult
  %capacity = shl i32 1, %length
  store i32 %capacity, ptr @capacityResult
  ret void
}

declare i32 @llvm.ctlz.i32(i32, i1 immarg)

define internal void @testAssume() {
  %value = load i32, ptr @assumeInput
  %inRange = icmp ult i32 %value, 16
  call void @llvm.assume(i1 %inRange)
  store i32 %value, ptr @assumeResult
  ret void
}

declare void @llvm.assume(i1 noundef)

define internal void @testFshlI8Rot() {
  %r = call i8 @llvm.fshl.i8(i8 -127, i8 -127, i8 1)
  store i8 %r, ptr @fshlI8RotResult
  ret void
}

define internal void @testFshlI8Concat() {
  %r = call i8 @llvm.fshl.i8(i8 18, i8 52, i8 4)
  store i8 %r, ptr @fshlI8ConcatResult
  ret void
}

define internal void @testFshlI8Zero() {
  %r = call i8 @llvm.fshl.i8(i8 18, i8 52, i8 0)
  store i8 %r, ptr @fshlI8ZeroResult
  ret void
}

define internal void @testFshlI8Mod() {
  %r = call i8 @llvm.fshl.i8(i8 18, i8 52, i8 12)
  store i8 %r, ptr @fshlI8ModResult
  ret void
}

define internal void @testFshrI8Concat() {
  %r = call i8 @llvm.fshr.i8(i8 18, i8 52, i8 4)
  store i8 %r, ptr @fshrI8ConcatResult
  ret void
}

define internal void @testFshrI8Zero() {
  %r = call i8 @llvm.fshr.i8(i8 18, i8 52, i8 0)
  store i8 %r, ptr @fshrI8ZeroResult
  ret void
}

define internal void @testFshlI16() {
  %r = call i16 @llvm.fshl.i16(i16 4660, i16 22136, i16 4)
  store i16 %r, ptr @fshlI16Result
  ret void
}

define internal void @testFshrI16() {
  %r = call i16 @llvm.fshr.i16(i16 4660, i16 22136, i16 4)
  store i16 %r, ptr @fshrI16Result
  ret void
}

define internal void @testFshlI32Rot() {
  %r = call i32 @llvm.fshl.i32(i32 305419896, i32 305419896, i32 13)
  store i32 %r, ptr @fshlI32RotResult
  ret void
}

define internal void @testFshrI32Concat() {
  %r = call i32 @llvm.fshr.i32(i32 305419896, i32 -1698898192, i32 8)
  store i32 %r, ptr @fshrI32ConcatResult
  ret void
}

define internal void @testFshlI64Rot() {
  %r = call i64 @llvm.fshl.i64(i64 81985529216486895, i64 81985529216486895, i64 13)
  store i64 %r, ptr @fshlI64RotResult
  ret void
}

define internal void @testFshrI64Mod() {
  %r = call i64 @llvm.fshr.i64(i64 81985529216486895, i64 -81985529216486896, i64 72)
  store i64 %r, ptr @fshrI64ModResult
  ret void
}

define internal void @testFshlUnknown() {
  %input = call i32 @unknown()
  %r = call i32 @llvm.fshl.i32(i32 %input, i32 1, i32 5)
  store i32 %r, ptr @fshlUnknownResult
  ret void
}

declare i32 @unknown()

define internal void @testFshlI1() {
  %r = call i1 @llvm.fshl.i1(i1 true, i1 false, i1 false)
  store i1 %r, ptr @fshlI1Result
  ret void
}

define internal void @testFshrI1() {
  %r = call i1 @llvm.fshr.i1(i1 true, i1 false, i1 false)
  store i1 %r, ptr @fshrI1Result
  ret void
}

define internal void @testFshlPtrOperand() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.fshl.i64(i64 %ptrint, i64 %ptrint, i64 13)
  store i64 %r, ptr @fshlPtrOperandResult
  ret void
}

define internal void @testFshlPtrShift() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.fshl.i64(i64 1, i64 2, i64 %ptrint)
  store i64 %r, ptr @fshlPtrShiftResult
  ret void
}

define internal void @testFshlI128() {
  %wide = load i128, ptr @wideInput
  %shift = load i128, ptr @wideShift
  %r = call i128 @llvm.fshl.i128(i128 %wide, i128 %wide, i128 %shift)
  store i128 %r, ptr @fshlI128Result
  ret void
}

declare i1 @llvm.fshl.i1(i1, i1, i1)

declare i8 @llvm.fshl.i8(i8, i8, i8)

declare i16 @llvm.fshl.i16(i16, i16, i16)

declare i32 @llvm.fshl.i32(i32, i32, i32)

declare i64 @llvm.fshl.i64(i64, i64, i64)

declare i128 @llvm.fshl.i128(i128, i128, i128)

declare i1 @llvm.fshr.i1(i1, i1, i1)

declare i8 @llvm.fshr.i8(i8, i8, i8)

declare i16 @llvm.fshr.i16(i16, i16, i16)

declare i32 @llvm.fshr.i32(i32, i32, i32)

declare i64 @llvm.fshr.i64(i64, i64, i64)

define internal void @testCtlzPtrOperand() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.ctlz.i64(i64 %ptrint, i1 false)
  store i64 %r, ptr @ctlzPtrOperandResult
  ret void
}

define internal void @testUMinPtrOperand() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.umin.i64(i64 %ptrint, i64 1)
  store i64 %r, ptr @uminPtrOperandResult
  ret void
}

define internal void @testUMaxPtrOperand() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.umax.i64(i64 %ptrint, i64 1)
  store i64 %r, ptr @umaxPtrOperandResult
  ret void
}

define internal void @testSMinPtrOperand() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.smin.i64(i64 %ptrint, i64 1)
  store i64 %r, ptr @sminPtrOperandResult
  ret void
}

define internal void @testSMaxPtrOperand() {
  %ptrint = ptrtoint ptr @ptrTarget to i64
  %r = call i64 @llvm.smax.i64(i64 %ptrint, i64 1)
  store i64 %r, ptr @smaxPtrOperandResult
  ret void
}

declare i64 @llvm.ctlz.i64(i64, i1 immarg)

declare i64 @llvm.umin.i64(i64, i64)

declare i64 @llvm.umax.i64(i64, i64)

declare i64 @llvm.smin.i64(i64, i64)

declare i64 @llvm.smax.i64(i64, i64)
