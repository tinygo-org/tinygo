; ModuleID = 'inlineasm.go'
source_filename = "inlineasm.go"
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
define hidden void @main.asm(ptr %context) unnamed_addr #0 {
entry:
  call void asm sideeffect "nop", "~{memory},~{cpsr}"() #1
  ret void
}

; Function Attrs: nounwind
define hidden i32 @main.asmFull(ptr %context) unnamed_addr #0 {
entry:
  %0 = call i32 asm sideeffect "mrs $0, PRIMASK", "=&r,~{memory},~{cpsr}"() #1
  ret i32 %0
}

; Function Attrs: nounwind
define hidden void @main.asmFullInput(i32 %state, ptr %context) unnamed_addr #0 {
entry:
  call void asm sideeffect "msr PRIMASK, ${0}", "r,~{memory},~{cpsr}"(i32 %state) #1
  ret void
}

; Function Attrs: nounwind
define hidden void @main.main(ptr %context) unnamed_addr #0 {
entry:
  ret void
}

attributes #0 = { nounwind "target-features"="+armv7-m,+hwdiv,+soft-float,+thumb-mode,-aes,-bf16,-cdecp0,-cdecp1,-cdecp2,-cdecp3,-cdecp4,-cdecp5,-cdecp6,-cdecp7,-crc,-crypto,-d32,-dotprod,-dsp,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-hwdiv-arm,-i8mm,-lob,-mve,-mve.fp,-neon,-pacbti,-ras,-sb,-sha2,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp" }
attributes #1 = { nounwind }
