#include <stdint.h>

// SoftDevice calls. The SVC numbers are from nrf_svc.h, nrf_sdm.h and nrf_soc.h
// in the S110, S132 and S140 headers. SOC_SVC_BASE_NOT_AVAILABLE is 0x2B in S110
// and 0x2C in the nRF52 SoftDevices.
#ifdef NRF51
#define SOC_SVC_BASE_NOT_AVAILABLE 0x2B
#define SD_RAND_APPLICATION_BYTES_AVAILABLE_GET (SOC_SVC_BASE_NOT_AVAILABLE + 14)
#define SD_RAND_APPLICATION_VECTOR_GET (SOC_SVC_BASE_NOT_AVAILABLE + 15)
#define SD_APP_EVT_WAIT (SOC_SVC_BASE_NOT_AVAILABLE + 29)
#else
#define SOC_SVC_BASE_NOT_AVAILABLE 0x2C
#define SD_RAND_APPLICATION_BYTES_AVAILABLE_GET (SOC_SVC_BASE_NOT_AVAILABLE + 4)
#define SD_RAND_APPLICATION_VECTOR_GET (SOC_SVC_BASE_NOT_AVAILABLE + 5)
#define SD_APP_EVT_WAIT (SOC_SVC_BASE_NOT_AVAILABLE + 21)
#endif

#define SDM_SVC_BASE 0x10
#define SOC_SVC_BASE 0x20

// nRF52 SVC numbers on every chip, as before. Only nRF52 code calls these.
#define SD_CLOCK_HFCLK_REQUEST (0x2C + 22)
#define SD_CLOCK_HFCLK_RELEASE (0x2C + 23)
#define SD_CLOCK_HFCLK_IS_RUNNING (0x2C + 24)
#define SD_EVT_GET (0x2C + 31)
#define SD_POWER_SYSTEM_OFF (0x2C + 7)
#define SD_POWER_RAM_POWER_SET (0x2C + 13)

// The SoftDevice returns its result in r0 and may change r1 to r3.
#define SVCALL0(n) \
    register uintptr_t r0 __asm__("r0"); \
    __asm__ volatile("svc %[num]" : "=r"(r0) : [num] "i"(n) : "r1", "r2", "r3", "memory"); \
    return r0

#define SVCALL1(n, a0) \
    register uintptr_t r0 __asm__("r0") = (uintptr_t)(a0); \
    __asm__ volatile("svc %[num]" : "+r"(r0) : [num] "i"(n) : "r1", "r2", "r3", "memory"); \
    return r0

#define SVCALL2(n, a0, a1) \
    register uintptr_t r0 __asm__("r0") = (uintptr_t)(a0); \
    register uintptr_t r1 __asm__("r1") = (uintptr_t)(a1); \
    __asm__ volatile("svc %[num]" : "+r"(r0), "+r"(r1) : [num] "i"(n) : "r2", "r3", "memory"); \
    return r0

#define SVCALL3(n, a0, a1, a2) \
    register uintptr_t r0 __asm__("r0") = (uintptr_t)(a0); \
    register uintptr_t r1 __asm__("r1") = (uintptr_t)(a1); \
    register uintptr_t r2 __asm__("r2") = (uintptr_t)(a2); \
    __asm__ volatile("svc %[num]" : "+r"(r0), "+r"(r1), "+r"(r2) : [num] "i"(n) : "r3", "memory"); \
    return r0

// sd_softdevice_is_enabled
uintptr_t sdSoftDeviceIsEnabled(uint8_t *enabled) {
    SVCALL1(SDM_SVC_BASE + 2, enabled);
}

// sd_flash_page_erase
uintptr_t SDFlashPageErase(uint32_t page) {
    SVCALL1(SOC_SVC_BASE + 8, page);
}

// sd_flash_write
uintptr_t SDFlashWrite(uintptr_t dst, uint8_t *src, uint32_t words) {
    SVCALL3(SOC_SVC_BASE + 9, dst, src, words);
}

// sd_rand_application_bytes_available_get
uintptr_t SDRandApplicationBytesAvailableGet(uint8_t *available) {
    SVCALL1(SD_RAND_APPLICATION_BYTES_AVAILABLE_GET, available);
}

// sd_rand_application_vector_get
uintptr_t SDRandApplicationVectorGet(uint8_t *buf, uint8_t length) {
    SVCALL2(SD_RAND_APPLICATION_VECTOR_GET, buf, length);
}

// sd_power_system_off
uintptr_t SDPowerSystemOff(void) {
    SVCALL0(SD_POWER_SYSTEM_OFF);
}

// sd_power_ram_power_set
uintptr_t SDPowerRAMPowerSet(uint8_t index, uint32_t powerset) {
    SVCALL2(SD_POWER_RAM_POWER_SET, index, powerset);
}

// sd_app_evt_wait
uintptr_t SDAppEvtWait(void) {
    SVCALL0(SD_APP_EVT_WAIT);
}

// sd_clock_hfclk_request
uintptr_t SDClockHFCLKRequest(void) {
    SVCALL0(SD_CLOCK_HFCLK_REQUEST);
}

// sd_clock_hfclk_release
uintptr_t SDClockHFCLKRelease(void) {
    SVCALL0(SD_CLOCK_HFCLK_RELEASE);
}

// sd_clock_hfclk_is_running
uintptr_t SDClockHFCLKIsRunning(uint32_t *running) {
    SVCALL1(SD_CLOCK_HFCLK_IS_RUNNING, running);
}

// sd_evt_get
uintptr_t SDEvtGet(uint32_t *evt) {
    SVCALL1(SD_EVT_GET, evt);
}
