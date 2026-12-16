//go:build stm32 && !stm32h7 && !stm32wlx

package machine

func stm32StandbyWake() bool {
	return false
}
