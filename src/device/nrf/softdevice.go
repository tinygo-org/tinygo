//go:build nrf

package nrf

// The SoftDevice calls are C functions in softdevice.c.

import "C"

//export sdSoftDeviceIsEnabled
func sdSoftDeviceIsEnabled(enabled *uint8) uintptr

// SDFlashPageErase calls sd_flash_page_erase.
//
//export SDFlashPageErase
func SDFlashPageErase(page uint32) uintptr

// SDFlashWrite calls sd_flash_write.
//
//export SDFlashWrite
func SDFlashWrite(dst uintptr, src *byte, words uint32) uintptr

// SDRandApplicationBytesAvailableGet calls
// sd_rand_application_bytes_available_get.
//
//export SDRandApplicationBytesAvailableGet
func SDRandApplicationBytesAvailableGet(available *uint8) uintptr

// SDRandApplicationVectorGet calls sd_rand_application_vector_get.
//
//export SDRandApplicationVectorGet
func SDRandApplicationVectorGet(buf *[4]uint8, length uint8) uintptr

// SDPowerSystemOff calls sd_power_system_off.
//
//export SDPowerSystemOff
func SDPowerSystemOff() uintptr

// SDPowerRAMPowerSet calls sd_power_ram_power_set.
//
//export SDPowerRAMPowerSet
func SDPowerRAMPowerSet(index uint8, powerset uint32) uintptr

// SDAppEvtWait calls sd_app_evt_wait.
//
//export SDAppEvtWait
func SDAppEvtWait() uintptr

// SDClockHFCLKRequest calls sd_clock_hfclk_request.
//
//export SDClockHFCLKRequest
func SDClockHFCLKRequest() uintptr

// SDClockHFCLKRelease calls sd_clock_hfclk_release.
//
//export SDClockHFCLKRelease
func SDClockHFCLKRelease() uintptr

// SDClockHFCLKIsRunning calls sd_clock_hfclk_is_running.
//
//export SDClockHFCLKIsRunning
func SDClockHFCLKIsRunning(running *uint32) uintptr

// SDEvtGet calls sd_evt_get.
//
//export SDEvtGet
func SDEvtGet(evt *uint32) uintptr
