target datalayout = "E-m:m-p:32:32-i8:8:32-i16:16:32-i64:64-i128:128-n32-S64"
target triple = "mips-unknown-linux-musl"

@mem.v = local_unnamed_addr global i128 18446744073709551624
@mem.hi = local_unnamed_addr global i64 1
@ovf.add8 = local_unnamed_addr global i8 44
@ovf.add8c = local_unnamed_addr global i8 1
@ovf.sub64 = local_unnamed_addr global i64 -1
@ovf.sub64c = local_unnamed_addr global i8 1

define void @runtime.initAll() local_unnamed_addr {
  ret void
}
