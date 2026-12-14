//go:build esp32 || esp32s3

package esp

/*
// PRID bit 13 is the core ID, see xt_utils_get_raw_core_id in esp-idf
// components/xtensa/include/xt_utils.h.
static inline __attribute__((always_inline)) unsigned esp_cpu_get_core_id(void) {
	unsigned prid;
	__asm__ volatile ("rsr.prid %0" : "=r"(prid));
	return (prid >> 13) & 1;
}
*/
import "C"

// CurrentCPU returns the current core number: 0 or 1.
func CurrentCPU() uint32 {
	return uint32(C.esp_cpu_get_core_id())
}
