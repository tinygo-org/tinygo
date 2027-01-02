//go:build rp2350

package machine

import "device/rp2"

// The RP2350 records deep sleep in CHIP_RESET.
const resetDeepSleepFlag = 0

// ResetReasonRaw returns POWMAN CHIP_RESET with WATCHDOG.REASON in the low bits.
func ResetReasonRaw() uint32 {
	return rp2.POWMAN.CHIP_RESET.Get()&^0xff | rp2.WATCHDOG.REASON.Get()&0x3
}

func chipResetCause(raw uint32) ResetCause {
	// POWMAN CHIP_RESET, RP2350 datasheet section 6.4.
	switch {
	case raw&(rp2.POWMAN_CHIP_RESET_HAD_WATCHDOG_RESET_PSM|rp2.POWMAN_CHIP_RESET_HAD_WATCHDOG_RESET_SWCORE|
		rp2.POWMAN_CHIP_RESET_HAD_WATCHDOG_RESET_POWMAN|rp2.POWMAN_CHIP_RESET_HAD_WATCHDOG_RESET_POWMAN_ASYNC) != 0:
		return ResetWatchdog
	case raw&(rp2.POWMAN_CHIP_RESET_HAD_DP_RESET_REQ|rp2.POWMAN_CHIP_RESET_HAD_RESCUE|rp2.POWMAN_CHIP_RESET_HAD_HZD_SYS_RESET_REQ) != 0:
		return ResetDebug
	case raw&rp2.POWMAN_CHIP_RESET_HAD_SWCORE_PD != 0:
		return ResetDeepSleep
	case raw&rp2.POWMAN_CHIP_RESET_HAD_GLITCH_DETECT != 0:
		return ResetOther
	case raw&rp2.POWMAN_CHIP_RESET_HAD_RUN_LOW != 0:
		return ResetExternal
	case raw&rp2.POWMAN_CHIP_RESET_HAD_BOR != 0:
		return ResetBrownout
	case raw&rp2.POWMAN_CHIP_RESET_HAD_POR != 0:
		return ResetPowerOn
	default:
		return ResetUnknown
	}
}
