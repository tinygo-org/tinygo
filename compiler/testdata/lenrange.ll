; ModuleID = 'lenrange.go'
source_filename = "lenrange.go"
target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"
target triple = "wasm32-unknown-wasip1"

%main.sliceField = type { { ptr, i32, i32 }, i32 }

@tinygo.indirect-abi = appending global [1 x ptr] [ptr @main.indirectResult]
@llvm.used = appending global [2 x ptr] [ptr @main.indirectResult, ptr @exportedArgs], section "llvm.metadata"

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
define hidden i32 @"(main.byteSlice).size"(ptr %s.data, i32 range(i32 0, -2147483648) %s.len, i32 range(i32 0, -2147483648) %s.cap, ptr %context) unnamed_addr #1 {
entry:
  ret i32 %s.len
}

; Function Attrs: nounwind
define hidden i32 @main.sliceArgs(ptr %s.data, i32 range(i32 0, -2147483648) %s.len, i32 range(i32 0, -2147483648) %s.cap, i32 %n, ptr %context) unnamed_addr #1 {
entry:
  %0 = add nuw i32 %s.len, %s.cap
  %1 = add i32 %0, %n
  ret i32 %1
}

; Function Attrs: nounwind
define hidden i32 @main.stringArg(ptr readonly %s.data, i32 range(i32 0, -2147483648) %s.len, ptr %context) unnamed_addr #1 {
entry:
  ret i32 %s.len
}

; Function Attrs: nounwind
define hidden i32 @main.wideArgs(ptr %s.data, i32 range(i32 0, 536870912) %s.len, i32 range(i32 0, 536870912) %s.cap, ptr %context) unnamed_addr #1 {
entry:
  %0 = add nuw nsw i32 %s.len, %s.cap
  ret i32 %0
}

; Function Attrs: nounwind
define hidden i32 @main.namedArgs(ptr %s.data, i32 range(i32 0, -2147483648) %s.len, i32 range(i32 0, -2147483648) %s.cap, ptr readonly %text.data, i32 range(i32 0, -2147483648) %text.len, ptr %context) unnamed_addr #1 {
entry:
  %0 = add nuw i32 %s.len, %s.cap
  %1 = add i32 %0, %text.len
  ret i32 %1
}

; Function Attrs: nounwind
define hidden i32 @main.nestedArg(ptr readonly %s.text.data, i32 range(i32 0, -2147483648) %s.text.len, i32 %s.n, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %s = call align 4 dereferenceable(12) ptr @runtime.alloc(i32 12, ptr nonnull inttoptr (i32 71 to ptr), ptr undef) #5
  call void @runtime.trackPointer(ptr nonnull %s, ptr nonnull %stackalloc, ptr undef) #5
  store ptr %s.text.data, ptr %s, align 4
  %s.repack3 = getelementptr inbounds nuw i8, ptr %s, i32 4
  store i32 %s.text.len, ptr %s.repack3, align 4
  %s.repack1 = getelementptr inbounds nuw i8, ptr %s, i32 8
  store i32 %s.n, ptr %s.repack1, align 4
  call void @runtime.trackPointer(ptr %s.text.data, ptr nonnull %stackalloc, ptr undef) #5
  %0 = add i32 %s.text.len, %s.n
  ret i32 %0
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc(i32, ptr, ptr) #2

; Function Attrs: nounwind
define hidden i32 @main.unexpandedArg(%main.sliceField %s, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %s1 = call align 4 dereferenceable(16) ptr @runtime.alloc(i32 16, ptr nonnull inttoptr (i32 73 to ptr), ptr undef) #5
  call void @runtime.trackPointer(ptr nonnull %s1, ptr nonnull %stackalloc, ptr undef) #5
  %s.elt = extractvalue %main.sliceField %s, 0
  %s.elt.elt = extractvalue { ptr, i32, i32 } %s.elt, 0
  store ptr %s.elt.elt, ptr %s1, align 4
  %s1.repack4 = getelementptr inbounds nuw i8, ptr %s1, i32 4
  %s.elt.elt5 = extractvalue { ptr, i32, i32 } %s.elt, 1
  store i32 %s.elt.elt5, ptr %s1.repack4, align 4
  %s1.repack6 = getelementptr inbounds nuw i8, ptr %s1, i32 8
  %s.elt.elt7 = extractvalue { ptr, i32, i32 } %s.elt, 2
  store i32 %s.elt.elt7, ptr %s1.repack6, align 4
  %s1.repack2 = getelementptr inbounds nuw i8, ptr %s1, i32 12
  %s.elt3 = extractvalue %main.sliceField %s, 1
  store i32 %s.elt3, ptr %s1.repack2, align 4
  %.unpack = load ptr, ptr %s1, align 4
  %.elt8 = getelementptr inbounds nuw i8, ptr %s1, i32 4
  %.unpack9 = load i32, ptr %.elt8, align 4
  call void @runtime.trackPointer(ptr %.unpack, ptr nonnull %stackalloc, ptr undef) #5
  %0 = add i32 %.unpack9, %s.elt3
  ret i32 %0
}

; Function Attrs: nounwind
define hidden i32 @main.ordinaryFields(i32 %s.len, i32 %s.cap, ptr %context) unnamed_addr #1 {
entry:
  %stackalloc = alloca i8, align 1
  %s = call align 4 dereferenceable(8) ptr @runtime.alloc(i32 8, ptr nonnull inttoptr (i32 3 to ptr), ptr undef) #5
  call void @runtime.trackPointer(ptr nonnull %s, ptr nonnull %stackalloc, ptr undef) #5
  store i32 %s.len, ptr %s, align 4
  %s.repack1 = getelementptr inbounds nuw i8, ptr %s, i32 4
  store i32 %s.cap, ptr %s.repack1, align 4
  %0 = add i32 %s.len, %s.cap
  ret i32 %0
}

; Function Attrs: nounwind
define hidden void @main.indirectResult(ptr captures(none) dereferenceable_or_null(1025) %return, ptr %s.data, i32 range(i32 0, -2147483648) %s.len, i32 range(i32 0, -2147483648) %s.cap, ptr %context) unnamed_addr #1 {
entry:
  call void @llvm.memset.p0.i32(ptr noundef nonnull align 1 dereferenceable(1025) %return, i8 0, i32 1025, i1 false)
  ret void
}

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: write)
declare void @llvm.memset.p0.i32(ptr writeonly captures(none), i8, i32, i1 immarg) #3

; Function Attrs: nounwind
define hidden i32 @main.receiverArg(ptr %s.data, i32 range(i32 0, -2147483648) %s.len, i32 range(i32 0, -2147483648) %s.cap, ptr %context) unnamed_addr #1 {
entry:
  %0 = call i32 @"(main.byteSlice).size"(ptr %s.data, i32 %s.len, i32 %s.cap, ptr undef)
  ret i32 %0
}

; Function Attrs: nounwind
define i32 @exportedArgs(ptr captures(none) %s.data, i32 %s.len, i32 %s.cap, ptr readonly captures(none) %text.data, i32 %text.len) #4 {
entry:
  %0 = add i32 %s.len, %s.cap
  %1 = add i32 %0, %text.len
  ret i32 %1
}

attributes #0 = { "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #1 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #2 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" }
attributes #3 = { nocallback nofree nounwind willreturn memory(argmem: write) }
attributes #4 = { nounwind "target-features"="+bulk-memory,+bulk-memory-opt,+call-indirect-overlong,+mutable-globals,+nontrapping-fptoint,+sign-ext,-multivalue,-reference-types" "wasm-export-name"="exportedArgs" }
attributes #5 = { nounwind }
