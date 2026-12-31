.section .text.tinygo_startTask,"ax",@progbits
.global tinygo_startTask
.type tinygo_startTask,@function
tinygo_startTask:
    // The first tinygo_swapTask to this goroutine loads the function in d2 and
    // its argument in d3.
    move.l  %d3, -(%sp)
    move.l  %d2, %a0
    jsr     (%a0)
    jsr     tinygo_task_exit

.section .text.tinygo_swapTask,"ax",@progbits
.global tinygo_swapTask
.type tinygo_swapTask,@function
tinygo_swapTask:
    // void tinygo_swapTask(uintptr newStack, uintptr *oldStack)
    move.l  (4,%sp), %a0
    move.l  (8,%sp), %a1
    movem.l %d2-%d7/%a2-%a6, -(%sp)
    move.l  %sp, (%a1)
    move.l  %a0, %sp
    movem.l (%sp)+, %d2-%d7/%a2-%a6
    rts
