//go:build nrf

package nrf

import "device/arm"

// sd_softdevice_is_enabled, SDM_SVC_BASE + 2.
func sdSoftDeviceIsEnabled(enabled *uint8) uintptr {
	return arm.SVCall1(0x10+2, enabled)
}

// SDFlashPageErase calls sd_flash_page_erase, SOC_SVC_BASE + 8.
func SDFlashPageErase(page uint32) uintptr {
	return arm.SVCall1(0x20+8, page)
}

// SDFlashWrite calls sd_flash_write, SOC_SVC_BASE + 9.
func SDFlashWrite(dst uintptr, src *byte, words uint32) uintptr {
	return arm.SVCall3(0x20+9, dst, src, words)
}

// SDRandApplicationBytesAvailableGet calls
// sd_rand_application_bytes_available_get, SOC_SVC_BASE_NOT_AVAILABLE + 14 in
// S110 and + 4 in the nRF52 SoftDevices.
func SDRandApplicationBytesAvailableGet(available *uint8) uintptr {
	if Device == "nrf51" {
		return arm.SVCall1(0x2B+14, available)
	}
	return arm.SVCall1(0x2C+4, available)
}

// SDRandApplicationVectorGet calls sd_rand_application_vector_get,
// SOC_SVC_BASE_NOT_AVAILABLE + 15 in S110 and + 5 in the nRF52 SoftDevices.
func SDRandApplicationVectorGet(buf *[4]uint8, length uint8) uintptr {
	if Device == "nrf51" {
		return arm.SVCall2(0x2B+15, buf, length)
	}
	return arm.SVCall2(0x2C+5, buf, length)
}

// SDPowerSystemOff calls sd_power_system_off, SOC_SVC_BASE_NOT_AVAILABLE + 7
// in the nRF52 SoftDevices.
func SDPowerSystemOff() uintptr {
	return arm.SVCall0(0x2C + 7)
}

// SDPowerRAMPowerSet calls sd_power_ram_power_set,
// SOC_SVC_BASE_NOT_AVAILABLE + 13 in the nRF52 SoftDevices.
func SDPowerRAMPowerSet(index uint8, powerset uint32) uintptr {
	return arm.SVCall2(0x2C+13, index, powerset)
}

// SDAppEvtWait calls sd_app_evt_wait, SOC_SVC_BASE_NOT_AVAILABLE + 29 in S110
// and + 21 in the nRF52 SoftDevices.
func SDAppEvtWait() uintptr {
	if Device == "nrf51" {
		return arm.SVCall0(0x2B + 29)
	}
	return arm.SVCall0(0x2C + 21)
}

// SDClockHFCLKRequest calls sd_clock_hfclk_request, SOC_SVC_BASE_NOT_AVAILABLE + 22.
func SDClockHFCLKRequest() uintptr {
	return arm.SVCall0(0x2C + 22)
}

// SDClockHFCLKRelease calls sd_clock_hfclk_release, SOC_SVC_BASE_NOT_AVAILABLE + 23.
func SDClockHFCLKRelease() uintptr {
	return arm.SVCall0(0x2C + 23)
}

// SDClockHFCLKIsRunning calls sd_clock_hfclk_is_running,
// SOC_SVC_BASE_NOT_AVAILABLE + 24.
func SDClockHFCLKIsRunning(running *uint32) uintptr {
	return arm.SVCall1(0x2C+24, running)
}

// SDEvtGet calls sd_evt_get, SOC_SVC_BASE_NOT_AVAILABLE + 31.
func SDEvtGet(evt *uint32) uintptr {
	return arm.SVCall1(0x2C+31, evt)
}
