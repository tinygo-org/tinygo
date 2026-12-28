target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@"reflect/types.type:func:{}{}" = linkonce_odr constant { i8, i8, i16, ptr, [0 x ptr] } { i8 24, i8 0, i16 0, ptr null, [0 x ptr] zeroinitializer }, align 4
@"reflect/types.signature:Keep:func:{}{}" = linkonce_odr constant i8 0
@"reflect/types.signature:Other:func:{}{}" = linkonce_odr constant i8 0
@"reflect/types.type:struct:target" = linkonce_odr constant { i8, i16, { i32, [2 x ptr], [2 x ptr], [2 x ptr], [2 x i32] } } { i8 25, i16 -32766, { i32, [2 x ptr], [2 x ptr], [2 x ptr], [2 x i32] } { i32 2, [2 x ptr] [ptr @"reflect/types.signature:Keep:func:{}{}", ptr @"reflect/types.signature:Other:func:{}{}"], [2 x ptr] zeroinitializer, [2 x ptr] [ptr @"reflect/types.type:func:{}{}", ptr @"reflect/types.type:func:{}{}"], [2 x i32] [i32 ptrtoint (ptr @Keep to i32), i32 ptrtoint (ptr @Other to i32)] } }, align 4

define internal void @Keep() {
  ret void
}

define internal void @Other() {
  ret void
}

define ptr @lookup() "tinygo-reads-type-data" {
  ret ptr @"reflect/types.type:struct:target"
}

define internal void @unused() #0 {
  ret void
}

attributes #0 = { "tinygo-reflect-method" }
