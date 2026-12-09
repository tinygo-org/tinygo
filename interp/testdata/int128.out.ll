target datalayout = "e-m:e-i64:64-i128:128-n32:64-S128"
target triple = "x86_64--linux"

@mul.hi = local_unnamed_addr global i64 -2
@mul.lo = local_unnamed_addr global i64 1
@sext.r = local_unnamed_addr global i64 -2
@shift.r = local_unnamed_addr global i64 1073741824
@bits.hi = local_unnamed_addr global i64 -1
@bits.lo = local_unnamed_addr global i64 5
@cmp.ult = local_unnamed_addr global i8 0
@cmp.slt = local_unnamed_addr global i8 1
@mem.v = local_unnamed_addr global i128 18446744073709551624
@ovf.add64 = local_unnamed_addr global i64 1
@ovf.add64c = local_unnamed_addr global i8 1
@ovf.sub64 = local_unnamed_addr global i64 -1
@ovf.sub64c = local_unnamed_addr global i8 1
@ovf.add8 = local_unnamed_addr global i8 44
@ovf.add8c = local_unnamed_addr global i8 1
@ovf.add128c = local_unnamed_addr global i8 1
@ovf.nosub = local_unnamed_addr global i64 2
@ovf.nosubc = local_unnamed_addr global i8 0
@noruntime.hi = local_unnamed_addr global i64 1
@wide.r = local_unnamed_addr global i64 0

define void @runtime.initAll() local_unnamed_addr {
  call fastcc void @wide.init(ptr undef)
  ret void
}

define internal fastcc void @wide.init(ptr %context) unnamed_addr {
  %x = zext i64 5 to i256
  %y = mul i256 %x, %x
  %r = trunc i256 %y to i64
  store i64 %r, ptr @wide.r, align 8
  ret void
}
