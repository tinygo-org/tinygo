target datalayout = "e-m:e-i64:64-i128:128-n32:64-S128"
target triple = "x86_64--linux"

@mul.hi = global i64 0
@mul.lo = global i64 0
@sext.r = global i64 0
@shift.r = global i64 0
@bits.hi = global i64 0
@bits.lo = global i64 0
@cmp.ult = global i8 0
@cmp.slt = global i8 0
@mem.v = global i128 0
@ovf.add64 = global i64 0
@ovf.add64c = global i8 0
@ovf.sub64 = global i64 0
@ovf.sub64c = global i8 0
@ovf.add8 = global i8 0
@ovf.add8c = global i8 0
@ovf.add128c = global i8 0
@ovf.nosub = global i64 0
@ovf.nosubc = global i8 1
@noruntime.hi = global i64 0
@wide.r = global i64 0

define void @runtime.initAll() {
  call void @mul.init(ptr undef)
  call void @sext.init(ptr undef)
  call void @shift.init(ptr undef)
  call void @bits.init(ptr undef)
  call void @cmp.init(ptr undef)
  call void @mem.init(ptr undef)
  call void @ovf.init(ptr undef)
  call void @noruntime.init(ptr undef)
  call void @wide.init(ptr undef)
  ret void
}

; The pattern of bits.Mul64(-1, -1).
define internal void @mul.init(ptr %context) {
  %x = zext i64 -1 to i128
  %p = mul i128 %x, %x
  %s = lshr i128 %p, 64
  %hi = trunc i128 %s to i64
  %lo = trunc i128 %p to i64
  store i64 %hi, ptr @mul.hi
  store i64 %lo, ptr @mul.lo
  ret void
}

define internal void @sext.init(ptr %context) {
  %x = sext i64 -3 to i128
  %y = ashr i128 %x, 1
  %r = trunc i128 %y to i64
  store i64 %r, ptr @sext.r
  ret void
}

define internal void @shift.init(ptr %context) {
  %x = zext i64 1 to i128
  %y = shl i128 %x, 100
  %z = lshr i128 %y, 70
  %r = trunc i128 %z to i64
  store i64 %r, ptr @shift.r
  ret void
}

define internal void @bits.init(ptr %context) {
  %a = sub i128 0, 1
  %b = xor i128 %a, 18446744073709551615
  %c = lshr i128 %b, 64
  %hi = trunc i128 %c to i64
  %d = or i128 %b, 5
  %lo = trunc i128 %d to i64
  store i64 %hi, ptr @bits.hi
  store i64 %lo, ptr @bits.lo
  ret void
}

define internal void @cmp.init(ptr %context) {
  %ult = icmp ult i128 18446744073709551616, 5
  %slt = icmp slt i128 -1, 0
  %u = zext i1 %ult to i8
  %s = zext i1 %slt to i8
  store i8 %u, ptr @cmp.ult
  store i8 %s, ptr @cmp.slt
  ret void
}

define internal void @mem.init(ptr %context) {
  store i128 18446744073709551623, ptr @mem.v
  %v = load i128, ptr @mem.v
  %w = add i128 %v, 1
  store i128 %w, ptr @mem.v
  ret void
}

define internal void @ovf.init(ptr %context) {
  %a = call { i64, i1 } @llvm.uadd.with.overflow.i64(i64 -1, i64 2)
  %a0 = extractvalue { i64, i1 } %a, 0
  %a1 = extractvalue { i64, i1 } %a, 1
  %a1z = zext i1 %a1 to i8
  store i64 %a0, ptr @ovf.add64
  store i8 %a1z, ptr @ovf.add64c
  %s = call { i64, i1 } @llvm.usub.with.overflow.i64(i64 1, i64 2)
  %s0 = extractvalue { i64, i1 } %s, 0
  %s1 = extractvalue { i64, i1 } %s, 1
  %s1z = zext i1 %s1 to i8
  store i64 %s0, ptr @ovf.sub64
  store i8 %s1z, ptr @ovf.sub64c
  %b = call { i8, i1 } @llvm.uadd.with.overflow.i8(i8 200, i8 100)
  %b0 = extractvalue { i8, i1 } %b, 0
  %b1 = extractvalue { i8, i1 } %b, 1
  %b1z = zext i1 %b1 to i8
  store i8 %b0, ptr @ovf.add8
  store i8 %b1z, ptr @ovf.add8c
  %c = call { i128, i1 } @llvm.uadd.with.overflow.i128(i128 -1, i128 1)
  %c1 = extractvalue { i128, i1 } %c, 1
  %c1z = zext i1 %c1 to i8
  store i8 %c1z, ptr @ovf.add128c
  %n = call { i64, i1 } @llvm.usub.with.overflow.i64(i64 5, i64 3)
  %n0 = extractvalue { i64, i1 } %n, 0
  %n1 = extractvalue { i64, i1 } %n, 1
  %n1z = zext i1 %n1 to i8
  store i64 %n0, ptr @ovf.nosub
  store i8 %n1z, ptr @ovf.nosubc
  ret void
}

; A //go:noruntime function must be evaluated completely.
define internal void @noruntime.init(ptr %context) #0 {
  %x = zext i64 4294967296 to i128
  %p = mul i128 %x, %x
  %s = lshr i128 %p, 64
  %hi = trunc i128 %s to i64
  store i64 %hi, ptr @noruntime.hi
  ret void
}

; Integers wider than 128 bits are left for run time.
define internal void @wide.init(ptr %context) {
  %x = zext i64 5 to i256
  %y = mul i256 %x, %x
  %r = trunc i256 %y to i64
  store i64 %r, ptr @wide.r
  ret void
}

declare { i64, i1 } @llvm.uadd.with.overflow.i64(i64, i64)
declare { i64, i1 } @llvm.usub.with.overflow.i64(i64, i64)
declare { i8, i1 } @llvm.uadd.with.overflow.i8(i8, i8)
declare { i128, i1 } @llvm.uadd.with.overflow.i128(i128, i128)

attributes #0 = { "tinygo-noruntime" }
