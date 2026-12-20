; ModuleID = 'arm.go'
source_filename = "arm.go"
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

; Function Attrs: nounwind
define hidden void @main.sev(ptr %context) unnamed_addr #0 {
entry:
  call void asm sideeffect "sev", "~{memory}"() #2
  ret void
}

; Function Attrs: nounwind
define hidden void @main.wfe(ptr %context) unnamed_addr #0 {
entry:
  call void asm sideeffect "wfe", "~{memory}"() #2
  ret void
}

; Function Attrs: nounwind
define hidden void @main.wfi(ptr %context) unnamed_addr #0 {
entry:
  call void asm sideeffect "wfi", "~{memory}"() #2
  ret void
}

; Function Attrs: nounwind
define hidden { ptr, ptr } @main.sevFuncValue(ptr %context) unnamed_addr #0 {
entry:
  ret { ptr, ptr } { ptr null, ptr @"device/arm.SEV" }
}

declare void @"device/arm.SEV"(ptr) #1

attributes #0 = { nounwind "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #1 = { "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #2 = { nounwind }
