//go:build esp32 && qemu

package esp

/*
// Xtensa semihosting takes the call number in a2 and the argument in a3.
// See target/xtensa/xtensa-semi.c in QEMU.
static void esp_qemu_exit(int code) {
	register int a2 __asm__("a2") = 1; // SYS_exit
	register int a3 __asm__("a3") = code;
	__asm__ volatile ("simcall" : "+r"(a2), "+r"(a3));
}
*/
import "C"

// QEMUExit ends QEMU with the given exit code through the SYS_exit semihosting call.
func QEMUExit(code int) {
	C.esp_qemu_exit(C.int(code))
}
