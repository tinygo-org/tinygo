; ModuleID = 'slice.go'
source_filename = "slice.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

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
define hidden i32 @main.sliceLen(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, ptr %context) unnamed_addr #1 {
entry:
  ret i32 %ints.len
}

; Function Attrs: nounwind
define hidden i32 @main.sliceCap(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, ptr %context) unnamed_addr #1 {
entry:
  ret i32 %ints.cap
}

; Function Attrs: nounwind
define hidden i32 @main.sliceElement(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, i32 %index, ptr %context) unnamed_addr #1 {
entry:
  %.not = icmp ult i32 %index, %ints.len
  br i1 %.not, label %lookup.next, label %lookup.throw

lookup.next:                                      ; preds = %entry
  %0 = getelementptr inbounds i32, ptr %ints.data, i32 %index
  %1 = load i32, ptr %0, align 4
  ret i32 %1

lookup.throw:                                     ; preds = %entry
  call void @runtime.lookupPanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %lookup.throw
  ret i32 undef
}

declare void @runtime.lookupPanic(ptr) #2

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.sliceAppendValues(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %varargs = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  call void @runtime.trackPointer(ptr nonnull %varargs, ptr nonnull %stackalloc, ptr undef) #7
  store i32 1, ptr %varargs, align 4
  %0 = getelementptr inbounds nuw i8, ptr %varargs, i32 4
  store i32 2, ptr %0, align 4
  %1 = getelementptr inbounds nuw i8, ptr %varargs, i32 8
  store i32 3, ptr %1, align 4
  %append.new = call { ptr, i32, i32 } @runtime.sliceAppend(ptr %ints.data, ptr nonnull %varargs, i32 %ints.len, i32 %ints.cap, i32 3, i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  %append.newPtr = extractvalue { ptr, i32, i32 } %append.new, 0
  %append.newLen = extractvalue { ptr, i32, i32 } %append.new, 1
  %append.newCap = extractvalue { ptr, i32, i32 } %append.new, 2
  %2 = insertvalue { ptr, i32, i32 } undef, ptr %append.newPtr, 0
  %3 = insertvalue { ptr, i32, i32 } %2, i32 %append.newLen, 1
  %4 = insertvalue { ptr, i32, i32 } %3, i32 %append.newCap, 2
  call void @runtime.trackPointer(ptr %append.newPtr, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %4
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc(i32, ptr, ptr) #3

declare { ptr, i32, i32 } @runtime.sliceAppend(ptr, ptr readonly captures(none), i32 range(i32 0, -2147483648), i32 range(i32 0, -2147483648), i32 range(i32 0, -2147483648), i32, ptr, ptr) #0

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.sliceAppendSlice(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, ptr %added.data, i32 range(i32 0, 536870912) %added.len, i32 range(i32 0, 536870912) %added.cap, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %append.new = call { ptr, i32, i32 } @runtime.sliceAppend(ptr %ints.data, ptr %added.data, i32 %ints.len, i32 %ints.cap, i32 %added.len, i32 4, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  %append.newPtr = extractvalue { ptr, i32, i32 } %append.new, 0
  %append.newLen = extractvalue { ptr, i32, i32 } %append.new, 1
  %append.newCap = extractvalue { ptr, i32, i32 } %append.new, 2
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %append.newPtr, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %append.newLen, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %append.newCap, 2
  call void @runtime.trackPointer(ptr %append.newPtr, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %2
}

; Function Attrs: nounwind
define hidden i32 @main.sliceCopy(ptr %dst.data, i32 range(i32 0, 536870912) %dst.len, i32 range(i32 0, 536870912) %dst.cap, ptr %src.data, i32 range(i32 0, 536870912) %src.len, i32 range(i32 0, 536870912) %src.cap, ptr %context) unnamed_addr #1 {
entry:
  %copy.n = call i32 @llvm.umin.i32(i32 %dst.len, i32 %src.len)
  %copy.size = shl nuw nsw i32 %copy.n, 2
  call void @llvm.memmove.p0.p0.i32(ptr align 4 %dst.data, ptr align 4 %src.data, i32 %copy.size, i1 false)
  ret i32 %copy.n
}

; Function Attrs: nocallback nocreateundeforpoison nofree nosync nounwind speculatable willreturn memory(none)
declare i32 @llvm.umin.i32(i32, i32) #4

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: readwrite)
declare void @llvm.memmove.p0.p0.i32(ptr writeonly captures(none), ptr readonly captures(none), i32, i1 immarg) #5

; Function Attrs: nounwind
define hidden void @main.sliceFrom(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, i32 %low, ptr %context) unnamed_addr #1 {
entry:
  %slice.lowhigh = icmp ugt i32 %low, %ints.len
  br i1 %slice.lowhigh, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  ret void

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret void
}

declare void @runtime.slicePanic(ptr) #2

; Function Attrs: nounwind
define hidden void @main.sliceRange(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, i32 %low, i32 %high, ptr %context) unnamed_addr #1 {
entry:
  %slice.lowhigh = icmp ugt i32 %low, %high
  %slice.highmax = icmp ugt i32 %high, %ints.cap
  %slice.lowmax = or i1 %slice.lowhigh, %slice.highmax
  br i1 %slice.lowmax, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  ret void

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret void
}

; Function Attrs: nounwind
define hidden void @main.sliceRangeMax(ptr %ints.data, i32 range(i32 0, 536870912) %ints.len, i32 range(i32 0, 536870912) %ints.cap, i32 %low, i32 %high, i32 %max, ptr %context) unnamed_addr #1 {
entry:
  %slice.lowhigh = icmp ugt i32 %low, %high
  %slice.highmax = icmp ugt i32 %high, %max
  %slice.lowmax = or i1 %slice.lowhigh, %slice.highmax
  %slice.maxcap = icmp ugt i32 %max, %ints.cap
  %slice.lowcap = or i1 %slice.lowmax, %slice.maxcap
  br i1 %slice.lowcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  ret void

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret void
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.makeByteSlice(i32 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %slice.maxcap = icmp slt i32 %len, 0
  br i1 %slice.maxcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %makeslice.buf = call align 1 ptr @runtime.alloc(i32 %len, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %makeslice.buf, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %len, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %len, 2
  call void @runtime.trackPointer(ptr nonnull %makeslice.buf, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.makeInt16Slice(i32 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %slice.maxcap = icmp ugt i32 %len, 1073741823
  br i1 %slice.maxcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %makeslice.cap = shl nuw nsw i32 %len, 1
  %makeslice.buf = call align 2 ptr @runtime.alloc(i32 %makeslice.cap, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %makeslice.buf, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %len, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %len, 2
  call void @runtime.trackPointer(ptr nonnull %makeslice.buf, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.makeArraySlice(i32 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %slice.maxcap = icmp ugt i32 %len, 715827882
  br i1 %slice.maxcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %makeslice.cap = mul nuw i32 %len, 3
  %makeslice.buf = call align 1 ptr @runtime.alloc(i32 %makeslice.cap, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %makeslice.buf, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %len, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %len, 2
  call void @runtime.trackPointer(ptr nonnull %makeslice.buf, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.makeInt32Slice(i32 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %slice.maxcap = icmp ugt i32 %len, 536870911
  br i1 %slice.maxcap, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %makeslice.cap = shl nuw nsw i32 %len, 2
  %makeslice.buf = call align 4 ptr @runtime.alloc(i32 %makeslice.cap, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %makeslice.buf, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %len, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %len, 2
  call void @runtime.trackPointer(ptr nonnull %makeslice.buf, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden ptr @main.Add32(ptr %p, i32 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = getelementptr i8, ptr %p, i32 %len
  call void @runtime.trackPointer(ptr %0, ptr nonnull %stackalloc, ptr undef) #7
  ret ptr %0
}

; Function Attrs: nounwind
define hidden ptr @main.Add64(ptr %p, i64 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = trunc i64 %len to i32
  %1 = getelementptr i8, ptr %p, i32 %0
  call void @runtime.trackPointer(ptr %1, ptr nonnull %stackalloc, ptr undef) #7
  ret ptr %1
}

; Function Attrs: nounwind
define hidden ptr @main.SliceToArray(ptr %s.data, i32 range(i32 0, 536870912) %s.len, i32 range(i32 0, 536870912) %s.cap, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp samesign ult i32 %s.len, 4
  br i1 %0, label %slicetoarray.throw, label %slicetoarray.next

slicetoarray.next:                                ; preds = %entry
  ret ptr %s.data

slicetoarray.throw:                               ; preds = %entry
  call void @runtime.sliceToArrayPointerPanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slicetoarray.throw
  ret ptr undef
}

declare void @runtime.sliceToArrayPointerPanic(ptr) #2

; Function Attrs: nounwind
define hidden ptr @main.SliceToArrayConst(ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %makeslice = call align 4 dereferenceable(24) ptr @runtime.alloc(i32 24, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #7
  call void @runtime.trackPointer(ptr nonnull %makeslice, ptr nonnull %stackalloc, ptr undef) #7
  br i1 false, label %slicetoarray.throw, label %slicetoarray.next

slicetoarray.next:                                ; preds = %entry
  ret ptr %makeslice

slicetoarray.throw:                               ; preds = %entry
  br label %unwind.return

unwind.return:                                    ; preds = %slicetoarray.throw
  ret ptr undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.SliceInt(ptr dereferenceable_or_null(4) %ptr, i32 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = icmp ugt i32 %len, 536870911
  %1 = icmp eq ptr %ptr, null
  %2 = icmp ne i32 %len, 0
  %3 = and i1 %1, %2
  %4 = or i1 %3, %0
  br i1 %4, label %unsafe.Slice.throw, label %unsafe.Slice.next

unsafe.Slice.next:                                ; preds = %entry
  %5 = insertvalue { ptr, i32, i32 } undef, ptr %ptr, 0
  %6 = insertvalue { ptr, i32, i32 } %5, i32 %len, 1
  %7 = insertvalue { ptr, i32, i32 } %6, i32 %len, 2
  call void @runtime.trackPointer(ptr %ptr, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %7

unsafe.Slice.throw:                               ; preds = %entry
  call void @runtime.unsafeSlicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %unsafe.Slice.throw
  ret { ptr, i32, i32 } undef
}

declare void @runtime.unsafeSlicePanic(ptr) #2

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.SliceUint16(ptr dereferenceable_or_null(1) %ptr, i16 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = icmp eq ptr %ptr, null
  %1 = icmp ne i16 %len, 0
  %2 = and i1 %0, %1
  br i1 %2, label %unsafe.Slice.throw, label %unsafe.Slice.next

unsafe.Slice.next:                                ; preds = %entry
  %3 = zext i16 %len to i32
  %4 = insertvalue { ptr, i32, i32 } undef, ptr %ptr, 0
  %5 = insertvalue { ptr, i32, i32 } %4, i32 %3, 1
  %6 = insertvalue { ptr, i32, i32 } %5, i32 %3, 2
  call void @runtime.trackPointer(ptr %ptr, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %6

unsafe.Slice.throw:                               ; preds = %entry
  call void @runtime.unsafeSlicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %unsafe.Slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.SliceUint64(ptr dereferenceable_or_null(4) %ptr, i64 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = icmp ugt i64 %len, 536870911
  %1 = icmp eq ptr %ptr, null
  %2 = icmp ne i64 %len, 0
  %3 = and i1 %1, %2
  %4 = or i1 %3, %0
  br i1 %4, label %unsafe.Slice.throw, label %unsafe.Slice.next

unsafe.Slice.next:                                ; preds = %entry
  %5 = trunc nuw i64 %len to i32
  %6 = insertvalue { ptr, i32, i32 } undef, ptr %ptr, 0
  %7 = insertvalue { ptr, i32, i32 } %6, i32 %5, 1
  %8 = insertvalue { ptr, i32, i32 } %7, i32 %5, 2
  call void @runtime.trackPointer(ptr %ptr, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %8

unsafe.Slice.throw:                               ; preds = %entry
  call void @runtime.unsafeSlicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %unsafe.Slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.SliceInt64(ptr dereferenceable_or_null(4) %ptr, i64 %len, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %0 = icmp ugt i64 %len, 536870911
  %1 = icmp eq ptr %ptr, null
  %2 = icmp ne i64 %len, 0
  %3 = and i1 %1, %2
  %4 = or i1 %3, %0
  br i1 %4, label %unsafe.Slice.throw, label %unsafe.Slice.next

unsafe.Slice.next:                                ; preds = %entry
  %5 = trunc nuw i64 %len to i32
  %6 = insertvalue { ptr, i32, i32 } undef, ptr %ptr, 0
  %7 = insertvalue { ptr, i32, i32 } %6, i32 %5, 1
  %8 = insertvalue { ptr, i32, i32 } %7, i32 %5, 2
  call void @runtime.trackPointer(ptr %ptr, ptr nonnull %stackalloc, ptr undef) #7
  ret { ptr, i32, i32 } %8

unsafe.Slice.throw:                               ; preds = %entry
  call void @runtime.unsafeSlicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %unsafe.Slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.SliceAfterLenGuard(ptr %p.data, i32 range(i32 0, -2147483648) %p.len, i32 range(i32 0, -2147483648) %p.cap, ptr %context) unnamed_addr #1 {
entry:
  %0 = icmp samesign ugt i32 %p.len, 3
  br i1 %0, label %if.then, label %if.done

if.then:                                          ; preds = %entry
  %1 = icmp samesign ule i32 %p.len, %p.cap
  call void @llvm.assume(i1 %1), !tinygo.lencap !0
  %slice.highmax = icmp samesign ult i32 %p.cap, 4
  br i1 %slice.highmax, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %if.then
  %2 = insertvalue { ptr, i32, i32 } undef, ptr %p.data, 0
  %3 = insertvalue { ptr, i32, i32 } %2, i32 4, 1
  %4 = insertvalue { ptr, i32, i32 } %3, i32 %p.cap, 2
  ret { ptr, i32, i32 } %4

if.done:                                          ; preds = %entry
  ret { ptr, i32, i32 } zeroinitializer

slice.throw:                                      ; preds = %if.then
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

; Function Attrs: nocallback nofree nosync nounwind willreturn memory(inaccessiblemem: write)
declare void @llvm.assume(i1 noundef) #6

; Function Attrs: nounwind
define hidden { ptr, i32, i32 } @main.SliceWithoutLenUse(ptr %p.data, i32 range(i32 0, -2147483648) %p.len, i32 range(i32 0, -2147483648) %p.cap, i32 %n, ptr %context) unnamed_addr #1 {
entry:
  %slice.highmax = icmp ugt i32 %n, %p.cap
  br i1 %slice.highmax, label %slice.throw, label %slice.next

slice.next:                                       ; preds = %entry
  %0 = insertvalue { ptr, i32, i32 } undef, ptr %p.data, 0
  %1 = insertvalue { ptr, i32, i32 } %0, i32 %n, 1
  %2 = insertvalue { ptr, i32, i32 } %1, i32 %p.cap, 2
  ret { ptr, i32, i32 } %2

slice.throw:                                      ; preds = %entry
  call void @runtime.slicePanic(ptr undef) #7
  br label %unwind.return

unwind.return:                                    ; preds = %slice.throw
  ret { ptr, i32, i32 } undef
}

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "tinygo-noheap" }
attributes #3 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #4 = { nocallback nocreateundeforpoison nofree nosync nounwind speculatable willreturn memory(none) }
attributes #5 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }
attributes #6 = { nocallback nofree nosync nounwind willreturn memory(inaccessiblemem: write) }
attributes #7 = { nounwind }

!0 = !{}
