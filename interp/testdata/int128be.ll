target datalayout = "E-m:m-p:32:32-i8:8:32-i16:16:32-i64:64-i128:128-n32-S64"
target triple = "mips-unknown-linux-musl"

@mem.v = global i128 0
@mem.hi = global i64 0
@ovf.add8 = global i8 0
@ovf.add8c = global i8 0
@ovf.sub64 = global i64 0
@ovf.sub64c = global i8 0

define void @runtime.initAll() {
  call void @mem.init(ptr undef)
  call void @ovf.init(ptr undef)
  ret void
}

; Big-endian targets store the high half first.
define internal void @mem.init(ptr %context) {
  store i128 18446744073709551623, ptr @mem.v
  %v = load i128, ptr @mem.v
  %w = add i128 %v, 1
  store i128 %w, ptr @mem.v
  %hiptr = getelementptr i8, ptr @mem.v, i32 0
  %hi = load i64, ptr %hiptr
  store i64 %hi, ptr @mem.hi
  ret void
}

define internal void @ovf.init(ptr %context) {
  %b = call { i8, i1 } @llvm.uadd.with.overflow.i8(i8 200, i8 100)
  %b0 = extractvalue { i8, i1 } %b, 0
  %b1 = extractvalue { i8, i1 } %b, 1
  %b1z = zext i1 %b1 to i8
  store i8 %b0, ptr @ovf.add8
  store i8 %b1z, ptr @ovf.add8c
  %s = call { i64, i1 } @llvm.usub.with.overflow.i64(i64 1, i64 2)
  %s0 = extractvalue { i64, i1 } %s, 0
  %s1 = extractvalue { i64, i1 } %s, 1
  %s1z = zext i1 %s1 to i8
  store i64 %s0, ptr @ovf.sub64
  store i8 %s1z, ptr @ovf.sub64c
  ret void
}

declare { i8, i1 } @llvm.uadd.with.overflow.i8(i8, i8)
declare { i64, i1 } @llvm.usub.with.overflow.i64(i64, i64)
