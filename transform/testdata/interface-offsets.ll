target datalayout = "e-p:32:32-i64:64"

%descriptor = type { ptr, i8, [11 x i8] }
@"Number$methodset" = internal constant { i32, [0 x ptr], [0 x ptr] } zeroinitializer
@"reflect/types.type:named:Narrow" = internal constant %descriptor { ptr @"Number$methodset", i8 34, [11 x i8] zeroinitializer }, align 4
@"reflect/types.type:named:Typed" = internal constant %descriptor { ptr @"Number$methodset", i8 34, [11 x i8] zeroinitializer }, align 4
@"reflect/types.type:named:Symbolic" = internal constant %descriptor { ptr @"Number$methodset", i8 34, [11 x i8] zeroinitializer }, align 4
@"reflect/types.type:named:Filtered" = internal constant { ptr, i8, i16, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } } { ptr @"Number$methodset", i8 34, i16 -32767, ptr null, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } { i32 1, [1 x ptr] [ptr @"reflect/methods.Unused() int"], [1 x ptr] zeroinitializer, [1 x ptr] zeroinitializer, [1 x i32] [i32 ptrtoint (ptr @unusedMethod to i32)] } }, align 4
@"reflect/methods.Unused() int" = linkonce_odr constant i8 0
@external = external global i8
@filtered = global ptr @"reflect/types.type:named:Filtered"
@symbolic = global ptr getelementptr (i8, ptr @"reflect/types.type:named:Symbolic", i32 ptrtoint (ptr @external to i32))

define internal i32 @unusedMethod(ptr %receiver) {
  ret i32 0
}

define i1 @narrow() {
  %want = getelementptr i8, ptr getelementptr (%descriptor, ptr @"reflect/types.type:named:Narrow", i32 0, i32 1), i32 4
  %ok = icmp eq ptr getelementptr (i8, ptr getelementptr (i8, ptr @"reflect/types.type:named:Narrow", i3 -4), i32 12), %want
  ret i1 %ok
}

define i1 @typed() {
  %want = getelementptr i8, ptr getelementptr (%descriptor, ptr @"reflect/types.type:named:Typed", i32 0, i32 1), i32 4
  %ok = icmp eq ptr getelementptr inbounds ({ i64, i8 }, ptr @"reflect/types.type:named:Typed", i32 0, i32 1), %want
  ret i1 %ok
}
