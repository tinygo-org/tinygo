; ModuleID = 'go1.27.go'
source_filename = "go1.27.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

%runtime.structField = type { ptr, ptr }
%runtime._interface = type { ptr, ptr }
%main.genericMethod = type {}

@"reflect/types.type:named:main.genericMethod" = linkonce_odr constant { ptr, i8, i8, i16, ptr, ptr, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] }, [19 x i8] } { ptr @"named:main.genericMethod$methodset", i8 -6, i8 0, i16 -32767, ptr getelementptr ({ ptr, i8, i8, i16, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } }, ptr @"reflect/types.type:pointer:named:main.genericMethod", i32 0, i32 1), ptr @"reflect/types.type:struct:{}", ptr @"reflect/types.type.pkgpath:main", { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } { i32 1, [1 x ptr] [ptr @"reflect/types.signature:Regular:func:{basic:int}{basic:int}"], [1 x ptr] [ptr @"reflect/types.methodname:Regular:func:{basic:int}{basic:int}"], [1 x ptr] [ptr getelementptr ({ [2 x i32], i8, i8, i16, ptr, [3 x ptr] }, ptr @"reflect/types.type:func:{named:main.genericMethod,basic:int}{basic:int}", i32 0, i32 1)], [1 x i32] [i32 ptrtoint (ptr @"(main.genericMethod).Regular" to i32)] }, [19 x i8] c"main.genericMethod\00" }, align 4
@"reflect/types.signature:Regular:func:{basic:int}{basic:int}" = linkonce_odr constant i8 0, align 1
@"reflect/dynamicmethod.link:internal/reflectlite.dynamicMethodContext" = weak_odr constant ptr @"internal/reflectlite.dynamicMethodContext"
@"reflect/dynamicmethod.link:internal/reflectlite.dynamicTypeHasMethod" = weak_odr constant ptr @"internal/reflectlite.dynamicTypeHasMethod"
@"reflect/types.type:func:{named:main.genericMethod,basic:int}{basic:int}" = linkonce_odr constant { [2 x i32], i8, i8, i16, ptr, [3 x ptr] } { [2 x i32] [i32 ptrtoint (ptr @"reflect/call:func:{named:main.genericMethod,basic:int}{basic:int}" to i32), i32 ptrtoint (ptr @"reflect/makefunc:func:{named:main.genericMethod,basic:int}{basic:int}" to i32)], i8 24, i8 2, i16 1, ptr @"reflect/types.type:pointer:func:{named:main.genericMethod,basic:int}{basic:int}", [3 x ptr] [ptr getelementptr ({ ptr, i8, i8, i16, ptr, ptr, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] }, [19 x i8] }, ptr @"reflect/types.type:named:main.genericMethod", i32 0, i32 1), ptr @"reflect/types.type:basic:int", ptr @"reflect/types.type:basic:int"] }, align 4
@"reflect/types.type:basic:int" = linkonce_odr constant { i8, ptr } { i8 -62, ptr @"reflect/types.type:pointer:basic:int" }, align 4
@"reflect/types.type:pointer:basic:int" = linkonce_odr constant { i8, i8, i16, ptr } { i8 -43, i8 0, i16 0, ptr @"reflect/types.type:basic:int" }, align 4
@"reflect/types.type:pointer:func:{named:main.genericMethod,basic:int}{basic:int}" = linkonce_odr constant { i8, i8, i16, ptr } { i8 -43, i8 0, i16 0, ptr getelementptr ({ [2 x i32], i8, i8, i16, ptr, [3 x ptr] }, ptr @"reflect/types.type:func:{named:main.genericMethod,basic:int}{basic:int}", i32 0, i32 1) }, align 4
@"reflect/types.methodname:Regular:func:{basic:int}{basic:int}" = linkonce_odr unnamed_addr constant [10 x i8] c"\00\00Regular\00", align 1
@"reflect/types.type.pkgpath:main" = linkonce_odr unnamed_addr constant [5 x i8] c"main\00", align 1
@"reflect/types.type:pointer:named:main.genericMethod" = linkonce_odr constant { ptr, i8, i8, i16, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } } { ptr @"pointer:named:main.genericMethod$methodset", i8 -43, i8 0, i16 -32767, ptr getelementptr ({ ptr, i8, i8, i16, ptr, ptr, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] }, [19 x i8] }, ptr @"reflect/types.type:named:main.genericMethod", i32 0, i32 1), { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } { i32 1, [1 x ptr] [ptr @"reflect/types.signature:Regular:func:{basic:int}{basic:int}"], [1 x ptr] [ptr @"reflect/types.methodname:Regular:func:{basic:int}{basic:int}"], [1 x ptr] [ptr getelementptr ({ [2 x i32], i8, i8, i16, ptr, [3 x ptr] }, ptr @"reflect/types.type:func:{pointer:named:main.genericMethod,basic:int}{basic:int}", i32 0, i32 1)], [1 x i32] [i32 ptrtoint (ptr @"(*main.genericMethod).Regular" to i32)] } }, align 4
@"reflect/types.type:func:{pointer:named:main.genericMethod,basic:int}{basic:int}" = linkonce_odr constant { [2 x i32], i8, i8, i16, ptr, [3 x ptr] } { [2 x i32] [i32 ptrtoint (ptr @"reflect/call:func:{pointer:named:main.genericMethod,basic:int}{basic:int}" to i32), i32 ptrtoint (ptr @"reflect/makefunc:func:{pointer:named:main.genericMethod,basic:int}{basic:int}" to i32)], i8 24, i8 2, i16 1, ptr @"reflect/types.type:pointer:func:{pointer:named:main.genericMethod,basic:int}{basic:int}", [3 x ptr] [ptr getelementptr ({ ptr, i8, i8, i16, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } }, ptr @"reflect/types.type:pointer:named:main.genericMethod", i32 0, i32 1), ptr @"reflect/types.type:basic:int", ptr @"reflect/types.type:basic:int"] }, align 4
@"reflect/types.type:pointer:func:{pointer:named:main.genericMethod,basic:int}{basic:int}" = linkonce_odr constant { i8, i8, i16, ptr } { i8 -43, i8 0, i16 0, ptr getelementptr ({ [2 x i32], i8, i8, i16, ptr, [3 x ptr] }, ptr @"reflect/types.type:func:{pointer:named:main.genericMethod,basic:int}{basic:int}", i32 0, i32 1) }, align 4
@"main$string" = internal unnamed_addr constant [18 x i8] c"main.genericMethod", align 1
@"main$string.1" = internal unnamed_addr constant [7 x i8] c"Regular", align 1
@"reflect/methods.Regular:func:{basic:int}{basic:int}" = linkonce_odr constant i8 0, align 1
@"pointer:named:main.genericMethod$methodset" = linkonce_odr unnamed_addr constant { i32, [1 x ptr], { ptr } } { i32 1, [1 x ptr] [ptr @"reflect/methods.Regular:func:{basic:int}{basic:int}"], { ptr } { ptr @"(*main.genericMethod).Regular" } }
@"reflect/types.type:struct:{}" = linkonce_odr constant { i8, i8, i16, ptr, ptr, i32, i16, ptr, [0 x %runtime.structField] } { i8 -38, i8 0, i16 0, ptr @"reflect/types.type:pointer:struct:{}", ptr @"reflect/types.type.pkgpath.empty", i32 0, i16 0, ptr inttoptr (i32 3 to ptr), [0 x %runtime.structField] zeroinitializer }, align 4
@"reflect/types.type.pkgpath.empty" = linkonce_odr unnamed_addr constant [1 x i8] zeroinitializer, align 1
@"reflect/types.type:pointer:struct:{}" = linkonce_odr constant { i8, i8, i16, ptr } { i8 -43, i8 0, i16 0, ptr @"reflect/types.type:struct:{}" }, align 4
@"named:main.genericMethod$methodset" = linkonce_odr unnamed_addr constant { i32, [1 x ptr], { ptr } } { i32 1, [1 x ptr] [ptr @"reflect/methods.Regular:func:{basic:int}{basic:int}"], { ptr } { ptr @"(main.genericMethod).Regular$invoke" } }
@"reflect/types.type:named:main.onlyGenericMethod" = linkonce_odr constant { i8, i8, i16, ptr, ptr, ptr, [23 x i8] } { i8 -6, i8 0, i16 0, ptr @"reflect/types.type:pointer:named:main.onlyGenericMethod", ptr @"reflect/types.type:struct:{}", ptr @"reflect/types.type.pkgpath:main", [23 x i8] c"main.onlyGenericMethod\00" }, align 4
@"reflect/types.type:pointer:named:main.onlyGenericMethod" = linkonce_odr constant { i8, i8, i16, ptr } { i8 -43, i8 0, i16 0, ptr @"reflect/types.type:named:main.onlyGenericMethod" }, align 4

declare void @runtime.trackPointer(ptr readonly captures(none), ptr, ptr) #0

; Function Attrs: nounwind
define internal void @"main.init$vars"(ptr %context) unnamed_addr #1 {
entry:
  ret void
}

; Function Attrs: nounwind
define hidden void @main.init(ptr %0) unnamed_addr #1 {
entry:
  call void @"main.init$vars"(ptr undef)
  ret void
}

; Function Attrs: nounwind
define hidden i32 @"(main.genericMethod).Regular"(i32 %n, ptr %context) unnamed_addr #1 {
entry:
  ret i32 %n
}

; Function Attrs: nounwind
define hidden { %runtime._interface, %runtime._interface } @main.useGenericMethods(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr nonnull getelementptr inbounds nuw (i8, ptr @"reflect/types.type:named:main.genericMethod", i32 4), ptr nonnull %stackalloc, ptr undef) #2
  call void @runtime.trackPointer(ptr null, ptr nonnull %stackalloc, ptr undef) #2
  call void @runtime.trackPointer(ptr nonnull @"reflect/types.type:named:main.onlyGenericMethod", ptr nonnull %stackalloc, ptr undef) #2
  call void @runtime.trackPointer(ptr null, ptr nonnull %stackalloc, ptr undef) #2
  ret { %runtime._interface, %runtime._interface } { %runtime._interface { ptr getelementptr ({ ptr, i8, i8, i16, ptr, ptr, ptr, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] }, [19 x i8] }, ptr @"reflect/types.type:named:main.genericMethod", i32 0, i32 1), ptr null }, %runtime._interface { ptr @"reflect/types.type:named:main.onlyGenericMethod", ptr null } }
}

; Function Attrs: nounwind
define weak_odr i32 @"reflect/makefunc:func:{basic:int}{basic:int}"(i32 %0, ptr %1) #1 {
entry:
  %arg = alloca i32, align 4
  store i32 %0, ptr %arg, align 4
  %result = alloca i32, align 4
  %args = alloca [1 x ptr], align 4
  store ptr %arg, ptr %args, align 4
  %results = alloca [1 x ptr], align 4
  store ptr %result, ptr %results, align 4
  call void @"internal/reflectlite.makeFuncCall"(ptr %1, ptr nonnull %args, ptr nonnull %results, ptr undef) #2
  %2 = load i32, ptr %result, align 4
  ret i32 %2
}

declare void @"internal/reflectlite.makeFuncCall"(ptr, ptr, ptr, ptr) #0

declare ptr @"internal/reflectlite.dynamicMethodContext"(ptr, ptr, ptr, ptr) #0

declare i1 @"internal/reflectlite.dynamicTypeHasMethod"(ptr, ptr, ptr) #0

; Function Attrs: nounwind
define weak_odr void @"reflect/call:func:{named:main.genericMethod,basic:int}{basic:int}"(i32 %0, ptr %1, ptr %2, ptr %3, ptr %4) #1 {
entry:
  %5 = inttoptr i32 %0 to ptr
  %6 = getelementptr inbounds nuw i8, ptr %2, i32 4
  %7 = load ptr, ptr %6, align 4
  %8 = load i32, ptr %7, align 4
  %9 = call i32 %5(i32 %8, ptr %1) #2
  %10 = load ptr, ptr %3, align 4
  store i32 %9, ptr %10, align 4
  ret void
}

; Function Attrs: nounwind
define weak_odr i32 @"reflect/makefunc:func:{named:main.genericMethod,basic:int}{basic:int}"(i32 %0, ptr %1) #1 {
entry:
  %arg = alloca %main.genericMethod, align 8
  %arg1 = alloca i32, align 4
  store i32 %0, ptr %arg1, align 4
  %result = alloca i32, align 4
  %args = alloca [2 x ptr], align 4
  store ptr %arg, ptr %args, align 4
  %2 = getelementptr inbounds nuw i8, ptr %args, i32 4
  store ptr %arg1, ptr %2, align 4
  %results = alloca [1 x ptr], align 4
  store ptr %result, ptr %results, align 4
  call void @"internal/reflectlite.makeFuncCall"(ptr %1, ptr nonnull %args, ptr nonnull %results, ptr undef) #2
  %3 = load i32, ptr %result, align 4
  ret i32 %3
}

; Function Attrs: nounwind
define weak_odr void @"reflect/call:func:{pointer:named:main.genericMethod,basic:int}{basic:int}"(i32 %0, ptr %1, ptr %2, ptr %3, ptr %4) #1 {
entry:
  %5 = inttoptr i32 %0 to ptr
  %6 = load ptr, ptr %2, align 4
  %7 = load ptr, ptr %6, align 4
  %8 = getelementptr inbounds nuw i8, ptr %2, i32 4
  %9 = load ptr, ptr %8, align 4
  %10 = load i32, ptr %9, align 4
  %11 = call i32 %5(ptr %7, i32 %10, ptr %1) #2
  %12 = load ptr, ptr %3, align 4
  store i32 %11, ptr %12, align 4
  ret void
}

; Function Attrs: nounwind
define weak_odr i32 @"reflect/makefunc:func:{pointer:named:main.genericMethod,basic:int}{basic:int}"(ptr %0, i32 %1, ptr %2) #1 {
entry:
  %arg = alloca ptr, align 4
  store ptr %0, ptr %arg, align 4
  %arg1 = alloca i32, align 4
  store i32 %1, ptr %arg1, align 4
  %result = alloca i32, align 4
  %args = alloca [2 x ptr], align 4
  store ptr %arg, ptr %args, align 4
  %3 = getelementptr inbounds nuw i8, ptr %args, i32 4
  store ptr %arg1, ptr %3, align 4
  %results = alloca [1 x ptr], align 4
  store ptr %result, ptr %results, align 4
  call void @"internal/reflectlite.makeFuncCall"(ptr %2, ptr nonnull %args, ptr nonnull %results, ptr undef) #2
  %4 = load i32, ptr %result, align 4
  ret i32 %4
}

; Function Attrs: nounwind
define linkonce_odr hidden i32 @"(*main.genericMethod).Regular"(ptr %t, i32 %n, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr %t, ptr nonnull %stackalloc, ptr undef) #2
  %0 = call i32 @"(main.genericMethod).Regular"(i32 %n, ptr undef)
  ret i32 %0
}

; Function Attrs: nounwind
define linkonce_odr i32 @"(main.genericMethod).Regular$invoke"(ptr %0, i32 %1, ptr %2) unnamed_addr #1 {
entry:
  %ret = call i32 @"(main.genericMethod).Regular"(i32 %1, ptr %2)
  ret i32 %ret
}

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { nounwind }
