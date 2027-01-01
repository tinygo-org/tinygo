; ModuleID = 'lenrange.go'
source_filename = "lenrange.go"
target datalayout = "e-m:w-p270:32:32-p271:32:32-p272:64:64-i64:64-i128:128-f80:128-n8:16:32:64-S128"
target triple = "x86_64-unknown-windows-gnu"

%main.sliceField = type { { ptr, i64, i64 }, i64 }

@llvm.used = appending global [1 x ptr] [ptr @main.indirectResult], section "llvm.metadata"
@tinygo.indirect-abi = appending global [1 x ptr] [ptr @main.indirectResult]

; Function Attrs: nounwind uwtable(sync)
define internal void @"main.init$vars"(ptr %context) unnamed_addr #0 {
entry:
  ret void
}

; Function Attrs: nounwind uwtable(sync)
define hidden void @main.init(ptr %0) unnamed_addr #0 {
entry:
  call void @"main.init$vars"(ptr undef)
  ret void
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @"(main.byteSlice).size"(ptr %s.data, i64 range(i64 0, 281474976710657) %s.len, i64 range(i64 0, 281474976710657) %s.cap, ptr %context) unnamed_addr #0 {
entry:
  ret i64 %s.len
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.sliceArgs(ptr %s.data, i64 range(i64 0, 281474976710657) %s.len, i64 range(i64 0, 281474976710657) %s.cap, i64 %n, ptr %context) unnamed_addr #0 {
entry:
  %0 = add nuw nsw i64 %s.len, %s.cap
  %1 = add i64 %0, %n
  ret i64 %1
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.stringArg(ptr readonly %s.data, i64 range(i64 0, 281474976710657) %s.len, ptr %context) unnamed_addr #0 {
entry:
  ret i64 %s.len
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.wideArgs(ptr %s.data, i64 range(i64 0, 70368744177665) %s.len, i64 range(i64 0, 70368744177665) %s.cap, ptr %context) unnamed_addr #0 {
entry:
  %0 = add nuw nsw i64 %s.len, %s.cap
  ret i64 %0
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.namedArgs(ptr %s.data, i64 range(i64 0, 281474976710657) %s.len, i64 range(i64 0, 281474976710657) %s.cap, ptr readonly %text.data, i64 range(i64 0, 281474976710657) %text.len, ptr %context) unnamed_addr #0 {
entry:
  %0 = add nuw nsw i64 %s.len, %s.cap
  %1 = add nuw nsw i64 %0, %text.len
  ret i64 %1
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.nestedArg(ptr readonly %s.text.data, i64 range(i64 0, 281474976710657) %s.text.len, i64 %s.n, ptr %context) unnamed_addr #0 {
entry:
  %0 = add i64 %s.text.len, %s.n
  ret i64 %0
}

; Function Attrs: allockind("alloc,zeroed") allocsize(0)
declare noalias nonnull ptr @runtime.alloc(i64, ptr, ptr) #1

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.unexpandedArg(%main.sliceField %s, ptr %context) unnamed_addr #0 {
entry:
  %s1 = call align 8 dereferenceable(32) ptr @runtime.alloc(i64 32, ptr nonnull inttoptr (i64 137 to ptr), ptr undef) #3
  %s.elt = extractvalue %main.sliceField %s, 0
  %s.elt.elt = extractvalue { ptr, i64, i64 } %s.elt, 0
  store ptr %s.elt.elt, ptr %s1, align 8
  %s1.repack4 = getelementptr inbounds nuw i8, ptr %s1, i64 8
  %s.elt.elt5 = extractvalue { ptr, i64, i64 } %s.elt, 1
  store i64 %s.elt.elt5, ptr %s1.repack4, align 8
  %s1.repack6 = getelementptr inbounds nuw i8, ptr %s1, i64 16
  %s.elt.elt7 = extractvalue { ptr, i64, i64 } %s.elt, 2
  store i64 %s.elt.elt7, ptr %s1.repack6, align 8
  %s1.repack2 = getelementptr inbounds nuw i8, ptr %s1, i64 24
  %s.elt3 = extractvalue %main.sliceField %s, 1
  store i64 %s.elt3, ptr %s1.repack2, align 8
  %.elt8 = getelementptr inbounds nuw i8, ptr %s1, i64 8
  %.unpack9 = load i64, ptr %.elt8, align 8
  %0 = add i64 %.unpack9, %s.elt3
  ret i64 %0
}

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.ordinaryFields(i64 %s.len, i64 %s.cap, ptr %context) unnamed_addr #0 {
entry:
  %0 = add i64 %s.len, %s.cap
  ret i64 %0
}

; Function Attrs: nounwind uwtable(sync)
define hidden void @main.indirectResult(ptr dereferenceable_or_null(1025) %return, ptr %s.data, i64 range(i64 0, 281474976710657) %s.len, i64 range(i64 0, 281474976710657) %s.cap, ptr %context) unnamed_addr #0 {
entry:
  call void @llvm.memset.p0.i64(ptr noundef nonnull align 1 dereferenceable(1025) %return, i8 0, i64 1025, i1 false)
  ret void
}

; Function Attrs: nocallback nofree nounwind willreturn memory(argmem: write)
declare void @llvm.memset.p0.i64(ptr writeonly captures(none), i8, i64, i1 immarg) #2

; Function Attrs: nounwind uwtable(sync)
define hidden i64 @main.receiverArg(ptr %s.data, i64 range(i64 0, 281474976710657) %s.len, i64 range(i64 0, 281474976710657) %s.cap, ptr %context) unnamed_addr #0 {
entry:
  %0 = call i64 @"(main.byteSlice).size"(ptr %s.data, i64 %s.len, i64 %s.cap, ptr undef)
  ret i64 %0
}

; Function Attrs: nounwind uwtable(sync)
define i64 @exportedArgs(ptr captures(none) %s.data, i64 %s.len, i64 %s.cap, ptr readonly captures(none) %text.data, i64 %text.len) #0 {
entry:
  %0 = add i64 %s.len, %s.cap
  %1 = add i64 %0, %text.len
  ret i64 %1
}

attributes #0 = { nounwind uwtable(sync) "target-features"="+cmov,+cx8,+fxsr,+mmx,+sse,+sse2,+x87" }
attributes #1 = { allockind("alloc,zeroed") allocsize(0) "alloc-family"="runtime.alloc" "target-features"="+cmov,+cx8,+fxsr,+mmx,+sse,+sse2,+x87" }
attributes #2 = { nocallback nofree nounwind willreturn memory(argmem: write) }
attributes #3 = { nounwind }
