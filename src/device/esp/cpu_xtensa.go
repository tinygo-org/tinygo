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

// See xt_utils_get_cycle_count in esp-idf components/xtensa/include/xt_utils.h.
static inline __attribute__((always_inline)) unsigned esp_cpu_get_cycle_count(void) {
	unsigned ccount;
	__asm__ volatile ("rsr.ccount %0" : "=r"(ccount));
	return ccount;
}
*/
import "C"

// CurrentCPU returns the current core number: 0 or 1.
func CurrentCPU() uint32 {
	return uint32(C.esp_cpu_get_core_id())
}

// CycleCount returns the CCOUNT register, which increments on each CPU clock cycle.
func CycleCount() uint32 {
	return uint32(C.esp_cpu_get_cycle_count())
}
