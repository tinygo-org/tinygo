; ModuleID = 'map.go'
source_filename = "map.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

%"internal/hashmap.Layout" = type { ptr, ptr, ptr, i32, i32, i32, i32, i32, { ptr, ptr }, { ptr, ptr } }
%"internal/hashmap.Iterator" = type { ptr, ptr, i32, i32, i32, i8, i8 }
%main.aggVal = type { float, ptr }
%main.aggKey = type { [4 x float], %runtime._interface }
%runtime._interface = type { ptr, ptr }

@"runtime.mapLayout:map:{basic:int,basic:int}" = linkonce_odr unnamed_addr constant %"internal/hashmap.Layout" { ptr inttoptr (i32 297 to ptr), ptr inttoptr (i32 3 to ptr), ptr inttoptr (i32 3 to ptr), i32 80, i32 4, i32 4, i32 4, i32 4, { ptr, ptr } { ptr null, ptr @"(internal/hashmap.Hash).Bytes" }, { ptr, ptr } { ptr null, ptr @runtime.memCompareBytes } }
@"runtime.mapLayout:map:{basic:string,basic:int}" = linkonce_odr unnamed_addr constant %"internal/hashmap.Layout" { ptr inttoptr (i32 22369593 to ptr), ptr inttoptr (i32 69 to ptr), ptr inttoptr (i32 3 to ptr), i32 112, i32 8, i32 4, i32 8, i32 4, { ptr, ptr } { ptr null, ptr @runtime.hashStringPtr }, { ptr, ptr } { ptr null, ptr @runtime.memCompareString } }
@"runtime/gc.layout:68-04c3300cc330acaa0a" = linkonce_odr unnamed_addr constant { i32, [9 x i8] } { i32 68, [9 x i8] c"\04\C30\0C\C30\AC\AA\0A" }
@"runtime.mapLayout:map:{named:main.aggKey,named:main.aggVal}" = linkonce_odr unnamed_addr constant %"internal/hashmap.Layout" { ptr @"runtime/gc.layout:68-04c3300cc330acaa0a", ptr inttoptr (i32 3085 to ptr), ptr inttoptr (i32 133 to ptr), i32 272, i32 24, i32 8, i32 24, i32 8, { ptr, ptr } { ptr null, ptr @"_tinygo_hash_24{0:[4]f32,16:itf}" }, { ptr, ptr } { ptr null, ptr @"_tinygo_cmp_24{0:[4]f32,16:itf}" } }
@"runtime.mapLayout:map:{named:main.collisionA,struct:{}}" = linkonce_odr unnamed_addr constant %"internal/hashmap.Layout" { ptr inttoptr (i32 281 to ptr), ptr inttoptr (i32 3 to ptr), ptr inttoptr (i32 3 to ptr), i32 48, i32 4, i32 0, i32 4, i32 0, { ptr, ptr } { ptr null, ptr @runtime.hashNothing }, { ptr, ptr } { ptr null, ptr @runtime.memCompareNop } }
@"runtime.mapLayout:map:{named:main.collisionB,struct:{}}" = linkonce_odr unnamed_addr constant %"internal/hashmap.Layout" { ptr inttoptr (i32 281 to ptr), ptr inttoptr (i32 3 to ptr), ptr inttoptr (i32 3 to ptr), i32 48, i32 4, i32 0, i32 4, i32 0, { ptr, ptr } { ptr null, ptr @"(internal/hashmap.Hash).Bytes" }, { ptr, ptr } { ptr null, ptr @runtime.memCompareBytes } }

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
define hidden ptr @main.makeIntMap(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = call ptr @runtime.hashmapMake(ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", i32 8, ptr undef) #4
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %0
}

declare i32 @"(internal/hashmap.Hash).Bytes"(i32, ptr, i32, ptr) #0

declare i1 @runtime.memCompareBytes(ptr, ptr, i32, ptr) #0

declare ptr @runtime.hashmapMake(ptr dereferenceable_or_null(48), i32, ptr) #0

; Function Attrs: nounwind
define hidden ptr @main.makeIntMapWithSize(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = call ptr @runtime.hashmapMake(ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", i32 16, ptr undef) #4
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %0
}

; Function Attrs: nounwind
define hidden i32 @main.getInt(ptr dereferenceable_or_null(16) %m, i32 %k, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.get.key = alloca i32, align 4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.get.key)
  store i32 %k, ptr %hashmap.get.key, align 4
  %hashmap.get.ptr = call ptr @runtime.hashmapGet(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.get.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.get.key)
  %hashmap.get.ok.not = icmp eq ptr %hashmap.get.ptr, null
  br i1 %hashmap.get.ok.not, label %hashmap.get.after, label %hashmap.get.got

hashmap.get.got:                                  ; preds = %entry
  %hashmap.get.load = load i32, ptr %hashmap.get.ptr, align 4
  br label %hashmap.get.after

hashmap.get.after:                                ; preds = %hashmap.get.got, %entry
  %hashmap.get.value = phi i32 [ 0, %entry ], [ %hashmap.get.load, %hashmap.get.got ]
  ret i32 %hashmap.get.value
}

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.start.p0(ptr captures(none)) #2

declare ptr @runtime.hashmapGet(ptr dereferenceable_or_null(16), ptr dereferenceable_or_null(48), ptr, ptr) #0

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(argmem: readwrite)
declare void @llvm.lifetime.end.p0(ptr captures(none)) #2

; Function Attrs: nounwind
define hidden { i32, i1 } @main.getIntOk(ptr dereferenceable_or_null(16) %m, i32 %k, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.get.key = alloca i32, align 4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.get.key)
  store i32 %k, ptr %hashmap.get.key, align 4
  %hashmap.get.ptr = call ptr @runtime.hashmapGet(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.get.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.get.key)
  %hashmap.get.ok = icmp ne ptr %hashmap.get.ptr, null
  br i1 %hashmap.get.ok, label %hashmap.get.got, label %hashmap.get.after

hashmap.get.got:                                  ; preds = %entry
  %hashmap.get.load = load i32, ptr %hashmap.get.ptr, align 4
  br label %hashmap.get.after

hashmap.get.after:                                ; preds = %hashmap.get.got, %entry
  %hashmap.get.value = phi i32 [ 0, %entry ], [ %hashmap.get.load, %hashmap.get.got ]
  %0 = insertvalue { i32, i1 } zeroinitializer, i32 %hashmap.get.value, 0
  %1 = insertvalue { i32, i1 } %0, i1 %hashmap.get.ok, 1
  ret { i32, i1 } %1
}

; Function Attrs: nounwind
define hidden void @main.setInt(ptr dereferenceable_or_null(16) %m, i32 %k, i32 %v, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.set.key = alloca i32, align 4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.set.key)
  store i32 %k, ptr %hashmap.set.key, align 4
  %hashmap.set.ptr = call ptr @runtime.hashmapSet(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.set.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.set.key)
  store i32 %v, ptr %hashmap.set.ptr, align 4
  ret void
}

declare ptr @runtime.hashmapSet(ptr dereferenceable_or_null(16), ptr dereferenceable_or_null(48), ptr, ptr) #0

; Function Attrs: nounwind
define hidden void @main.deleteInt(ptr dereferenceable_or_null(16) %m, i32 %k, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.delete.key = alloca i32, align 4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.delete.key)
  store i32 %k, ptr %hashmap.delete.key, align 4
  call void @runtime.hashmapDelete(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.delete.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.delete.key)
  ret void
}

declare void @runtime.hashmapDelete(ptr dereferenceable_or_null(16), ptr dereferenceable_or_null(48), ptr, ptr) #0

; Function Attrs: nounwind
define hidden { i32, i32 } @main.iterInt(ptr dereferenceable_or_null(16) %m, ptr %context) unnamed_addr #1 {
entry:
  %range.it = alloca %"internal/hashmap.Iterator", align 8
  call void @llvm.lifetime.start.p0(ptr nonnull %range.it)
  store %"internal/hashmap.Iterator" zeroinitializer, ptr %range.it, align 4
  br label %rangeiter.loop

rangeiter.loop:                                   ; preds = %rangeiter.body, %entry
  %0 = phi i32 [ 0, %entry ], [ %2, %rangeiter.body ]
  %1 = phi i32 [ 0, %entry ], [ %3, %rangeiter.body ]
  %hashmap.next = call { ptr, ptr } @runtime.hashmapNext(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %range.it, ptr undef) #4
  %hashmap.next.key.ptr = extractvalue { ptr, ptr } %hashmap.next, 0
  %hashmap.next.ok.not = icmp eq ptr %hashmap.next.key.ptr, null
  br i1 %hashmap.next.ok.not, label %hashmap.next.after, label %hashmap.next.load

hashmap.next.load:                                ; preds = %rangeiter.loop
  %hashmap.next.key.load = load i32, ptr %hashmap.next.key.ptr, align 4
  %hashmap.next.value.ptr = extractvalue { ptr, ptr } %hashmap.next, 1
  %hashmap.next.value.load = load i32, ptr %hashmap.next.value.ptr, align 4
  br label %hashmap.next.after

hashmap.next.after:                               ; preds = %hashmap.next.load, %rangeiter.loop
  %hashmap.next.key = phi i32 [ 0, %rangeiter.loop ], [ %hashmap.next.key.load, %hashmap.next.load ]
  %hashmap.next.value = phi i32 [ 0, %rangeiter.loop ], [ %hashmap.next.value.load, %hashmap.next.load ]
  br i1 %hashmap.next.ok.not, label %rangeiter.done, label %rangeiter.body

rangeiter.body:                                   ; preds = %hashmap.next.after
  %2 = add i32 %0, %hashmap.next.key
  %3 = add i32 %1, %hashmap.next.value
  br label %rangeiter.loop

rangeiter.done:                                   ; preds = %hashmap.next.after
  %4 = insertvalue { i32, i32 } zeroinitializer, i32 %0, 0
  %5 = insertvalue { i32, i32 } %4, i32 %1, 1
  ret { i32, i32 } %5
}

declare { ptr, ptr } @runtime.hashmapNext(ptr dereferenceable_or_null(16), ptr dereferenceable_or_null(48), ptr dereferenceable_or_null(24), ptr) #0

; Function Attrs: nounwind
define hidden ptr @main.mapLitInt(ptr %context) unnamed_addr #1 {
entry:
  %hashmap.set.key3 = alloca i32, align 4
  %hashmap.set.key1 = alloca i32, align 4
  %hashmap.set.key = alloca i32, align 4
  %stackalloc = alloca i8, align 1
  %0 = call ptr @runtime.hashmapMake(ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", i32 3, ptr undef) #4
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.set.key)
  store i32 1, ptr %hashmap.set.key, align 4
  %hashmap.set.ptr = call ptr @runtime.hashmapSet(ptr %0, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.set.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.set.key)
  store i32 100, ptr %hashmap.set.ptr, align 4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.set.key1)
  store i32 2, ptr %hashmap.set.key1, align 4
  %hashmap.set.ptr2 = call ptr @runtime.hashmapSet(ptr %0, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.set.key1, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.set.key1)
  store i32 200, ptr %hashmap.set.ptr2, align 4
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.set.key3)
  store i32 3, ptr %hashmap.set.key3, align 4
  %hashmap.set.ptr4 = call ptr @runtime.hashmapSet(ptr %0, ptr nonnull @"runtime.mapLayout:map:{basic:int,basic:int}", ptr nonnull %hashmap.set.key3, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.set.key3)
  store i32 300, ptr %hashmap.set.ptr4, align 4
  ret ptr %0
}

; Function Attrs: nounwind
define hidden i32 @main.getStringKey(ptr dereferenceable_or_null(16) %m, ptr readonly %k.data, i32 range(i32 0, -2147483648) %k.len, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.get.ptr = call ptr @runtime.hashmapStringGet(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:string,basic:int}", ptr %k.data, i32 %k.len, ptr undef) #4
  %hashmap.get.ok.not = icmp eq ptr %hashmap.get.ptr, null
  br i1 %hashmap.get.ok.not, label %hashmap.get.after, label %hashmap.get.got

hashmap.get.got:                                  ; preds = %entry
  %hashmap.get.load = load i32, ptr %hashmap.get.ptr, align 4
  br label %hashmap.get.after

hashmap.get.after:                                ; preds = %hashmap.get.got, %entry
  %hashmap.get.value = phi i32 [ 0, %entry ], [ %hashmap.get.load, %hashmap.get.got ]
  ret i32 %hashmap.get.value
}

declare i32 @runtime.hashStringPtr(i32, ptr, i32, ptr) #0

declare i1 @runtime.memCompareString(ptr, ptr, i32, ptr) #0

declare ptr @runtime.hashmapStringGet(ptr dereferenceable_or_null(16), ptr dereferenceable_or_null(48), ptr readonly captures(none), i32 range(i32 0, -2147483648), ptr) #3

; Function Attrs: nounwind
define hidden void @main.deleteStringKey(ptr dereferenceable_or_null(16) %m, ptr readonly %k.data, i32 range(i32 0, -2147483648) %k.len, ptr %context) unnamed_addr #1 {
entry:
  call void @runtime.hashmapStringDelete(ptr %m, ptr nonnull @"runtime.mapLayout:map:{basic:string,basic:int}", ptr %k.data, i32 %k.len, ptr undef) #4
  ret void
}

declare void @runtime.hashmapStringDelete(ptr dereferenceable_or_null(16), ptr dereferenceable_or_null(48), ptr readonly captures(none), i32 range(i32 0, -2147483648), ptr) #0

; Function Attrs: nounwind
define hidden ptr @main.makeAgg(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = call ptr @runtime.hashmapMake(ptr nonnull @"runtime.mapLayout:map:{named:main.aggKey,named:main.aggVal}", i32 19, ptr undef) #4
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #4
  ret ptr %0
}

; Function Attrs: nounwind
define linkonce_odr i32 @"_tinygo_hash_24{0:[4]f32,16:itf}"(i32 %prev, ptr readonly captures(none) %key, i32 %size, ptr %context) unnamed_addr #1 {
  %field.hash = call i32 @_tinygo_array_hash_f32(i32 %prev, ptr dereferenceable(16) %key, i32 16, ptr undef)
  %field.ptr1 = getelementptr inbounds nuw i8, ptr %key, i32 16
  %field.hash2 = call i32 @runtime.hashInterfacePtr(i32 %field.hash, ptr dereferenceable(8) %field.ptr1, i32 8, ptr undef) #4
  ret i32 %field.hash2
}

; Function Attrs: nounwind
define linkonce_odr i32 @_tinygo_array_hash_f32(i32 %prev, ptr readonly captures(none) %key, i32 range(i32 4, 2147483645) %size, ptr %context) unnamed_addr #1 {
entry:
  br label %loop

loop:                                             ; preds = %loop, %entry
  %offset.prev = phi i32 [ %size, %entry ], [ %elem.offset, %loop ]
  %hash.prev = phi i32 [ %prev, %entry ], [ %elem.hash, %loop ]
  %elem.offset = add nsw i32 %offset.prev, -4
  %elem.ptr = getelementptr inbounds i8, ptr %key, i32 %elem.offset
  %elem.hash = call i32 @runtime.hashFloat32Ptr(i32 %hash.prev, ptr dereferenceable(4) %elem.ptr, i32 4, ptr undef) #4
  %done = icmp eq i32 %elem.offset, 0
  br i1 %done, label %ret, label %loop

ret:                                              ; preds = %loop
  ret i32 %elem.hash
}

declare i32 @runtime.hashFloat32Ptr(i32, ptr, i32, ptr) #0

declare i32 @runtime.hashInterfacePtr(i32, ptr, i32, ptr) #0

; Function Attrs: nounwind
define linkonce_odr i1 @"_tinygo_cmp_24{0:[4]f32,16:itf}"(ptr readonly captures(none) %x, ptr readonly captures(none) %y, i32 %size, ptr %context) unnamed_addr #1 {
  %field.eq = call i1 @_tinygo_array_cmp_f32(ptr dereferenceable(16) %x, ptr dereferenceable(16) %y, i32 16, ptr undef)
  br i1 %field.eq, label %1, label %return

1:                                                ; preds = %0
  %x.field1 = getelementptr inbounds nuw i8, ptr %x, i32 16
  %y.field2 = getelementptr inbounds nuw i8, ptr %y, i32 16
  %field.eq3 = call i1 @runtime.memCompareInterface(ptr dereferenceable(8) %x.field1, ptr dereferenceable(8) %y.field2, i32 8, ptr undef) #4
  br label %return

return:                                           ; preds = %1, %0
  %eq = phi i1 [ false, %0 ], [ %field.eq3, %1 ]
  ret i1 %eq
}

; Function Attrs: nounwind
define linkonce_odr i1 @_tinygo_array_cmp_f32(ptr readonly captures(none) %x, ptr readonly captures(none) %y, i32 range(i32 4, 2147483645) %size, ptr %context) unnamed_addr #1 {
entry:
  br label %loop

loop:                                             ; preds = %next, %entry
  %offset = phi i32 [ 0, %entry ], [ %offset.next, %next ]
  %x.elem = getelementptr inbounds nuw i8, ptr %x, i32 %offset
  %y.elem = getelementptr inbounds nuw i8, ptr %y, i32 %offset
  %eq.elem = call i1 @runtime.memCompareFloat32(ptr dereferenceable(4) %x.elem, ptr dereferenceable(4) %y.elem, i32 4, ptr undef) #4
  br i1 %eq.elem, label %next, label %ret

next:                                             ; preds = %loop
  %offset.next = add nuw nsw i32 %offset, 4
  %done = icmp eq i32 %offset.next, %size
  br i1 %done, label %ret, label %loop

ret:                                              ; preds = %next, %loop
  ret i1 %eq.elem
}

declare i1 @runtime.memCompareFloat32(ptr, ptr, i32, ptr) #0

declare i1 @runtime.memCompareInterface(ptr, ptr, i32, ptr) #0

; Function Attrs: nounwind
define hidden { %main.aggVal, i1 } @main.getAgg(ptr dereferenceable_or_null(16) %m, [4 x float] %k.arr, ptr %k.itf.typecode, ptr %k.itf.value, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.get.key = alloca %main.aggKey, align 8
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.get.key)
  %k.arr.elt = extractvalue [4 x float] %k.arr, 0
  store float %k.arr.elt, ptr %hashmap.get.key, align 4
  %hashmap.get.key.repack3 = getelementptr inbounds nuw i8, ptr %hashmap.get.key, i32 4
  %k.arr.elt4 = extractvalue [4 x float] %k.arr, 1
  store float %k.arr.elt4, ptr %hashmap.get.key.repack3, align 4
  %hashmap.get.key.repack5 = getelementptr inbounds nuw i8, ptr %hashmap.get.key, i32 8
  %k.arr.elt6 = extractvalue [4 x float] %k.arr, 2
  store float %k.arr.elt6, ptr %hashmap.get.key.repack5, align 4
  %hashmap.get.key.repack7 = getelementptr inbounds nuw i8, ptr %hashmap.get.key, i32 12
  %k.arr.elt8 = extractvalue [4 x float] %k.arr, 3
  store float %k.arr.elt8, ptr %hashmap.get.key.repack7, align 4
  %hashmap.get.key.repack1 = getelementptr inbounds nuw i8, ptr %hashmap.get.key, i32 16
  store ptr %k.itf.typecode, ptr %hashmap.get.key.repack1, align 4
  %hashmap.get.key.repack1.repack9 = getelementptr inbounds nuw i8, ptr %hashmap.get.key, i32 20
  store ptr %k.itf.value, ptr %hashmap.get.key.repack1.repack9, align 4
  %hashmap.get.ptr = call ptr @runtime.hashmapGet(ptr %m, ptr nonnull @"runtime.mapLayout:map:{named:main.aggKey,named:main.aggVal}", ptr nonnull %hashmap.get.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.get.key)
  %hashmap.get.ok = icmp ne ptr %hashmap.get.ptr, null
  br i1 %hashmap.get.ok, label %hashmap.get.got, label %hashmap.get.after

hashmap.get.got:                                  ; preds = %entry
  %hashmap.get.load.unpack = load float, ptr %hashmap.get.ptr, align 4
  %0 = insertvalue %main.aggVal poison, float %hashmap.get.load.unpack, 0
  %hashmap.get.load.elt11 = getelementptr inbounds nuw i8, ptr %hashmap.get.ptr, i32 4
  %hashmap.get.load.unpack12 = load ptr, ptr %hashmap.get.load.elt11, align 4
  %hashmap.get.load13 = insertvalue %main.aggVal %0, ptr %hashmap.get.load.unpack12, 1
  br label %hashmap.get.after

hashmap.get.after:                                ; preds = %hashmap.get.got, %entry
  %hashmap.get.value = phi %main.aggVal [ zeroinitializer, %entry ], [ %hashmap.get.load13, %hashmap.get.got ]
  %1 = insertvalue { %main.aggVal, i1 } zeroinitializer, %main.aggVal %hashmap.get.value, 0
  %2 = insertvalue { %main.aggVal, i1 } %1, i1 %hashmap.get.ok, 1
  ret { %main.aggVal, i1 } %2
}

; Function Attrs: nounwind
define hidden void @main.setAgg(ptr dereferenceable_or_null(16) %m, [4 x float] %k.arr, ptr %k.itf.typecode, ptr %k.itf.value, float %v.a, ptr dereferenceable_or_null(4) %v.b, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.set.key = alloca %main.aggKey, align 8
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.set.key)
  %k.arr.elt = extractvalue [4 x float] %k.arr, 0
  store float %k.arr.elt, ptr %hashmap.set.key, align 4
  %hashmap.set.key.repack3 = getelementptr inbounds nuw i8, ptr %hashmap.set.key, i32 4
  %k.arr.elt4 = extractvalue [4 x float] %k.arr, 1
  store float %k.arr.elt4, ptr %hashmap.set.key.repack3, align 4
  %hashmap.set.key.repack5 = getelementptr inbounds nuw i8, ptr %hashmap.set.key, i32 8
  %k.arr.elt6 = extractvalue [4 x float] %k.arr, 2
  store float %k.arr.elt6, ptr %hashmap.set.key.repack5, align 4
  %hashmap.set.key.repack7 = getelementptr inbounds nuw i8, ptr %hashmap.set.key, i32 12
  %k.arr.elt8 = extractvalue [4 x float] %k.arr, 3
  store float %k.arr.elt8, ptr %hashmap.set.key.repack7, align 4
  %hashmap.set.key.repack1 = getelementptr inbounds nuw i8, ptr %hashmap.set.key, i32 16
  store ptr %k.itf.typecode, ptr %hashmap.set.key.repack1, align 4
  %hashmap.set.key.repack1.repack9 = getelementptr inbounds nuw i8, ptr %hashmap.set.key, i32 20
  store ptr %k.itf.value, ptr %hashmap.set.key.repack1.repack9, align 4
  %hashmap.set.ptr = call ptr @runtime.hashmapSet(ptr %m, ptr nonnull @"runtime.mapLayout:map:{named:main.aggKey,named:main.aggVal}", ptr nonnull %hashmap.set.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.set.key)
  store float %v.a, ptr %hashmap.set.ptr, align 4
  %hashmap.set.ptr.repack11 = getelementptr inbounds nuw i8, ptr %hashmap.set.ptr, i32 4
  store ptr %v.b, ptr %hashmap.set.ptr.repack11, align 4
  ret void
}

; Function Attrs: nounwind
define hidden void @main.deleteAgg(ptr dereferenceable_or_null(16) %m, [4 x float] %k.arr, ptr %k.itf.typecode, ptr %k.itf.value, ptr %context) unnamed_addr #1 {
entry:
  %hashmap.delete.key = alloca %main.aggKey, align 8
  call void @llvm.lifetime.start.p0(ptr nonnull %hashmap.delete.key)
  %k.arr.elt = extractvalue [4 x float] %k.arr, 0
  store float %k.arr.elt, ptr %hashmap.delete.key, align 4
  %hashmap.delete.key.repack3 = getelementptr inbounds nuw i8, ptr %hashmap.delete.key, i32 4
  %k.arr.elt4 = extractvalue [4 x float] %k.arr, 1
  store float %k.arr.elt4, ptr %hashmap.delete.key.repack3, align 4
  %hashmap.delete.key.repack5 = getelementptr inbounds nuw i8, ptr %hashmap.delete.key, i32 8
  %k.arr.elt6 = extractvalue [4 x float] %k.arr, 2
  store float %k.arr.elt6, ptr %hashmap.delete.key.repack5, align 4
  %hashmap.delete.key.repack7 = getelementptr inbounds nuw i8, ptr %hashmap.delete.key, i32 12
  %k.arr.elt8 = extractvalue [4 x float] %k.arr, 3
  store float %k.arr.elt8, ptr %hashmap.delete.key.repack7, align 4
  %hashmap.delete.key.repack1 = getelementptr inbounds nuw i8, ptr %hashmap.delete.key, i32 16
  store ptr %k.itf.typecode, ptr %hashmap.delete.key.repack1, align 4
  %hashmap.delete.key.repack1.repack9 = getelementptr inbounds nuw i8, ptr %hashmap.delete.key, i32 20
  store ptr %k.itf.value, ptr %hashmap.delete.key.repack1.repack9, align 4
  call void @runtime.hashmapDelete(ptr %m, ptr nonnull @"runtime.mapLayout:map:{named:main.aggKey,named:main.aggVal}", ptr nonnull %hashmap.delete.key, ptr undef) #4
  call void @llvm.lifetime.end.p0(ptr nonnull %hashmap.delete.key)
  ret void
}

; Function Attrs: nounwind
define hidden { %main.aggKey, %main.aggVal } @main.iterAgg(ptr dereferenceable_or_null(16) %m, ptr %context) unnamed_addr #1 {
entry:
  %range.it = alloca %"internal/hashmap.Iterator", align 8
  %stackalloc = alloca i8, align 1
  call void @llvm.lifetime.start.p0(ptr nonnull %range.it)
  store %"internal/hashmap.Iterator" zeroinitializer, ptr %range.it, align 4
  br label %rangeiter.loop

rangeiter.loop:                                   ; preds = %rangeiter.body, %entry
  %0 = phi %main.aggKey [ zeroinitializer, %entry ], [ %hashmap.next.key, %rangeiter.body ]
  %1 = phi %main.aggVal [ zeroinitializer, %entry ], [ %hashmap.next.value, %rangeiter.body ]
  %2 = extractvalue %main.aggVal %1, 1
  call void @runtime.trackPointer(ptr %2, ptr nonnull %stackalloc, ptr undef) #4
  %3 = extractvalue %main.aggKey %0, 1
  %4 = extractvalue %runtime._interface %3, 0
  call void @runtime.trackPointer(ptr %4, ptr nonnull %stackalloc, ptr undef) #4
  %5 = extractvalue %runtime._interface %3, 1
  call void @runtime.trackPointer(ptr %5, ptr nonnull %stackalloc, ptr undef) #4
  %hashmap.next = call { ptr, ptr } @runtime.hashmapNext(ptr %m, ptr nonnull @"runtime.mapLayout:map:{named:main.aggKey,named:main.aggVal}", ptr nonnull %range.it, ptr undef) #4
  %hashmap.next.key.ptr = extractvalue { ptr, ptr } %hashmap.next, 0
  %hashmap.next.ok.not = icmp eq ptr %hashmap.next.key.ptr, null
  br i1 %hashmap.next.ok.not, label %hashmap.next.after, label %hashmap.next.load

hashmap.next.load:                                ; preds = %rangeiter.loop
  %hashmap.next.key.load.unpack.unpack = load float, ptr %hashmap.next.key.ptr, align 4
  %6 = insertvalue [4 x float] poison, float %hashmap.next.key.load.unpack.unpack, 0
  %hashmap.next.key.load.unpack.elt4 = getelementptr inbounds nuw i8, ptr %hashmap.next.key.ptr, i32 4
  %hashmap.next.key.load.unpack.unpack5 = load float, ptr %hashmap.next.key.load.unpack.elt4, align 4
  %7 = insertvalue [4 x float] %6, float %hashmap.next.key.load.unpack.unpack5, 1
  %hashmap.next.key.load.unpack.elt6 = getelementptr inbounds nuw i8, ptr %hashmap.next.key.ptr, i32 8
  %hashmap.next.key.load.unpack.unpack7 = load float, ptr %hashmap.next.key.load.unpack.elt6, align 4
  %8 = insertvalue [4 x float] %7, float %hashmap.next.key.load.unpack.unpack7, 2
  %hashmap.next.key.load.unpack.elt8 = getelementptr inbounds nuw i8, ptr %hashmap.next.key.ptr, i32 12
  %hashmap.next.key.load.unpack.unpack9 = load float, ptr %hashmap.next.key.load.unpack.elt8, align 4
  %hashmap.next.key.load.unpack10 = insertvalue [4 x float] %8, float %hashmap.next.key.load.unpack.unpack9, 3
  %9 = insertvalue %main.aggKey poison, [4 x float] %hashmap.next.key.load.unpack10, 0
  %hashmap.next.key.load.elt1 = getelementptr inbounds nuw i8, ptr %hashmap.next.key.ptr, i32 16
  %hashmap.next.key.load.unpack2.unpack = load ptr, ptr %hashmap.next.key.load.elt1, align 4
  %10 = insertvalue %runtime._interface poison, ptr %hashmap.next.key.load.unpack2.unpack, 0
  %hashmap.next.key.load.unpack2.elt11 = getelementptr inbounds nuw i8, ptr %hashmap.next.key.ptr, i32 20
  %hashmap.next.key.load.unpack2.unpack12 = load ptr, ptr %hashmap.next.key.load.unpack2.elt11, align 4
  %hashmap.next.key.load.unpack213 = insertvalue %runtime._interface %10, ptr %hashmap.next.key.load.unpack2.unpack12, 1
  %hashmap.next.key.load3 = insertvalue %main.aggKey %9, %runtime._interface %hashmap.next.key.load.unpack213, 1
  %hashmap.next.value.ptr = extractvalue { ptr, ptr } %hashmap.next, 1
  %hashmap.next.value.load.unpack = load float, ptr %hashmap.next.value.ptr, align 4
  %11 = insertvalue %main.aggVal poison, float %hashmap.next.value.load.unpack, 0
  %hashmap.next.value.load.elt14 = getelementptr inbounds nuw i8, ptr %hashmap.next.value.ptr, i32 4
  %hashmap.next.value.load.unpack15 = load ptr, ptr %hashmap.next.value.load.elt14, align 4
  %hashmap.next.value.load16 = insertvalue %main.aggVal %11, ptr %hashmap.next.value.load.unpack15, 1
  br label %hashmap.next.after

hashmap.next.after:                               ; preds = %hashmap.next.load, %rangeiter.loop
  %hashmap.next.key = phi %main.aggKey [ zeroinitializer, %rangeiter.loop ], [ %hashmap.next.key.load3, %hashmap.next.load ]
  %hashmap.next.value = phi %main.aggVal [ zeroinitializer, %rangeiter.loop ], [ %hashmap.next.value.load16, %hashmap.next.load ]
  %12 = extractvalue %main.aggKey %hashmap.next.key, 1
  %13 = extractvalue %runtime._interface %12, 0
  call void @runtime.trackPointer(ptr %13, ptr nonnull %stackalloc, ptr undef) #4
  %14 = extractvalue %runtime._interface %12, 1
  call void @runtime.trackPointer(ptr %14, ptr nonnull %stackalloc, ptr undef) #4
  %15 = extractvalue %main.aggVal %hashmap.next.value, 1
  call void @runtime.trackPointer(ptr %15, ptr nonnull %stackalloc, ptr undef) #4
  br i1 %hashmap.next.ok.not, label %rangeiter.done, label %rangeiter.body

rangeiter.body:                                   ; preds = %hashmap.next.after
  br label %rangeiter.loop

rangeiter.done:                                   ; preds = %hashmap.next.after
  %16 = insertvalue { %main.aggKey, %main.aggVal } zeroinitializer, %main.aggKey %0, 0
  %17 = insertvalue { %main.aggKey, %main.aggVal } %16, %main.aggVal %1, 1
  ret { %main.aggKey, %main.aggVal } %17
}

; Function Attrs: nounwind
define hidden { ptr, ptr } @main.collisionRegression(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = call ptr @runtime.hashmapMake(ptr nonnull @"runtime.mapLayout:map:{named:main.collisionA,struct:{}}", i32 8, ptr undef) #4
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #4
  %1 = call ptr @runtime.hashmapMake(ptr nonnull @"runtime.mapLayout:map:{named:main.collisionB,struct:{}}", i32 8, ptr undef) #4
  call void @runtime.trackPointer(ptr %1, ptr nonnull %stackalloc, ptr undef) #4
  %2 = insertvalue { ptr, ptr } zeroinitializer, ptr %0, 0
  %3 = insertvalue { ptr, ptr } %2, ptr %1, 1
  ret { ptr, ptr } %3
}

declare i32 @runtime.hashNothing(i32, ptr, i32, ptr) #0

declare i1 @runtime.memCompareNop(ptr, ptr, i32, ptr) #0

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { nocallback nofree nosync nounwind willreturn memory(argmem: readwrite) }
attributes #3 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "tinygo-writes-args-only" }
attributes #4 = { nounwind }
