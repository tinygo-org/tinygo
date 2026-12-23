; ModuleID = 'lenrange.go'
source_filename = "lenrange.go"
target datalayout = "e-P1-p:16:8-i8:8-i16:8-i32:8-i64:8-f32:8-f64:8-n8:16-a:8"
target triple = "avr"

%main.sliceField = type { { ptr, i16, i16 }, i32 }

@llvm.used = appending global [1 x ptr] [ptr addrspacecast (ptr addrspace(1) @main.indirectResult to ptr)], section "llvm.metadata"
@tinygo.indirect-abi = appending global [1 x ptr] [ptr addrspacecast (ptr addrspace(1) @main.indirectResult to ptr)]

; Function Attrs: nounwind
define internal void @"main.init$vars"(ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  ret void
}

; Function Attrs: nounwind
define hidden void @main.init(ptr %0) unnamed_addr addrspace(1) #0 {
entry:
  call addrspace(1) void @"main.init$vars"(ptr undef)
  ret void
}

; Function Attrs: nounwind
define hidden i32 @"(main.byteSlice).size"(ptr %s.data, i16 %s.len, i16 %s.cap, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %len.int = zext i16 %s.len to i32
  ret i32 %len.int
}

; Function Attrs: nounwind
define hidden i32 @main.sliceArgs(ptr %s.data, i16 %s.len, i16 %s.cap, i32 %n, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %len.int = zext i16 %s.len to i32
  %len.int1 = zext i16 %s.cap to i32
  %0 = add nuw nsw i32 %len.int, %len.int1
  %1 = add i32 %0, %n
  ret i32 %1
}

; Function Attrs: nounwind
define hidden i32 @main.stringArg(ptr readonly %s.data, i16 %s.len, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %len.int = zext i16 %s.len to i32
  ret i32 %len.int
}

; Function Attrs: nounwind
define hidden i32 @main.wideArgs(ptr %s.data, i16 range(i16 0, 16384) %s.len, i16 range(i16 0, 16384) %s.cap, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %narrow = add nuw nsw i16 %s.len, %s.cap
  %0 = zext nneg i16 %narrow to i32
  ret i32 %0
}

; Function Attrs: nounwind
define hidden i32 @main.namedArgs(ptr %s.data, i16 %s.len, i16 %s.cap, ptr readonly %text.data, i16 %text.len, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %len.int = zext i16 %s.len to i32
  %len.int1 = zext i16 %s.cap to i32
  %0 = add nuw nsw i32 %len.int, %len.int1
  %len.int3 = zext i16 %text.len to i32
  %1 = add nuw nsw i32 %0, %len.int3
  ret i32 %1
}

; Function Attrs: nounwind
define hidden i32 @main.nestedArg(ptr readonly %s.text.data, i16 %s.text.len, i32 %s.n, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %len.int = zext i16 %s.text.len to i32
  %0 = add i32 %s.n, %len.int
  ret i32 %0
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc(i16, ptr, ptr) addrspace(1) #1

; Function Attrs: nounwind
define hidden i32 @main.unexpandedArg(%main.sliceField %s, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %s1 = call align 1 dereferenceable(10) addrspace(1) ptr @runtime.alloc(i16 10, ptr nonnull inttoptr (i16 53 to ptr), ptr undef) #0
  %s.elt = extractvalue %main.sliceField %s, 0
  %s.elt.elt = extractvalue { ptr, i16, i16 } %s.elt, 0
  store ptr %s.elt.elt, ptr %s1, align 1
  %s1.repack4 = getelementptr inbounds nuw i8, ptr %s1, i16 2
  %s.elt.elt5 = extractvalue { ptr, i16, i16 } %s.elt, 1
  store i16 %s.elt.elt5, ptr %s1.repack4, align 1
  %s1.repack6 = getelementptr inbounds nuw i8, ptr %s1, i16 4
  %s.elt.elt7 = extractvalue { ptr, i16, i16 } %s.elt, 2
  store i16 %s.elt.elt7, ptr %s1.repack6, align 1
  %s1.repack2 = getelementptr inbounds nuw i8, ptr %s1, i16 6
  %s.elt3 = extractvalue %main.sliceField %s, 1
  store i32 %s.elt3, ptr %s1.repack2, align 1
  %.elt8 = getelementptr inbounds nuw i8, ptr %s1, i16 2
  %.unpack9 = load i16, ptr %.elt8, align 1
  %len.int = zext i16 %.unpack9 to i32
  %0 = add i32 %s.elt3, %len.int
  ret i32 %0
}

; Function Attrs: nounwind
define hidden i32 @main.ordinaryFields(i32 %s.len, i32 %s.cap, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %0 = add i32 %s.len, %s.cap
  ret i32 %0
}

; Function Attrs: nounwind
define hidden void @main.indirectResult(ptr captures(none) dereferenceable_or_null(1025) %return, ptr %s.data, i16 %s.len, i16 %s.cap, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  call addrspace(1) void @llvm.memset.p0.i16(ptr noundef nonnull align 1 dereferenceable(1025) %return, i8 0, i16 1025, i1 false)
  ret void
}

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: write)
declare void @llvm.memset.p0.i16(ptr writeonly captures(none), i8, i16, i1 immarg) addrspace(1) #2

; Function Attrs: nounwind
define hidden i32 @main.receiverArg(ptr %s.data, i16 %s.len, i16 %s.cap, ptr %context) unnamed_addr addrspace(1) #0 {
entry:
  %0 = call addrspace(1) i32 @"(main.byteSlice).size"(ptr %s.data, i16 %s.len, i16 %s.cap, ptr undef)
  ret i32 %0
}

; Function Attrs: nounwind
define i32 @exportedArgs(ptr captures(none) %s.data, i16 %s.len, i16 %s.cap, ptr readonly captures(none) %text.data, i16 %text.len) addrspace(1) #0 {
entry:
  %len.int = zext i16 %s.len to i32
  %len.int1 = zext i16 %s.cap to i32
  %0 = add nuw nsw i32 %len.int, %len.int1
  %len.int3 = zext i16 %text.len to i32
  %1 = add nuw nsw i32 %0, %len.int3
  ret i32 %1
}

attributes #0 = { nounwind }
attributes #1 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" }
attributes #2 = { nocallback nofree nounwind willreturn memory(argmem: write) }
