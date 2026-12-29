package main

// This program reads a table of odd size in .progmem when it contains more than 64 KiB of code.

/*
static const __flash unsigned char table[] = {1, 2, 3, 4, 5};

static unsigned char lookup(unsigned char i) { return table[i]; }

__attribute__((noinline)) static void padding(void) {
	__asm__ volatile("jmp 1f\n .space 65536\n 1:");
}
*/
import "C"

func main() {
	C.padding()
	for i := C.uchar(0); i < 5; i++ {
		println(C.lookup(i))
	}
}
