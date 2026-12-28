; ModuleID = 'cabi.go'
source_filename = "cabi.go"
target datalayout = "e-m:e-p:32:32-Fi8-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "thumbv7m-unknown-unknown-eabi"

; Function Attrs: nounwind
define internal void @"main.init$vars"(ptr %context) unnamed_addr #0 {
entry:
  ret void
}

; Function Attrs: nounwind
define hidden void @main.init(ptr %0) unnamed_addr #0 {
entry:
  call void @"main.init$vars"(ptr undef)
  ret void
}

declare i32 @extern(i8 signext, i8 zeroext, i16 signext, i16 zeroext, i32, i32, i64, i1 zeroext, ptr readonly captures(none), i32, i8 zeroext) #1

; Function Attrs: nounwind
define zeroext i1 @exported(i32 %a, i8 %b) #0 {
entry:
  %0 = sext i8 %b to i32
  %1 = icmp eq i32 %a, %0
  ret i1 %1
}

; Function Attrs: nounwind
define hidden i32 @main.internal(i32 %a, ptr %context) unnamed_addr #0 {
entry:
  %0 = call zeroext i1 @exported(i32 %a, i8 7)
  %1 = call i32 @extern(i8 signext 1, i8 zeroext 2, i16 signext 3, i16 zeroext 4, i32 %a, i32 6, i64 7, i1 zeroext %0, ptr null, i32 0, i8 zeroext 8) #2
  ret i32 %1
}

attributes #0 = { nounwind "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #1 = { "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #2 = { nounwind }
