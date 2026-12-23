; ModuleID = 'gc.go'
source_filename = "gc.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

%runtime._interface = type { ptr, ptr }
%main.pointerPair = type { ptr, i32 }
%runtime.hashmapIterator = type { ptr, i32, i32, i32, ptr, i8, i8, i1 }

@main.scalar1 = hidden global ptr null, align 4
@main.scalar2 = hidden global ptr null, align 4
@main.scalar3 = hidden global ptr null, align 4
@main.scalar4 = hidden global ptr null, align 4
@main.array1 = hidden global ptr null, align 4
@main.array2 = hidden global ptr null, align 4
@main.array3 = hidden global ptr null, align 4
@main.struct1 = hidden global ptr null, align 4
@main.struct2 = hidden global ptr null, align 4
@main.struct3 = hidden global ptr null, align 4
@main.struct4 = hidden global ptr null, align 4
@main.struct5 = hidden global ptr null, align 4
@main.slice1 = hidden global { ptr, i32, i32 } zeroinitializer, align 4
@main.slice2 = hidden global { ptr, i32, i32 } zeroinitializer, align 4
@main.slice3 = hidden global { ptr, i32, i32 } zeroinitializer, align 4
@"runtime/gc.layout:62-0100000000000020" = linkonce_odr unnamed_addr constant { i32, [8 x i8] } { i32 62, [8 x i8] c"\01\00\00\00\00\00\00 " }
@"runtime/gc.layout:62-0100000000000000" = linkonce_odr unnamed_addr constant { i32, [8 x i8] } { i32 62, [8 x i8] c"\01\00\00\00\00\00\00\00" }
@"reflect/types.type:basic:complex128" = linkonce_odr constant { i8, ptr } { i8 80, ptr @"reflect/types.type:pointer:basic:complex128" }, align 4
@"reflect/types.type:pointer:basic:complex128" = linkonce_odr constant { i8, i8, i16, ptr } { i8 -43, i8 0, i16 0, ptr @"reflect/types.type:basic:complex128" }, align 4
@"reflect/types.typeid:named:main.pointerPair" = external constant i8
@"reflect/types.typeid:named:main.hugeBox" = external constant i8
@"reflect/types.typeid:named:main.hugeArray" = external constant i8
@"runtime/gc.layout:66-010000000000000000" = linkonce_odr unnamed_addr constant { i32, [9 x i8] } { i32 66, [9 x i8] c"\01\00\00\00\00\00\00\00\00" }
@llvm.used = appending global [3 x ptr] [ptr @main.hugeTuple, ptr @"(main.hugePointers).first", ptr @main.boundHuge], section "llvm.metadata"
@tinygo.indirect-abi = appending global [3 x ptr] [ptr @main.hugeTuple, ptr @"(main.hugePointers).first", ptr @main.boundHuge]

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
define hidden void @main.newScalar(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %new = call align 1 dereferenceable(1) ptr @runtime.alloc(i32 1, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new, ptr @main.scalar1, align 4
  %new1 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new1, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new1, ptr @main.scalar2, align 4
  %new2 = call align 8 dereferenceable(8) ptr @runtime.alloc(i32 8, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new2, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new2, ptr @main.scalar3, align 4
  %new3 = call align 4 dereferenceable(4) ptr @runtime.alloc(i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new3, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new3, ptr @main.scalar4, align 4
  ret void
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc(i32, ptr, ptr) #2

; Function Attrs: nounwind
define hidden void @main.newArray(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %new = call align 1 dereferenceable(3) ptr @runtime.alloc(i32 3, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new, ptr @main.array1, align 4
  %new1 = call align 1 dereferenceable(71) ptr @runtime.alloc(i32 71, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new1, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new1, ptr @main.array2, align 4
  %new2 = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new2, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new2, ptr @main.array3, align 4
  ret void
}

; Function Attrs: nounwind
define hidden void @main.newStruct(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %new = call align 1 ptr @runtime.alloc_zero(i32 0, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new, ptr @main.struct1, align 4
  %new1 = call align 4 dereferenceable(8) ptr @runtime.alloc(i32 8, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new1, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new1, ptr @main.struct2, align 4
  %new2 = call align 4 dereferenceable(248) ptr @runtime.alloc(i32 248, ptr nonnull @"runtime/gc.layout:62-0100000000000020", ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new2, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new2, ptr @main.struct3, align 4
  %new3 = call align 4 dereferenceable(248) ptr @runtime.alloc(i32 248, ptr nonnull @"runtime/gc.layout:62-0100000000000000", ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new3, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new3, ptr @main.struct4, align 4
  %new4 = call align 4 dereferenceable(124) ptr @runtime.alloc(i32 124, ptr nonnull inttoptr (i32 127 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new4, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %new4, ptr @main.struct5, align 4
  ret void
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc_zero(i32, ptr, ptr) #2

; Function Attrs: nounwind
define hidden ptr @main.newFuncValue(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %new = call align 4 dereferenceable(8) ptr @runtime.alloc(i32 8, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %new, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %new
}

; Function Attrs: nounwind
define hidden void @main.makeSlice(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %makeslice = call align 1 dereferenceable(5) ptr @runtime.alloc(i32 5, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %makeslice, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %makeslice, ptr @main.slice1, align 4
  store i32 5, ptr getelementptr inbounds nuw (i8, ptr @main.slice1, i32 4), align 4
  store i32 5, ptr getelementptr inbounds nuw (i8, ptr @main.slice1, i32 8), align 4
  %makeslice1 = call align 4 dereferenceable(20) ptr @runtime.alloc(i32 20, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %makeslice1, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %makeslice1, ptr @main.slice2, align 4
  store i32 5, ptr getelementptr inbounds nuw (i8, ptr @main.slice2, i32 4), align 4
  store i32 5, ptr getelementptr inbounds nuw (i8, ptr @main.slice2, i32 8), align 4
  %makeslice3 = call align 4 dereferenceable(60) ptr @runtime.alloc(i32 60, ptr nonnull inttoptr (i32 71 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %makeslice3, ptr nonnull %stackalloc, ptr undef) #6
  store ptr %makeslice3, ptr @main.slice3, align 4
  store i32 5, ptr getelementptr inbounds nuw (i8, ptr @main.slice3, i32 4), align 4
  store i32 5, ptr getelementptr inbounds nuw (i8, ptr @main.slice3, i32 8), align 4
  ret void
}

; Function Attrs: nounwind
define hidden %runtime._interface @main.makeInterface(double %v.r, double %v.i, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = call align 8 dereferenceable(16) ptr @runtime.alloc(i32 16, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %0, ptr nonnull %stackalloc, ptr undef) #6
  store double %v.r, ptr %0, align 8
  %1 = getelementptr inbounds nuw i8, ptr %0, i32 8
  store double %v.i, ptr %1, align 8
  %2 = insertvalue %runtime._interface { ptr @"reflect/types.type:basic:complex128", ptr undef }, ptr %0, 1
  call void @runtime.trackPointer(ptr nonnull @"reflect/types.type:basic:complex128", ptr nonnull %stackalloc, ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %0, ptr nonnull %stackalloc, ptr undef) #6
  ret %runtime._interface %2
}

; Function Attrs: nounwind
define hidden ptr @main.mapLookup(ptr dereferenceable_or_null(52) %m, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.key = alloca i32, align 4
  %hashmap.value = alloca ptr, align 4
  %stackalloc = alloca i8, align 1
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.value)
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.key)
  store i32 0, ptr %hashmap.key, align 4
  %0 = call i1 @runtime.hashmapBinaryGet(ptr %m, ptr nonnull %hashmap.key, ptr nonnull %hashmap.value, i32 4, ptr undef) #6
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.key)
  %1 = load ptr, ptr %hashmap.value, align 4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.value)
  call void @runtime.trackPointer(ptr %1, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %1
}

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.start.p0(ptr captures(none)) #3

declare i1 @runtime.hashmapBinaryGet(ptr dereferenceable_or_null(52), ptr captures(none), ptr captures(none), i32, ptr) #0

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.end.p0(ptr captures(none)) #3

; Function Attrs: nounwind
define hidden { ptr, i1 } @main.mapLookupCommaOk(ptr dereferenceable_or_null(52) %m, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.key = alloca i32, align 4
  %hashmap.value = alloca ptr, align 4
  %stackalloc = alloca i8, align 1
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.value)
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.key)
  store i32 0, ptr %hashmap.key, align 4
  %0 = call i1 @runtime.hashmapBinaryGet(ptr %m, ptr nonnull %hashmap.key, ptr nonnull %hashmap.value, i32 4, ptr undef) #6
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.key)
  %1 = load ptr, ptr %hashmap.value, align 4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.value)
  call void @runtime.trackPointer(ptr %1, ptr nonnull %stackalloc, ptr undef) #6
  %2 = insertvalue { ptr, i1 } zeroinitializer, ptr %1, 0
  %3 = insertvalue { ptr, i1 } %2, i1 %0, 1
  ret { ptr, i1 } %3
}

; Function Attrs: nounwind
define hidden ptr @main.typeAssert(ptr %v.typecode, ptr %v.value, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %typecode = call i1 @runtime.typeAssert(ptr %v.typecode, ptr nonnull @"reflect/types.typeid:named:main.pointerPair", ptr undef) #6
  br i1 %typecode, label %typeassert.ok, label %typeassert.throw

typeassert.ok:                                    ; preds = %entry
  %.unpack = load ptr, ptr %v.value, align 4
  call void @runtime.trackPointer(ptr %.unpack, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %.unpack

typeassert.throw:                                 ; preds = %entry
  call void @runtime.interfaceTypeAssert(i1 false, ptr undef) #6
  br label %unwind.return

unwind.return:                                    ; preds = %typeassert.throw
  ret ptr undef
}

declare i1 @runtime.typeAssert(ptr, ptr dereferenceable_or_null(1), ptr) #0

declare void @runtime.interfaceTypeAssert(i1, ptr) #0

; Function Attrs: nounwind
define hidden { %main.pointerPair, i1 } @main.typeAssertCommaOk(ptr %v.typecode, ptr %v.value, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %typecode = call i1 @runtime.typeAssert(ptr %v.typecode, ptr nonnull @"reflect/types.typeid:named:main.pointerPair", ptr undef) #6
  br i1 %typecode, label %typeassert.ok, label %typeassert.next

typeassert.next:                                  ; preds = %typeassert.ok, %entry
  %typeassert.value = phi %main.pointerPair [ zeroinitializer, %entry ], [ %4, %typeassert.ok ]
  %0 = extractvalue %main.pointerPair %typeassert.value, 0
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #6
  %1 = insertvalue { %main.pointerPair, i1 } zeroinitializer, %main.pointerPair %typeassert.value, 0
  %2 = insertvalue { %main.pointerPair, i1 } %1, i1 %typecode, 1
  ret { %main.pointerPair, i1 } %2

typeassert.ok:                                    ; preds = %entry
  %.unpack = load ptr, ptr %v.value, align 4
  %3 = insertvalue %main.pointerPair poison, ptr %.unpack, 0
  %.elt1 = getelementptr inbounds nuw i8, ptr %v.value, i32 4
  %.unpack2 = load i32, ptr %.elt1, align 4
  %4 = insertvalue %main.pointerPair %3, i32 %.unpack2, 1
  br label %typeassert.next
}

; Function Attrs: nounwind
define hidden ptr @main.typeAssertHugeField(ptr %v.typecode, ptr %v.value, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %typecode = call i1 @runtime.typeAssert(ptr %v.typecode, ptr nonnull @"reflect/types.typeid:named:main.hugeBox", ptr undef) #6
  br i1 %typecode, label %typeassert.ok, label %typeassert.throw

typeassert.ok:                                    ; preds = %entry
  %t1 = load ptr, ptr %v.value, align 4
  call void @runtime.trackPointer(ptr %t1, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %t1

typeassert.throw:                                 ; preds = %entry
  call void @runtime.interfaceTypeAssert(i1 false, ptr undef) #6
  br label %unwind.return

unwind.return:                                    ; preds = %typeassert.throw
  ret ptr undef
}

; Function Attrs: nounwind
define hidden ptr @main.typeAssertHugeIndex(ptr %v.typecode, ptr %v.value, i32 %i, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %typecode = call i1 @runtime.typeAssert(ptr %v.typecode, ptr nonnull @"reflect/types.typeid:named:main.hugeArray", ptr undef) #6
  br i1 %typecode, label %typeassert.ok, label %typeassert.throw

typeassert.ok:                                    ; preds = %entry
  %0 = icmp ugt i32 %i, 64
  br i1 %0, label %lookup.throw, label %lookup.next

lookup.next:                                      ; preds = %typeassert.ok
  %index.gep = getelementptr inbounds nuw ptr, ptr %v.value, i32 %i
  %index.load = load ptr, ptr %index.gep, align 4
  call void @runtime.trackPointer(ptr %index.load, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %index.load

typeassert.throw:                                 ; preds = %entry
  call void @runtime.interfaceTypeAssert(i1 false, ptr undef) #6
  br label %unwind.return

unwind.return:                                    ; preds = %lookup.throw, %typeassert.throw
  ret ptr undef

lookup.throw:                                     ; preds = %typeassert.ok
  call void @runtime.lookupPanic(ptr undef) #6
  br label %unwind.return
}

declare void @runtime.lookupPanic(ptr) #4

declare void @main.hugeTuple(ptr captures(none) dereferenceable_or_null(264), ptr) #0

; Function Attrs: nounwind
define hidden ptr @main.extractHugeTuple(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %call.result = call align 4 dereferenceable(264) ptr @runtime.alloc(i32 264, ptr nonnull @"runtime/gc.layout:66-010000000000000000", ptr undef) #6, !tinygo.nostackcap !0
  call void @runtime.trackPointer(ptr nonnull %call.result, ptr nonnull %stackalloc, ptr undef) #6
  call void @main.hugeTuple(ptr nonnull %call.result, ptr undef) #6
  %t1 = load ptr, ptr %call.result, align 4
  call void @runtime.trackPointer(ptr %t1, ptr nonnull %stackalloc, ptr undef) #6
  %0 = getelementptr inbounds nuw i8, ptr %call.result, i32 4
  %t2 = call align 4 dereferenceable(260) ptr @runtime.alloc(i32 260, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #6, !tinygo.nostackcap !0
  call void @runtime.trackPointer(ptr nonnull %t2, ptr nonnull %stackalloc, ptr undef) #6
  call void @llvm.memcpy.p0.p0.i32(ptr noundef nonnull align 4 dereferenceable(260) %t2, ptr noundef nonnull align 4 dereferenceable(260) %0, i32 260, i1 false)
  ret ptr %t1
}

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: readwrite)
declare void @llvm.memcpy.p0.p0.i32(ptr noalias writeonly captures(none), ptr noalias readonly captures(none), i32, i1 immarg) #5

; Function Attrs: nounwind
define hidden ptr @"(main.hugePointers).first"(ptr readonly captures(none) dereferenceable_or_null(260) %h, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %h1 = call align 4 dereferenceable(260) ptr @runtime.alloc(i32 260, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %h1, ptr nonnull %stackalloc, ptr undef) #6
  call void @llvm.memcpy.p0.p0.i32(ptr noundef nonnull align 4 dereferenceable(260) %h1, ptr noundef nonnull align 4 dereferenceable(260) %h, i32 260, i1 false)
  %0 = load ptr, ptr %h1, align 4
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %0
}

; Function Attrs: nounwind
define hidden { ptr, ptr } @main.boundHuge(ptr readonly captures(none) dereferenceable_or_null(260) %h, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = call align 4 dereferenceable(260) ptr @runtime.alloc(i32 260, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %0, ptr nonnull %stackalloc, ptr undef) #6
  call void @llvm.memcpy.p0.p0.i32(ptr noundef nonnull align 4 dereferenceable(260) %0, ptr noundef nonnull align 4 dereferenceable(260) %h, i32 260, i1 false)
  %1 = insertvalue { ptr, ptr } undef, ptr %0, 0
  %2 = insertvalue { ptr, ptr } %1, ptr @"(main.hugePointers).first$bound", 1
  call void @runtime.trackPointer(ptr nonnull %0, ptr nonnull %stackalloc, ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull @"(main.hugePointers).first$bound", ptr nonnull %stackalloc, ptr undef) #6
  ret { ptr, ptr } %2
}

; Function Attrs: nounwind
define linkonce_odr hidden ptr @"(main.hugePointers).first$bound"(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  call void @runtime.trackPointer(ptr %context, ptr nonnull %stackalloc, ptr undef) #6
  %0 = call ptr @"(main.hugePointers).first"(ptr %context, ptr undef)
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %0
}

; Function Attrs: nounwind
define hidden ptr @main.rangeHugeMap(ptr dereferenceable_or_null(52) %m, ptr %context) unnamed_addr #1 {
entry:
  %range.next.tuple = alloca { i1, i32, [65 x ptr] }, align 8
  %range.it = alloca %runtime.hashmapIterator, align 8
  %stackalloc = alloca i8, align 1
  call void @llvm.lifetime.start.p0(ptr nonnull %range.it)
  store %runtime.hashmapIterator zeroinitializer, ptr %range.it, align 4
  %range.key = getelementptr inbounds nuw i8, ptr %range.next.tuple, i32 4
  %range.value = getelementptr inbounds nuw i8, ptr %range.next.tuple, i32 8
  %range.next = call i1 @runtime.hashmapNext(ptr %m, ptr nonnull %range.it, ptr nonnull %range.key, ptr nonnull %range.value, ptr undef) #6
  store i1 %range.next, ptr %range.next.tuple, align 1
  call void @runtime.trackPointer(ptr nonnull %range.next.tuple, ptr nonnull %stackalloc, ptr undef) #6
  %t2 = load i1, ptr %range.next.tuple, align 1
  br i1 %t2, label %rangeiter.body, label %rangeiter.done

rangeiter.body:                                   ; preds = %entry
  %0 = getelementptr inbounds nuw i8, ptr %range.next.tuple, i32 8
  %t3 = call align 4 dereferenceable(260) ptr @runtime.alloc(i32 260, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6, !tinygo.nostackcap !0
  call void @runtime.trackPointer(ptr nonnull %t3, ptr nonnull %stackalloc, ptr undef) #6
  call void @llvm.memcpy.p0.p0.i32(ptr noundef nonnull align 4 dereferenceable(260) %t3, ptr noundef nonnull align 8 dereferenceable(260) %0, i32 260, i1 false)
  %v = call align 4 dereferenceable(260) ptr @runtime.alloc(i32 260, ptr nonnull inttoptr (i32 67 to ptr), ptr undef) #6
  call void @runtime.trackPointer(ptr nonnull %v, ptr nonnull %stackalloc, ptr undef) #6
  call void @llvm.memcpy.p0.p0.i32(ptr noundef nonnull align 4 dereferenceable(260) %v, ptr noundef nonnull align 4 dereferenceable(260) %t3, i32 260, i1 false)
  %1 = load ptr, ptr %v, align 4
  call void @runtime.trackPointer(ptr %1, ptr nonnull %stackalloc, ptr undef) #6
  ret ptr %1

rangeiter.done:                                   ; preds = %entry
  ret ptr null
}

declare i1 @runtime.hashmapNext(ptr dereferenceable_or_null(52), ptr dereferenceable_or_null(24), ptr, ptr, ptr) #0

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #3 = { nocallback nofree nosync nounwind willreturn memory(argmem: readwrite) }
attributes #4 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "tinygo-noheap" }
attributes #5 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }
attributes #6 = { nounwind }

!0 = !{}
