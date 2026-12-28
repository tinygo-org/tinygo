target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@"reflect/types.type:basic:int" = linkonce_odr constant { i8, ptr } { i8 2, ptr null }, align 4
@"reflect/methods.apply(*int)" = linkonce_odr constant i8 0
@"one$methodset" = linkonce_odr unnamed_addr constant { i32, [1 x ptr], { ptr } } { i32 1, [1 x ptr] [ptr @"reflect/methods.apply(*int)"], { ptr } { ptr @"(main.one).apply$invoke" } }
@"reflect/types.type:named:one" = linkonce_odr constant { ptr, i8, ptr, ptr } { ptr @"one$methodset", i8 34, ptr null, ptr @"reflect/types.type:basic:int" }, align 4

declare ptr @runtime.alloc(i32, ptr)
declare ptr @runtime.alloc_noheap(i32, ptr)
declare void @runtime.free(ptr)

define void @runtime.nilPanic(ptr %context) {
  unreachable
}

define i32 @main.direct() {
  %a = call align 4 dereferenceable(4) ptr @runtime.alloc_noheap(i32 4, ptr inttoptr (i32 3 to ptr))
  call void @main.add(ptr %a)
  %value = load i32, ptr %a, align 4
  ret i32 %value
}

define internal void @main.add(ptr %p) noinline {
  %old = load i32, ptr %p, align 4
  %new = add i32 %old, 1
  store i32 %new, ptr %p, align 4
  ret void
}

define ptr @main.interface(i32 %n) {
  %a = call align 4 dereferenceable(4) ptr @runtime.alloc_noheap(i32 4, ptr inttoptr (i32 3 to ptr))
  %last = call ptr @main.walk(ptr getelementptr inbounds ({ ptr, i8, ptr, ptr }, ptr @"reflect/types.type:named:one", i32 0, i32 1), ptr null, ptr %a, i32 %n)
  ret ptr %last
}

; OptimizeAllocs does not follow a recursive call that returns a pointer.
; It needs the captures attribute that function-attrs adds after interface lowering.
define internal ptr @main.walk(ptr %typecode, ptr %worker, ptr %p, i32 %n) noinline {
entry:
  call void @"main.worker.apply$invoke"(ptr %worker, ptr %p, ptr %typecode, ptr undef)
  %done = icmp eq i32 %n, 0
  br i1 %done, label %last, label %next

next:
  %n.next = sub i32 %n, 1
  %result = call ptr @main.walk(ptr %typecode, ptr %worker, ptr %p, i32 %n.next)
  ret ptr %result

last:
  ret ptr %worker
}

define internal void @"(main.one).apply$invoke"(ptr %receiver, ptr %p, ptr %context) noinline {
  call void @main.add(ptr %p)
  ret void
}

declare void @"main.worker.apply$invoke"(ptr %receiver, ptr %p, ptr %typecode, ptr %context) #0

attributes #0 = { "tinygo-invoke"="reflect/methods.apply(*int)" "tinygo-methods"="reflect/methods.apply(*int)" }
