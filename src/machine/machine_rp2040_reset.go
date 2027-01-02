//go:build rp2040

package machine

import "device/rp2"

// The RP2040 has no deep sleep, so machine/deepsleep sleeps and then resets
// with this value in WATCHDOG.SCRATCH[3]. Keep it in step with deepsleep_rp2040.go.
const (
	deepSleepMagic     = 0x6473_6C70
	resetDeepSleepFlag = 1 << 2
)

var resetRaw uint32

func init() {
	resetRaw = rp2.VREG_AND_CHIP_RESET.CHIP_RESET.Get()&^0xff | rp2.WATCHDOG.REASON.Get()&0x3
	if rp2.WATCHDOG.SCRATCH[3].Get() == deepSleepMagic {
		resetRaw |= resetDeepSleepFlag
		rp2.WATCHDOG.SCRATCH[3].Set(0)
	}
}

// ResetReasonRaw returns CHIP_RESET with WATCHDOG.REASON in the low bits, and
// bit 2 set after a deep sleep wake. It is read at startup, since the deep
// sleep marker is cleared then.
func ResetReasonRaw() uint32 {
	return resetRaw
}

func chipResetCause(raw uint32) ResetCause {
	// CHIP_RESET, RP2040 datasheet section 2.10.6.
	switch {
	case raw&rp2.VREG_AND_CHIP_RESET_CHIP_RESET_HAD_PSM_RESTART != 0:
		return ResetDebug
	case raw&rp2.VREG_AND_CHIP_RESET_CHIP_RESET_HAD_RUN != 0:
		return ResetExternal
	case raw&rp2.VREG_AND_CHIP_RESET_CHIP_RESET_HAD_POR != 0:
		return ResetPowerOn
	default:
		return ResetUnknown
	}
}
