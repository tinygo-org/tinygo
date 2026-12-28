; ModuleID = 'cabi.go'
source_filename = "cabi.go"
target datalayout = "e-m:e-p:64:64-i64:64-i128:128-n32:64-S128"
target triple = "riscv64-unknown-none"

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

declare i32 @extern(i8 signext, i8 zeroext, i16 signext, i16 zeroext, i32 signext, i32 signext, i64, i1 zeroext, ptr readonly captures(none), i64, i8 zeroext) #1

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
  %1 = call i32 @extern(i8 signext 1, i8 zeroext 2, i16 signext 3, i16 zeroext 4, i32 signext %a, i32 signext 6, i64 7, i1 zeroext %0, ptr null, i64 0, i8 zeroext 8) #2
  ret i32 %1
}

attributes #0 = { nounwind "target-features"="+64bit,+a,+c,+d,+f,+m,+zaamo,+zalrsc,+zcd,+zicsr,+zifencei,+zmmul,-relax" }
attributes #1 = { "target-features"="+64bit,+a,+c,+d,+f,+m,+zaamo,+zalrsc,+zcd,+zicsr,+zifencei,+zmmul,-relax" }
attributes #2 = { nounwind }

!llvm.module.flags = !{!0}

!0 = !{i32 1, !"target-abi", !"lp64"}
